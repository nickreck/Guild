package main

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/nickreck/guild/cloudapi/forecast"
	guildconfig "github.com/nickreck/guild/internal/config"
	"github.com/nickreck/guild/internal/factory"
)

// rangeZ is the standard normal quantile of 85%, so ±rangeZ·σ in log space spans P15 to P85.
const rangeZ = 1.0364

// timeLambdas are the ridges the log-linear time models choose between, nested.
var timeLambdas = []float64{0.3, 1, 3, 10}

// fitRidge is the ridge of a model with no choice of lambda: just enough to stay solvable.
const fitRidge = 1e-3

func ownerWaitSec(c Commission) int64 {
	return c.OwnerWaitPlanSec + c.ApprovalWaitSec + c.OwnerWaitBuildSec
}

func agentSec(c Commission) int64 { return c.PlanAgentSec + c.BuildAgentSec }

func buildSec(c Commission) int64 { return c.BuildAgentSec + c.OwnerWaitBuildSec }

func secondsTarget(name string, of func(Commission) int64) Target {
	return Target{name, func(c Commission) (float64, bool) { v := of(c); return float64(v), v > 0 }}
}

var (
	buildTime  = secondsTarget("build time", buildSec)
	buildAgent = secondsTarget("build agent time", func(c Commission) int64 { return c.BuildAgentSec })
	planAgent  = secondsTarget("planning agent time", func(c Commission) int64 { return c.PlanAgentSec })
	ownerWait  = secondsTarget("owner wait", ownerWaitSec)
)

// timePart is one of the five parts WallSec is split into.
type timePart struct {
	name string
	of   func(Commission) int64
}

var timeParts = []timePart{
	{"planning (agent)", func(c Commission) int64 { return c.PlanAgentSec }},
	{"owner wait while planning", func(c Commission) int64 { return c.OwnerWaitPlanSec }},
	{"waiting for plan approval", func(c Commission) int64 { return c.ApprovalWaitSec }},
	{"building (agent)", func(c Commission) int64 { return c.BuildAgentSec }},
	{"owner wait while building", func(c Commission) int64 { return c.OwnerWaitBuildSec }},
}

// shares are the parts of a commission's wall time as fractions of it, in timeParts order; ok is
// false when it has no wall time.
func shares(c Commission) ([]float64, bool) {
	if c.WallSec <= 0 {
		return nil, false
	}
	out := make([]float64, len(timeParts))
	for i, p := range timeParts {
		out[i] = float64(p.of(c)) / float64(c.WallSec)
	}
	return out, true
}

// features is a commission's feature vector, ok false when one cannot be computed (log of 0).
type features func(Commission) ([]float64, bool)

// logLinear is a ridge log-linear model of a target on a feature vector.
type logLinear struct {
	name     string
	target   Target
	features features
	lambda   float64
	model    forecast.LogModel
	fitted   bool
}

func (m *logLinear) Name() string { return m.name }

func (m *logLinear) Fit(train []Commission) {
	var xs [][]float64
	var ys []float64
	for _, c := range having(train, m.target) {
		if x, ok := m.features(c); ok {
			y, _ := m.target.Of(c)
			xs, ys = append(xs, x), append(ys, y)
		}
	}
	m.model, m.fitted = forecast.FitLogRidge(xs, ys, nil, m.lambda)
}

func (m *logLinear) Predict(c Commission) Forecast {
	x, ok := m.features(c)
	if !m.fitted || !ok {
		return Forecast{}
	}
	p := m.model.Median(x)
	w := math.Exp(rangeZ * m.model.Sigma)
	return Forecast{P50: p, Low: p / w, High: p * w}
}

// ridged is a log-linear model whose lambda is chosen among timeLambdas inside every fit.
func ridged(label string, t Target, f features) *Nested {
	n := &Nested{Label: label, Target: t}
	for _, l := range timeLambdas {
		n.Candidates = append(n.Candidates, &logLinear{name: "λ " + num(l), target: t, features: f, lambda: l})
	}
	return n
}

// chainLength is how many pieces the longest dependency chain of the plan holds.
func chainLength(g factory.Graph) int {
	ones := make([]time.Duration, len(g.Pieces))
	for i := range ones {
		ones[i] = time.Second
	}
	return int(factory.EstimateDuration(g, nil, nil, ones, ones, "", len(g.Pieces)).P50 / time.Second)
}

