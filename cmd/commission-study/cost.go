package main

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/nickreck/guild/cloudapi/forecast"
	"github.com/nickreck/guild/cloudapi/wire"
	"github.com/nickreck/guild/internal/factory"
)

// costLambdas are the ridge strengths a commission-level log-linear model chooses among, nested.
var costLambdas = []float64{0.3, 1, 3, 10}

// midFlightKappas are the shrinkage strengths the mid-flight correction chooses among, nested
// beside no correction.
var midFlightKappas = []float64{0.5, 1, 2, 4, 8, 16}

// midFlightKs are how many merged pieces the mid-flight correction has seen.
var midFlightKs = []int{1, 2, 3}

// rangeZ is the normal quantile of P85, the range the served forecast gives.
const rangeZ = 1.0364

// calibrationShare is the share of actuals a P15 to P85 range is meant to hold.
const calibrationShare = 0.7

// minCalibrated is the fewest scored commissions a predictor needs to be calibrated.
const minCalibrated = 10

// noCorrection is the κ of a mid-flight forecast that ignores the merged pieces' misses.
var noCorrection = math.Inf(1)

func micros(v int64) (float64, bool) { return float64(v), v > 0 }

var (
	totalCost  = Target{"total cost", func(c Commission) (float64, bool) { return micros(c.TotalMicros) }}
	planCost   = Target{"planning cost", func(c Commission) (float64, bool) { return micros(c.PlanMicros) }}
	masterCost = Target{"master after planning", func(c Commission) (float64, bool) { return micros(c.MasterMicros) }}
	afterPlan  = Target{"cost after planning", func(c Commission) (float64, bool) { return micros(c.TotalMicros - c.PlanMicros) }}
	piecesCost = remainingCost(0)
)

// remainingCost is what the builders and reviewers of a commission's pieces cost after its first
// k merged ones; a commission with k pieces or fewer does not have it.
func remainingCost(k int) Target {
	name := "builders and reviewers"
	if k > 0 {
		name = fmt.Sprintf("builders and reviewers after %d merged", k)
	}
	return Target{name, func(c Commission) (float64, bool) {
		if len(c.Pieces) <= k {
			return 0, false
		}
		var sum int64
		for _, p := range byFinish(c.Pieces)[k:] {
			sum += pieceMicros(p)
		}
		return micros(sum)
	}}
}

func pieceMicros(p wire.PieceRecord) int64 { return p.BuilderMicros + p.ReviewerMicros }

// byFinish is the pieces in the order they merged, a copy.
func byFinish(ps []wire.PieceRecord) []wire.PieceRecord {
	out := slices.Clone(ps)
	slices.SortStableFunc(out, func(a, b wire.PieceRecord) int {
		return cmp.Or(a.FinishedAt.Compare(b.FinishedAt), cmp.Compare(a.PieceID, b.PieceID))
	})
	return out
}

// guessOrTwo is the sizing model's piece guess, 2 when it made none, as the served planning
// forecast counts it.
func guessOrTwo(c Commission) float64 {
	if c.GuessPieces < 1 {
		return 2
	}
	return float64(c.GuessPieces)
}

// modelled reports whether a commission has what the commission models need: a merged piece, a
// planning time and a planner price ratio. One without them is skipped, never fed a log of 0.
func modelled(c Commission) bool { return len(c.Pieces) > 0 && c.PlanSec > 0 && c.PlannerRatio > 0 }

// features are a commission's features for a model; ok is false when it lacks one.
type features func(Commission) (x []float64, ok bool)

// kickoffFeatures are what is known when a commission starts.
func kickoffFeatures(c Commission) ([]float64, bool) {
	return []float64{math.Log(guessOrTwo(c)), math.Log(c.PlannerRatio), float64(c.DiscoveryDial), float64(c.PlanDetailDial),
		float64(c.Repos)}, modelled(c)
}

// approvalFeatures are what is known of a plan when it is approved: the routing estimates its
// pieces were given, how long planning took, how many dependencies the pieces have and the share
// of them an opus model reviews.
func approvalFeatures(c Commission) ([]float64, bool) {
	if !modelled(c) {
		return nil, false
	}
	var estimate, depends, opus float64
	for _, p := range c.Pieces {
		estimate += math.Sqrt(float64(p.EstLowMicros) * float64(p.EstHighMicros))
		depends += float64(p.DependsOn)
		if strings.Contains(p.Reviewer, "opus") {
			opus++
		}
	}
	return []float64{math.Log(estimate), math.Log(float64(c.PlanSec)), depends, opus / float64(len(c.Pieces))}, estimate > 0
}

func sizeFeatures(c Commission) ([]float64, bool) {
	return []float64{math.Log(float64(len(c.Pieces))), math.Log(c.PlannerRatio)}, modelled(c)
}

func sizePlanTimeFeatures(c Commission) ([]float64, bool) {
	x, ok := sizeFeatures(c)
	return append(x, math.Log(float64(c.PlanSec))), ok
}

func sizePlanTimeDependsFeatures(c Commission) ([]float64, bool) {
	x, ok := sizePlanTimeFeatures(c)
	depends := 0.0
	for _, p := range c.Pieces {
		depends += float64(p.DependsOn)
	}
	return append(x, depends), ok
}

// logLinear is a ridge log-linear model of a target on a commission's features, each scaled by
// its standard deviation on the training commissions so one lambda weighs them alike.
type logLinear struct {
	name     string
	target   Target
	features features
	lambda   float64
	scale    []float64
	model    forecast.LogModel
	ok       bool
}

func (l *logLinear) Name() string { return l.name }

func (l *logLinear) Fit(train []Commission) {
	var raw [][]float64
	var y []float64
	for _, c := range having(train, l.target) {
		x, ok := l.features(c)
		if !ok {
			continue
		}
		amount, _ := l.target.Of(c)
		raw, y = append(raw, x), append(y, amount)
	}
	l.scale = scales(raw)
	x := make([][]float64, len(raw))
	for i, r := range raw {
		x[i] = l.scaled(r)
	}
	l.model, l.ok = forecast.FitLogRidge(x, y, nil, l.lambda)
}

// scales are the standard deviation of each feature, 1 for one that never varies.
func scales(rows [][]float64) []float64 {
	if len(rows) == 0 {
		return nil
	}
	out := make([]float64, len(rows[0]))
	for j := range out {
		var sum, sumSq float64
		for _, r := range rows {
			sum += r[j]
			sumSq += r[j] * r[j]
		}
		n := float64(len(rows))
		out[j] = 1
		if sd := math.Sqrt(max(sumSq/n-sq(sum/n), 0)); sd > 1e-12 {
			out[j] = sd
		}
	}
	return out
}

// scaled is the model's row: a constant, then each feature over its scale.
func (l *logLinear) scaled(features []float64) []float64 {
	row := make([]float64, 1, len(features)+1)
	row[0] = 1
	for j, f := range features {
		row = append(row, f/l.scale[j])
	}
	return row
}

func (l *logLinear) Predict(c Commission) Forecast {
	x, ok := l.features(c)
	if !l.ok || !ok {
		return Forecast{}
	}
	return spread(l.model.Median(l.scaled(x)), l.model.Sigma)
}

// spread is a P50 with the range a log-normal miss of sigma gives.
func spread(p50, sigma float64) Forecast {
	w := math.Exp(rangeZ * sigma)
	return Forecast{P50: p50, Low: p50 / w, High: p50 * w}
}

func sq(x float64) float64 { return x * x }

// ridge is a log-linear model of the target whose lambda is chosen among costLambdas, nested.
func ridge(label string, target Target, features features) *picks {
	cands := make([]Predictor, len(costLambdas))
	for i, lambda := range costLambdas {
		cands[i] = &logLinear{name: "λ=" + num(lambda), target: target, features: features, lambda: lambda}
	}
	return pick(label, target, cands)
}

// picks is a nested choice that counts what it chose in every fit, to show how stable it is.
type picks struct {
	*Nested
	counts map[string]int
}