// buildFeatures are [1, log pieces, log longest chain in pieces, mean grade, log planning time]:
// what is known once the plan is approved.
func buildFeatures(c Commission) ([]float64, bool) {
	if c.CommissionRecord.Pieces < 1 || c.PlanSec <= 0 || len(c.Graph.Pieces) == 0 || len(c.Pieces) == 0 {
		return nil, false
	}
	return []float64{1, math.Log(float64(c.CommissionRecord.Pieces)), math.Log(float64(max(chainLength(c.Graph), 1))), meanGrade(c),
		math.Log(float64(c.PlanSec))}, true
}

// planFeatures are the planning-time model's: [1, log of the pieces the sizing model guessed].
func planFeatures(c Commission) ([]float64, bool) {
	if c.GuessPieces < 1 {
		return nil, false
	}
	return []float64{1, math.Log(float64(c.GuessPieces))}, true
}

// skippedBy counts the commissions a feature vector cannot be computed for.
func skippedBy(cs []Commission, f features) int {
	n := 0
	for _, c := range cs {
		if _, ok := f(c); !ok {
			n++
		}
	}
	return n
}

// pieceDurations are how long each merged piece of a commission took, by piece id.
type pieceDurations map[string]time.Duration

func actualDurations(c Commission) pieceDurations {
	d := make(pieceDurations, len(c.Pieces))
	for _, r := range c.Pieces {
		if r.DurationSec > 0 {
			d[r.PieceID] = time.Duration(r.DurationSec) * time.Second
		}
	}
	return d
}

// combiner turns piece durations into a build time.
type combiner func(Commission, pieceDurations) time.Duration

func summed(_ Commission, d pieceDurations) time.Duration {
	var total time.Duration
	for _, x := range d {
		total += x
	}
	return total
}

// criticalPath schedules the plan graph as Guild does, at most guildconfig.DefaultWorkMaxBuilders at
// once; a piece of the graph with no duration (not merged) counts as already done.
func criticalPath(c Commission, d pieceDurations) time.Duration {
	g := c.Graph
	grades := make([]int, len(g.Pieces))
	p50 := make([]time.Duration, len(g.Pieces))
	finished := map[factory.PieceID]bool{}
	gradeOf := make(map[string]int, len(c.Pieces))
	for _, r := range c.Pieces {
		gradeOf[r.PieceID] = r.Grade
	}
	for i, p := range g.Pieces {
		x, ok := d[p.ID]
		if !ok {
			finished[p.ID] = true
		}
		grades[i], p50[i] = gradeOf[p.ID], x
	}
	return factory.EstimateDuration(g, grades, finished, p50, p50, "", guildconfig.DefaultWorkMaxBuilders).P50
}

// actualPieces is an oracle: it combines the durations the pieces actually took.
type actualPieces struct {
	name    string
	combine combiner
}

func (a actualPieces) Name() string     { return a.name }
func (a actualPieces) Fit([]Commission) {}
func (a actualPieces) Predict(c Commission) Forecast {
	return Forecast{P50: a.combine(c, actualDurations(c)).Seconds()}
}

// forecastPieces combines each merged piece's duration forecast, from the served duration model
// (base features) refitted on the training commissions' pieces.
type forecastPieces struct {
	name    string
	combine combiner
	model   forecast.LogModel
}

func (f *forecastPieces) Name() string { return f.name }

func (f *forecastPieces) Fit(train []Commission) {
	var samples []forecast.PieceSample
	for _, c := range train {
		for _, r := range c.Pieces {
			samples = append(samples, pieceSample(r))
		}
	}
	f.model = forecast.Fit(samples, nil, forecast.FeatureBase, forecast.DefaultModels()).Duration
}

func (f *forecastPieces) Predict(c Commission) Forecast {
	traits := make([]forecast.Traits, len(c.Pieces))
	for i, r := range c.Pieces {
		traits[i] = traitsOf(r)
	}
	p50, _ := forecast.PieceTimes(f.model, traits)
	d := make(pieceDurations, len(c.Pieces))
	for i, r := range c.Pieces {
		d[r.PieceID] = p50[i]
	}
	return Forecast{P50: f.combine(c, d).Seconds()}
}

// ownerAsks is how many times the owner was asked: owner questions, plus the plan approval when
// the owner (not the system) approved it.
func ownerAsks(c Commission) int { return c.OwnerQuestions + b2i(c.ApprovalWaitSec > 0) }

func requirementsLevel(c Commission) string { return orDefault(c.Dials.Requirements) }

// ownerWaitModel predicts the owner wait as the training median wait per ask times the mean
// number of asks at the commission's Requirements level (all levels when the level has fewer
// than minLevelN training commissions).
type ownerWaitModel struct {
	perAsk  float64
	asks    float64
	byLevel map[string]float64
}