func pick(label string, target Target, cands []Predictor) *picks {
	return &picks{Nested: &Nested{Label: label, Target: target, Candidates: cands}, counts: map[string]int{}}
}

func (p *picks) Fit(train []Commission) {
	p.Nested.Fit(train)
	if name := p.Chosen(); name != "" {
		p.counts[name]++
	}
}

// line is how often each candidate was chosen, in candidate order.
func (p *picks) line() string {
	var parts []string
	for _, c := range p.Candidates {
		parts = append(parts, fmt.Sprintf("%s %d", c.Name(), p.counts[c.Name()]))
	}
	return "Choices across the outer folds (" + p.Label + "): " + strings.Join(parts, ", ") + "."
}

// plusPlan predicts the total cost as what planning actually cost plus the inner prediction.
type plusPlan struct{ Predictor }

func (p plusPlan) Name() string { return p.Predictor.Name() + " + plan cost" }

func (p plusPlan) Predict(c Commission) Forecast {
	f := p.Predictor.Predict(c)
	if f.P50 <= 0 {
		return Forecast{}
	}
	plan := float64(c.PlanMicros)
	return Forecast{P50: plan + f.P50, Low: plan + f.Low, High: plan + f.High}
}

// firstGrades predicts from the pieces as the first plan graded them, before any regrade, rather
// than with their final grades.
type firstGrades struct{ Predictor }

func (f firstGrades) Name() string { return f.Predictor.Name() + ", first grades" }

func (f firstGrades) Predict(c Commission) Forecast {
	c.Pieces = slices.Clone(c.Pieces)
	for i := range c.Pieces {
		if g := c.Pieces[i].FirstGrade; g > 0 {
			c.Pieces[i].Grade = g
		}
	}
	return f.Predictor.Predict(c)
}

// commissionModels are the served commission models refitted on the training commissions.
func commissionModels(train []Commission) forecast.Models {
	comms := make([]forecast.CommissionSample, len(train))
	for i, c := range train {
		comms[i] = commissionSample(c.CommissionRecord)
	}
	return forecast.Fit(nil, comms, forecast.FeatureBase, forecast.DefaultModels())
}

// plannerRatio prices every model at the commission's planner ratio.
func plannerRatio(c Commission) forecast.PriceRatio {
	return func(string) (float64, bool) { return c.PlannerRatio, c.PlannerRatio > 0 }
}

// servedPlanning is the served planning cost forecast, refitted on the training commissions.
type servedPlanning struct{ models forecast.Models }

func (s *servedPlanning) Name() string           { return "served planning refit" }
func (s *servedPlanning) Fit(train []Commission) { s.models = commissionModels(train) }
func (s *servedPlanning) Predict(c Commission) Forecast {
	f, ok := forecast.ForecastPlanning(s.models, c.GuessPieces, c.Planner, plannerRatio(c))
	if !ok {
		return Forecast{}
	}
	return Forecast{P50: float64(f.P50Micros), Low: float64(f.LowMicros), High: float64(f.HighMicros)}
}

// servedMaster is the served model of the master after planning ([1, log pieces], in planner
// price), refitted on the training commissions.
type servedMaster struct{ model forecast.LogModel }

func (s *servedMaster) Name() string           { return "served master refit" }
func (s *servedMaster) Fit(train []Commission) { s.model = commissionModels(train).Master }
func (s *servedMaster) Predict(c Commission) Forecast {
	if !modelled(c) {
		return Forecast{}
	}
	usd := s.model.Median([]float64{1, math.Log(float64(len(c.Pieces)))}) * c.PlannerRatio
	return spread(usd*1e6, s.model.Sigma)
}

// midFlight forecasts the builders and reviewers of a commission's pieces after its first k
// merged ones with the served piece models refitted on the training commissions, scaled by
// exp(mean log miss of the k merged pieces · k/(k+κ)). κ noCorrection ignores the misses.
type midFlight struct {
	k      int
	kappa  float64
	ratio  forecast.PriceRatio
	models forecast.Models
}