func (m *ownerWaitModel) Name() string { return "per-ask wait × asks by Requirements" }

func (m *ownerWaitModel) Fit(train []Commission) {
	var perAsk []float64
	total := 0
	sum, n := map[string]int{}, map[string]int{}
	for _, c := range train {
		asks := ownerAsks(c)
		if asks > 0 {
			perAsk = append(perAsk, float64(ownerWaitSec(c))/float64(asks))
		}
		total += asks
		sum[requirementsLevel(c)] += asks
		n[requirementsLevel(c)]++
	}
	m.perAsk, m.asks = median(perAsk), float64(total)/float64(max(len(train), 1))
	m.byLevel = map[string]float64{}
	for level, k := range n {
		if k >= minLevelN {
			m.byLevel[level] = float64(sum[level]) / float64(k)
		}
	}
}

func (m *ownerWaitModel) Predict(c Commission) Forecast {
	asks, ok := m.byLevel[requirementsLevel(c)]
	if !ok {
		asks = m.asks
	}
	return Forecast{P50: m.perAsk * asks}
}

// firstOf predicts with the first of its predictors that can.
type firstOf struct {
	name  string
	preds []Predictor
}

func (f firstOf) Name() string { return f.name }

func (f firstOf) Fit(train []Commission) {
	for _, p := range f.preds {
		p.Fit(train)
	}
}

func (f firstOf) Predict(c Commission) Forecast {
	for _, p := range f.preds {
		if got := p.Predict(c); got.P50 > 0 {
			return got
		}
	}
	return Forecast{}
}

// composed predicts the wall time as agent time plus owner wait: every agent part must predict
// (above 0), the owner wait may be 0.
type composed struct {
	name  string
	agent []Predictor
	owner Predictor
}

func (m composed) Name() string { return m.name }

func (m composed) Fit(train []Commission) {
	for _, p := range append(slices.Clone(m.agent), m.owner) {
		p.Fit(train)
	}
}

// parts are the predicted agent time and owner wait, ok false when an agent part cannot predict.
func (m composed) parts(c Commission) (agent, owner float64, ok bool) {
	for _, p := range m.agent {
		f := p.Predict(c)
		if !(f.P50 > 0) || math.IsInf(f.P50, 0) {
			return 0, 0, false
		}
		agent += f.P50
	}
	return agent, max(m.owner.Predict(c).P50, 0), true
}

func (m composed) Predict(c Commission) Forecast {
	agent, owner, ok := m.parts(c)
	if !ok {
		return Forecast{}
	}
	return Forecast{P50: agent + owner}
}

// actualAmount is an oracle predictor of the amount the commission actually had.
func actualAmount(name string, of func(Commission) int64) Predictor {
	return Recorded(name, func(c Commission) Forecast { return Forecast{P50: float64(of(c))} })
}

// missSplit is the absolute error, in seconds, of the agent and owner parts of a composed
// prediction for each commission it can predict, left one commission out.
func missSplit(cs []Commission, m composed) (agentErr, ownerErr []float64) {
	for i, c := range cs {
		m.Fit(slices.Concat(cs[:i], cs[i+1:]))
		agent, owner, ok := m.parts(c)
		if !ok {
			continue
		}
		agentErr = append(agentErr, math.Abs(float64(agentSec(c))-agent))
		ownerErr = append(ownerErr, math.Abs(float64(ownerWaitSec(c))-owner))
	}
	return agentErr, ownerErr
}

// ownerShare is the owner part's share of the summed error, and the median of each commission's
// own share (a commission with no error at all is left out of the median).
func ownerShare(agentErr, ownerErr []float64) (summed, typical float64) {
	var a, o float64
	var each []float64
	for i := range agentErr {
		a, o = a+agentErr[i], o+ownerErr[i]
		if both := agentErr[i] + ownerErr[i]; both > 0 {
			each = append(each, ownerErr[i]/both)
		}
	}
	return o / (a + o), median(each)
}

func sum(xs []float64) float64 {
	var s float64
	for _, x := range xs {
		s += x
	}
	return s
}

// comparer writes Compare lines against one baseline and counts them.
type comparer struct {
	seed  uint64
	count int
}

func (k *comparer) line(candidate, baseline Result) string {
	k.count++
	return fmt.Sprintf("- %s (on %d shared commissions)\n", strings.TrimSuffix(compareLine(candidate, baseline, k.seed), "."),
		shared(candidate, baseline))
}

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

func hours(sec float64) string { return num(sec / 3600) }