func newMidFlight(k int, kappa float64) *midFlight {
	return &midFlight{k: k, kappa: kappa, ratio: piecesOnly(factory.RatioFrom(factory.CatalogPrices{}))}
}

// piecesOnly prices no master (the empty model name), so a cost forecast holds only the pieces.
func piecesOnly(ratio forecast.PriceRatio) forecast.PriceRatio {
	return func(model string) (float64, bool) {
		if model == "" {
			return 0, false
		}
		return ratio(model)
	}
}

func (m *midFlight) Name() string {
	if math.IsInf(m.kappa, 1) {
		return "served pieces refit (no correction)"
	}
	return "κ=" + num(m.kappa)
}

func (m *midFlight) Fit(train []Commission) {
	var pieces []forecast.PieceSample
	for _, c := range train {
		for _, p := range c.Pieces {
			pieces = append(pieces, pieceSample(p))
		}
	}
	m.models = forecast.Fit(pieces, nil, forecast.FeatureBase, forecast.DefaultModels())
}

func (m *midFlight) Predict(c Commission) Forecast {
	if len(c.Pieces) <= m.k {
		return Forecast{}
	}
	ordered := byFinish(c.Pieces)
	f, ok := m.forecast(ordered[m.k:])
	if !ok {
		return Forecast{}
	}
	scale := 1.0
	if !math.IsInf(m.kappa, 1) {
		miss, ok := m.meanLogMiss(ordered[:m.k])
		if !ok {
			return Forecast{}
		}
		scale = math.Exp(miss * float64(m.k) / (float64(m.k) + m.kappa))
	}
	return Forecast{P50: scale * float64(f.BuildersMicros+f.ReviewersMicros), Low: scale * float64(f.LowMicros),
		High: scale * float64(f.HighMicros)}
}

func (m *midFlight) forecast(ps []wire.PieceRecord) (forecast.CostForecast, bool) {
	planned := make([]forecast.PlannedPiece, len(ps))
	for i, p := range ps {
		planned[i] = forecast.PlannedPiece{Traits: traitsOf(p), Builder: p.Builder, Reviewer: p.Reviewer}
	}
	return forecast.ForecastCost(m.models, planned, "", m.ratio)
}

// meanLogMiss is the mean log of actual over forecast of the merged pieces.
func (m *midFlight) meanLogMiss(done []wire.PieceRecord) (float64, bool) {
	var sum float64
	for _, p := range done {
		f, ok := m.forecast([]wire.PieceRecord{p})
		pred := float64(f.BuildersMicros + f.ReviewersMicros)
		if !ok || pred <= 0 || pieceMicros(p) <= 0 {
			return 0, false
		}
		sum += math.Log(float64(pieceMicros(p)) / pred)
	}
	return sum / float64(len(done)), true
}

// recordedPlanning is the planning estimate Guild recorded when the commission started.
func recordedPlanning(c Commission) Forecast {
	return Forecast{P50: float64(c.PlanningP50Micros), Low: float64(c.PlanningLowMicros), High: float64(c.PlanningHighMicros)}
}

// recordedApproval is the forecast the owner approved the plan with, plus what planning cost.
func recordedApproval(c Commission) Forecast {
	if c.ForecastP50Micros <= 0 {
		return Forecast{}
	}
	plan := float64(c.PlanMicros)
	return Forecast{P50: plan + float64(c.ForecastP50Micros), Low: plan + float64(c.ForecastLowMicros),
		High: plan + float64(c.ForecastHighMicros)}
}

// widthFor is how many times wider, in log terms, the predicted ranges would have to be to hold
// the share of the actuals; NaN when no point has a range.
func widthFor(r Result, share float64) float64 {
	var need []float64
	for _, p := range r.Points {
		if p.Pred.Low <= 0 || p.Pred.High <= 0 {
			continue
		}
		miss := math.Log(p.Actual / p.Pred.P50)
		half := math.Log(p.Pred.High / p.Pred.P50)
		if miss < 0 {
			half = math.Log(p.Pred.P50 / p.Pred.Low)
		}
		if half <= 0 {
			continue
		}
		need = append(need, math.Abs(miss)/half)
	}
	slices.Sort(need)
	return quantile(need, share)
}

// shared is how many commissions both results scored, which a Compare interval rests on.
func shared(a, b Result) int {
	ids := make(map[string]bool, len(b.Points))
	for _, p := range b.Points {
		ids[p.WorkID] = true
	}
	n := 0
	for _, p := range a.Points {
		if ids[p.WorkID] {
			n++
		}
	}
	return n
}

// costReport builds the cost page.
type costReport struct {
	ds   Dataset
	seed uint64
	b    strings.Builder
	best []calibrated
}

// calibrated is the nested winner of one moment, for the calibration table.
type calibrated struct {
	moment string
	result Result
}

func (r *costReport) printf(format string, args ...any) { fmt.Fprintf(&r.b, format, args...) }

func (r *costReport) eval(t Target, p Predictor) Result { return Evaluate(r.ds.Commissions, t, p) }

// compare is the bootstrap line of each candidate against the baseline, with how many
// commissions it rests on.
func (r *costReport) compare(base Result, cands ...Result) {
	for _, c := range cands {
		r.printf("- %s Shared commissions: %d.\n", compareLine(c, base, r.seed), shared(c, base))
	}
	r.printf("\n")
}

// verdict is the plain verdict of a moment: its nested winner, chosen out of sample, against the
// baseline. The winner is noted for the calibration table.
func (r *costReport) verdict(moment string, base, winner Result) {
	_, lo, hi := Compare(winner, base, r.seed)
	r.printf("**Verdict (%s):** %s, chosen inside each fold, misses by ×%s against ×%s for %s: %s.\n\n", moment,
		winner.Predictor, num(winner.Miss), num(base.Miss), base.Predictor, verdict(lo, hi))
	r.best = append(r.best, calibrated{moment, winner})
}

// runCost studies a commission's total cost at kickoff, at plan approval and mid-flight.
func runCost(ds Dataset, opts Options) ([]Section, error) {
	if len(ds.Commissions) == 0 {
		return nil, fmt.Errorf("no commissions to study")
	}
	r := &costReport{ds: ds, seed: opts.Seed}
	r.intro()
	r.kickoff()
	r.approval()
	for _, k := range midFlightKs {
		r.midFlight(k)
	}
	r.calibration()
	return []Section{{Topic: "cost", Title: "Commission cost", Body: r.b.String()}}, nil
}

func (r *costReport) intro() {
	cs := r.ds.Commissions
	count := func(f func(Commission) bool) int {
		n := 0
		for _, c := range cs {
			if f(c) {
				n++
			}
		}
		return n
	}
	pieces, regraded := 0, 0
	for _, c := range cs {
		for _, p := range c.Pieces {
			pieces++
			if p.FirstGrade > 0 && p.FirstGrade != p.Grade {
				regraded++
			}
		}
	}
	r.printf("Every score leaves one commission out: a predictor is fitted on the others and predicts it. Any choice " +
		"(feature set, ridge λ, shrinkage κ) is made inside that fold by an inner leave-one-out, so it is out of sample too. " +
		"Median miss is exp(median |log(actual/predicted)|), bias the geometric mean of actual/predicted, and in P15–P85 " +
		"the share of actuals inside the predicted range (meant to be 70%%).\n\n")
	r.printf("Each comparison is the candidate's median miss over the baseline's on the commissions both scored, with a "+
		"95%% interval from %d paired bootstrap resamples. The interval counts only resamples with a finite ratio: a "+
		"resample in which the baseline is exact is dropped. A candidate beats the baseline only when the whole interval "+
		"is below 1.\n\n", bootstrapResamples)
	r.printf("Data: %d commissions, %d merged pieces. %d carry a planning estimate, %d a recorded approval forecast. "+
		"%d pieces were regraded after the first plan. %d commissions have more planned pieces than merged ones. "+
		"%d lack a merged piece, a planning time or a planner price ratio and are skipped by the commission models.\n\n",
		len(cs), pieces, count(func(c Commission) bool { return c.PlanningP50Micros > 0 }),
		count(func(c Commission) bool { return c.ForecastP50Micros > 0 }), regraded,
		count(func(c Commission) bool { return len(c.Graph.Pieces) > len(c.Pieces) }),
		count(func(c Commission) bool { return !modelled(c) }))
}