func runTime(ds Dataset, o Options) ([]Section, error) {
	return []Section{timeSection(ds.Commissions, o.Seed)}, nil
}

func timeSection(cs []Commission, seed uint64) Section {
	var b strings.Builder
	k := &comparer{seed: seed}
	fmt.Fprintf(&b, "%d commissions. Every score leaves one commission out; every lambda is chosen inside that fold. Times are in hours. Oracles use what is known only after the build and show a ceiling, not a forecast.\n\n", len(cs))
	b.WriteString(decompositionTable(cs))
	b.WriteString(buildReport(cs, k))
	b.WriteString(ownerReport(cs, k))
	b.WriteString(totalReport(cs, k))
	b.WriteString("## How many comparisons\n\n")
	fmt.Fprintf(&b, "This page makes %d comparisons at 95%% with no correction for multiplicity, so about %s of them could look like a win by chance alone.\n",
		k.count, num(float64(k.count)/20))
	return Section{Topic: "time", Title: "Commission wall time", Body: b.String()}
}

func decompositionTable(cs []Commission) string {
	cols := make([][]float64, len(timeParts))
	secs := make([][]float64, len(timeParts))
	n := 0
	for _, c := range cs {
		s, ok := shares(c)
		if !ok {
			continue
		}
		n++
		for i, x := range s {
			cols[i] = append(cols[i], x)
			secs[i] = append(secs[i], float64(timeParts[i].of(c)))
		}
	}
	var rows [][]string
	for i, p := range timeParts {
		slices.Sort(cols[i])
		rows = append(rows, []string{p.name, percent(quantile(cols[i], 0.5)), percent(quantile(cols[i], 0.85)),
			hours(median(secs[i]))})
	}
	var merge, wall []float64
	for _, c := range cs {
		merge, wall = append(merge, float64(c.MergeWaitSec)), append(wall, float64(c.WallSec))
	}
	slices.Sort(merge)
	var b strings.Builder
	b.WriteString("## Where the wall time goes\n\n")
	fmt.Fprintf(&b, "Wall time runs from the commission's creation to its last piece merged; its five parts add up to it exactly. %d commissions with a wall time; median wall time %s hours.\n\n", n, hours(median(wall)))
	b.WriteString(table([]string{"part", "median share", "P85 share", "median hours"}, rows))
	fmt.Fprintf(&b, "\nAfter the wall time, the wait from the last piece merged to the pull request merged (merge wait) has median %s and P85 %s hours, over %d commissions; it is not part of any prediction below.\n\n",
		hours(quantile(merge, 0.5)), hours(quantile(merge, 0.85)), len(merge))
	return b.String()
}

func buildReport(cs []Commission, k *comparer) string {
	base := Evaluate(cs, buildTime, MedianOf(buildTime))
	recorded := Evaluate(cs, buildTime, Recorded("recorded approval forecast (n=4, no verdict)",
		func(c Commission) Forecast { return Forecast{P50: float64(c.ForecastP50Sec)} }))
	sumActual := Evaluate(cs, buildTime, actualPieces{"oracle: sum of actual piece durations", summed})
	cpActual := Evaluate(cs, buildTime, actualPieces{"oracle: critical path of actual piece durations", criticalPath})
	sumForecast := Evaluate(cs, buildTime, &forecastPieces{name: "sum of forecast piece durations", combine: summed})
	cpForecast := Evaluate(cs, buildTime, &forecastPieces{name: "critical path of forecast piece durations", combine: criticalPath})
	linear := Evaluate(cs, buildTime, ridged("log-linear (nested λ)", buildTime, buildFeatures))
	var b strings.Builder
	b.WriteString("## Build time\n\n")
	b.WriteString("Build time runs from the plan's approval to the last piece merged (building plus owner wait while building). Critical paths schedule the plan graph as Guild does, at most " +
		strconv.Itoa(guildconfig.DefaultWorkMaxBuilders) + " pieces at once (the default; the snapshot's own setting is not read), with unmerged pieces counted as done. Forecast piece durations come from the served duration model on base features, refitted on the other commissions. The log-linear model is on [log pieces, log longest chain in pieces, mean grade, log planning time].\n\n")
	b.WriteString(resultTable([]Result{base, recorded, sumActual, cpActual, sumForecast, cpForecast, linear}))
	fmt.Fprintf(&b, "\nThe log-linear model skips %d commissions with no plan graph, no piece or no planning time.\n\n", skippedBy(cs, buildFeatures))
	b.WriteString("Against the median:\n\n")
	for _, r := range []Result{sumActual, cpActual, sumForecast, cpForecast, linear} {
		b.WriteString(k.line(r, base))
	}
	b.WriteString("\nCritical path against the sum:\n\n")
	b.WriteString(k.line(cpActual, sumActual))
	b.WriteString(k.line(cpForecast, sumForecast))
	b.WriteString("\n")
	return b.String()
}