func (r *costReport) kickoff() {
	r.printf("## At kickoff\n\n")
	r.printf("Known: the sizing model's piece guess (2 when it made none), the planner's price ratio, the Discovery and " +
		"Plan detail dials and the number of repos. The log-linear model is a ridge on those, λ chosen among " +
		"0.3, 1, 3 and 10.\n\n")

	r.printf("### Planning cost\n\n")
	recorded := r.eval(planCost, Recorded("recorded planning estimate (today)", recordedPlanning))
	median := r.eval(planCost, MedianOf(planCost))
	served := r.eval(planCost, &servedPlanning{})
	kickPlan := ridge("kickoff log-linear", planCost, kickoffFeatures)
	logLin := r.eval(planCost, kickPlan)
	r.printf("%s\n", resultTable([]Result{recorded, median, served, logLin}))
	r.compare(recorded, median, served, logLin)
	r.printf("%s\n\n", kickPlan.line())

	r.printf("### Total cost\n\n")
	r.printf("Today's forecast at kickoff covers planning only, so the baseline is the median total.\n\n")
	baseline := r.eval(totalCost, MedianOf(totalCost))
	kickTotal := ridge("kickoff log-linear", totalCost, kickoffFeatures)
	total := r.eval(totalCost, kickTotal)
	r.printf("%s\n", resultTable([]Result{baseline, total}))
	r.compare(baseline, total)
	r.printf("%s\n\n", kickTotal.line())
	r.verdict("kickoff, total cost", baseline, total)
}

func (r *costReport) approval() {
	r.printf("## At plan approval\n\n")
	r.printf("Today's forecast is stood in for by the served forecast refitted on the other commissions " +
		"(served refit): what planning actually cost plus the forecast of builders, reviewers and the master. Only a " +
		"few commissions recorded the forecast they were approved with, so that row is shown without a verdict. " +
		"The served refit is scored with the actual planning cost and the actual merged pieces, not the plan as " +
		"approved, so it is somewhat optimistic about what was known at approval. The newest plan graph is the only " +
		"one the dataset keeps, so the variant on first grades stands in for the plan as approved: it forecasts each " +
		"piece with the grade the first plan gave it. The verdicts use the nested served refit on final grades.\n\n")

	r.printf("### Total cost\n\n")
	sets := []string{forecast.FeatureBase, forecast.FeatureKindEffort, forecast.FeatureCategories}
	servedSets := func() []Predictor {
		ps := make([]Predictor, len(sets))
		for i, s := range sets {
			ps[i] = ServedRefit(s)
		}
		return ps
	}
	var rows []Result
	for _, p := range servedSets() {
		rows = append(rows, r.eval(totalCost, p))
	}
	nested := pick("served refit (nested set)", totalCost, servedSets())
	baseline := r.eval(totalCost, nested)
	first := r.eval(totalCost, firstGrades{pick("served refit (nested set)", totalCost, servedSets())})
	commission := r.eval(totalCost, plusPlan{ridge("commission log-linear", afterPlan, approvalFeatures)})
	median := r.eval(totalCost, MedianOf(totalCost))
	recorded := r.eval(totalCost, Recorded("recorded approval forecast + plan cost (too few for a verdict)", recordedApproval))
	choice := pick("nested: served set or commission log-linear", totalCost,
		append(servedSets(), plusPlan{ridge("commission log-linear", afterPlan, approvalFeatures)}))
	winner := r.eval(totalCost, choice)
	r.printf("%s\n", resultTable(append(rows, baseline, first, commission, winner, median, recorded)))
	r.printf("The commission log-linear model predicts the cost after planning from the log of the summed routing " +
		"estimates of the pieces, the log of the planning time, the summed dependencies and the share of pieces an " +
		"opus model reviews, and adds what planning cost. The nested choice picks, inside each fold, among the three " +
		"served sets and the commission log-linear model.\n\n")
	r.compare(baseline, append(rows, first, commission, winner, median)...)
	r.printf("%s\n\n", nested.line())
	r.printf("%s\n\n", choice.line())
	r.verdict("approval, total cost", baseline, winner)

	r.printf("### Master after planning\n\n")
	master := r.eval(masterCost, &servedMaster{})
	variants := []Result{
		r.eval(masterCost, ridge("log pieces", masterCost, sizeFeatures)),
		r.eval(masterCost, ridge("+ log plan time", masterCost, sizePlanTimeFeatures)),
		r.eval(masterCost, ridge("+ Σ depends_on", masterCost, sizePlanTimeDependsFeatures)),
	}
	r.printf("Each variant is a ridge on the log of the planner's price ratio and the features named, λ nested.\n\n")
	r.printf("%s\n", resultTable(append([]Result{master, r.eval(masterCost, MedianOf(masterCost))}, variants...)))
	r.compare(master, variants...)

	r.printf("### Builders and reviewers\n\n")
	pieces := r.eval(piecesCost, newMidFlight(0, noCorrection))
	piecesMedian := r.eval(piecesCost, MedianOf(piecesCost))
	r.printf("%s\n", resultTable([]Result{pieces, piecesMedian}))
	r.compare(pieces, piecesMedian)
}

func (r *costReport) midFlight(k int) {
	target := remainingCost(k)
	r.printf("## Mid-flight, after %s\n\n", mergedPieces(k))
	r.printf("Scored on commissions with more pieces than %d, on what the remaining pieces' builders and reviewers "+
		"cost. The baseline forecasts them with the served piece models (base set) refitted on the other commissions. "+
		"The correction scales that by exp(mean log miss of the first %s · %d/(%d+κ)). The nested choice picks, inside "+
		"each fold, no correction or κ among 0.5, 1, 2, 4, 8 and 16 (a tie goes to no correction).\n\n", k, mergedPieces(k), k, k)
	baseline := r.eval(target, newMidFlight(k, noCorrection))
	cands := []Predictor{newMidFlight(k, noCorrection)}
	for _, kappa := range midFlightKappas {
		cands = append(cands, newMidFlight(k, kappa))
	}
	corrected := pick("nested correction", target, cands)
	result := r.eval(target, corrected)
	r.printf("%s\n", resultTable([]Result{baseline, result, r.eval(target, MedianOf(target))}))
	r.compare(baseline, result)
	r.printf("%s\n\n", corrected.line())
	r.verdict(fmt.Sprintf("mid-flight k=%d", k), baseline, result)
}

func mergedPieces(k int) string {
	if k == 1 {
		return "1 merged piece"
	}
	return strconv.Itoa(k) + " merged pieces"
}

func (r *costReport) calibration() {
	r.printf("## Calibration\n\n")
	r.printf("For the nested choice of each moment: the share of actuals inside its P15–P85 range, and the factor its " +
		"ranges would have to be widened by (in log terms, around the P50) to hold 70%%.\n\n")
	rows := make([][]string, 0, len(r.best))
	for _, b := range r.best {
		width := math.NaN()
		if b.result.N >= minCalibrated {
			width = widthFor(b.result, calibrationShare)
		}
		rows = append(rows, []string{b.moment, b.result.Predictor, strconv.Itoa(b.result.N), percent(b.result.InRange),
			"×" + num(width)})
	}
	r.printf("%s\n", table([]string{"moment", "predictor", "n", "in P15–P85", "width for 70%"}, rows))
	r.printf("A width under 1 means the ranges are wider than they need to be. n/a means fewer than %d scored "+
		"commissions or no range.\n", minCalibrated)
}