func ownerReport(cs []Commission, k *comparer) string {
	zero := 0
	for _, c := range cs {
		if ownerWaitSec(c) == 0 {
			zero++
		}
	}
	base := Evaluate(cs, ownerWait, MedianOf(ownerWait))
	model := Evaluate(cs, ownerWait, &ownerWaitModel{})
	var b strings.Builder
	b.WriteString("## Owner wait\n\n")
	fmt.Fprintf(&b, "Owner wait is the time an approval request or owner question waited for its answer (overlaps counted once), including the wait for the plan approval. %d of %d commissions had none; a miss factor cannot score a wait of 0, so the table scores the %d with some, and the prediction is trained on all. An ask is an owner question, or the plan approval when the owner approved it (the system approved most plans without asking).\n\n",
		zero, len(cs), len(cs)-zero)
	b.WriteString(resultTable([]Result{base, model}))
	b.WriteString("\n")
	b.WriteString(k.line(model, base))
	b.WriteString("\n")
	return b.String()
}

func recordedPlanning() Predictor {
	return Recorded("recorded planning estimate", func(c Commission) Forecast { return Forecast{P50: float64(c.PlanningP50Sec)} })
}

func refitPlanning() Predictor {
	return &logLinear{name: "refit on log guessed pieces", target: planAgent, features: planFeatures, lambda: fitRidge}
}

func planPredictor() Predictor {
	return firstOf{"recorded planning estimate, else refit, else median", []Predictor{recordedPlanning(), refitPlanning(), MedianOf(planAgent)}}
}

func totalReport(cs []Commission, k *comparer) string {
	planRows := []Result{
		Evaluate(cs, planAgent, MedianOf(planAgent)),
		Evaluate(cs, planAgent, recordedPlanning()),
		Evaluate(cs, planAgent, refitPlanning()),
		Evaluate(cs, planAgent, planPredictor()),
	}
	full := composed{"planning + build agent + owner wait", []Predictor{planPredictor(), ridged("build agent", buildAgent, buildFeatures)}, &ownerWaitModel{}}
	ownerKnown := composed{"oracle: the same with the actual owner wait", full.agent, actualAmount("actual owner wait", ownerWaitSec)}
	agentKnown := composed{"oracle: the actual agent time with the predicted owner wait",
		[]Predictor{actualAmount("actual agent time", agentSec)}, &ownerWaitModel{}}
	base := Evaluate(cs, wallTime, MedianOf(wallTime))
	total := Evaluate(cs, wallTime, full)
	rows := []Result{base, total, Evaluate(cs, wallTime, ownerKnown), Evaluate(cs, wallTime, agentKnown)}
	agentErr, ownerErr := missSplit(having(cs, wallTime), full)

	var b strings.Builder
	b.WriteString("## Planning agent time\n\n")
	fmt.Fprintf(&b, "The planning estimate is recorded at kickoff from the sizing model's guess (it predicts planning until the plan is ready, owner waits included); the refit is the same kind of model, log-linear on log guessed pieces, fitted on the other commissions' planning agent time. It skips %d commissions with no guess.\n\n",
		skippedBy(cs, planFeatures))
	b.WriteString(resultTable(planRows))
	b.WriteString("\n## Total wall time\n\n")
	b.WriteString("The composed prediction adds the planning prediction above, the build agent time (the log-linear build model, nested λ, fitted on build agent time) and the owner-wait prediction. A recorded planning estimate includes owner waits while planning, which the owner-wait part also counts (the decomposition above shows how small that part is).\n\n")
	b.WriteString(resultTable(rows))
	b.WriteString("\n")
	b.WriteString(k.line(total, base))
	b.WriteString("\n### Owner wait against agent time\n\n")
	summed, typical := ownerShare(agentErr, ownerErr)
	fmt.Fprintf(&b, "Over %d commissions the composed prediction misses agent time by %s hours in all and owner wait by %s hours: owner wait is %s of the summed absolute error, and %s of a typical commission's (the median of each commission's own share). The two oracle rows show the same from the other side: the miss left when one part is known exactly.\n\n",
		len(agentErr), hours(sum(agentErr)), hours(sum(ownerErr)), percent(summed), percent(typical))
	return b.String()
}
