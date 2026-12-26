package main

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/nickreck/guild/cloudapi/wire"
)

// costPiece is a merged piece whose builder and reviewer cost follow its grade and yes count
// exactly, times the commission's factor.
func costPiece(work string, i int, factor float64) wire.PieceRecord {
	grade, yes := 1+i%5, (i*3)%7
	cost := 400_000 * math.Exp(0.3*float64(grade)+0.1*float64(yes)) * factor
	return wire.PieceRecord{WorkID: work, PieceID: fmt.Sprintf("p%d", i), Status: wire.PieceMerged, Kind: "backend",
		Grade: grade, FirstGrade: grade, Yes: yes, Blast: 2, Specificity: 0.5, Builder: "sonnet", Reviewer: "sonnet",
		BuilderRatio: 1, ReviewerRatio: 1, BuilderMicros: int64(cost), ReviewerMicros: int64(cost / 4), DependsOn: i % 2,
		EstLowMicros: int64(cost / 2), EstHighMicros: int64(cost * 2), DurationSec: 600,
		FinishedAt: base.Add(time.Duration(i) * time.Minute)}
}

// costCommission is commission i of a synthetic history: its guess, pieces and costs follow fixed
// models, and its pieces all cost factor times what the piece model says.
func costCommission(i int, factor float64) Commission {
	id := fmt.Sprintf("w%02d", i)
	n := 1 + i%5
	c := Commission{CommissionRecord: wire.CommissionRecord{WorkID: id, Finished: true, Pieces: n, GuessPieces: 1 + (i*3)%6,
		Repos: 1 + i%2, Planner: "opus", PlannerRatio: float64(1 + i%3), DiscoveryDial: 1 + i%5, PlanDetailDial: 1 + (i*2)%5,
		PlanSec: int64(300 + 60*(i%7))}}
	var pieces int64
	for j := range n {
		p := costPiece(id, i+j, factor)
		c.Pieces = append(c.Pieces, p)
		pieces += pieceMicros(p)
	}
	c.PlanMicros = int64(500_000 * math.Pow(guessOrTwo(c), 0.7) * c.PlannerRatio)
	c.MasterMicros = int64(200_000 * math.Pow(float64(n), 1.2) * c.PlannerRatio)
	c.TotalMicros = c.PlanMicros + c.MasterMicros + pieces
	return c
}

func costHistory(n int) []Commission {
	cs := make([]Commission, n)
	for i := range cs {
		cs[i] = costCommission(i, 1)
	}
	return cs
}

// wantRecovered fails unless the predictor misses the target by less than ×1.05 out of sample.
func wantRecovered(t *testing.T, cs []Commission, target Target, p Predictor) {
	t.Helper()
	r := Evaluate(cs, target, p)
	if r.N < len(cs)/2 || !(r.Miss < 1.05) {
		t.Errorf("%s on %s: n %d, miss ×%v, want a miss under ×1.05", p.Name(), target.Name, r.N, r.Miss)
	}
}

func TestLogLinearRecoversAKnownModel(t *testing.T) {
	cs := costHistory(40)
	for i := range cs {
		f, _ := kickoffFeatures(cs[i])
		cs[i].TotalMicros = int64(1e6 * math.Exp(0.8*f[0]+0.5*f[1]-0.1*f[2]+0.05*f[3]+0.2*f[4]))
	}
	wantRecovered(t, cs, totalCost, ridge("kickoff log-linear", totalCost, kickoffFeatures))
}

func TestLogLinearWithTooFewCommissionsPredictsNothing(t *testing.T) {
	l := &logLinear{name: "l", target: totalCost, features: kickoffFeatures, lambda: 1}
	l.Fit(costHistory(3))
	if f := l.Predict(costCommission(9, 1)); f.P50 != 0 {
		t.Errorf("a model fitted on 3 commissions for 5 features predicted %+v", f)
	}
}

func TestCommissionModelsSkipACommissionMissingWhatTheyNeed(t *testing.T) {
	broken := map[string]func(*Commission){
		"no pieces":       func(c *Commission) { c.Pieces = nil },
		"no plan time":    func(c *Commission) { c.PlanSec = 0 },
		"no planner rate": func(c *Commission) { c.PlannerRatio = 0 },
	}
	for name, breakIt := range broken {
		t.Run(name, func(t *testing.T) {
			cs := costHistory(30)
			breakIt(&cs[0])
			for _, f := range []features{kickoffFeatures, approvalFeatures, sizeFeatures, sizePlanTimeFeatures,
				sizePlanTimeDependsFeatures} {
				if _, ok := f(cs[0]); ok {
					t.Error("a feature function took the commission")
				}
			}
			l := &logLinear{name: "l", target: totalCost, features: approvalFeatures, lambda: 1}
			l.Fit(cs)
			if !l.ok || math.IsNaN(l.model.Sigma) {
				t.Fatalf("the model did not fit on the others: %+v", l.model)
			}
			if f := l.Predict(cs[0]); f.P50 != 0 {
				t.Errorf("the commission was forecast %+v", f)
			}
			if f := (&servedMaster{model: l.model}).Predict(cs[0]); f.P50 != 0 {
				t.Errorf("the served master forecast it %+v", f)
			}
			r := Evaluate(cs, totalCost, ridge("r", totalCost, approvalFeatures))
			if r.N != len(cs)-1 || math.IsNaN(r.Miss) {
				t.Errorf("scored %d of %d with miss %v, want every other commission scored", r.N, len(cs), r.Miss)
			}
		})
	}
}

func TestScalesLeaveAConstantFeatureAlone(t *testing.T) {
	got := scales([][]float64{{1, 5}, {3, 5}})
	if got[0] != 1 || got[1] != 1 {
		t.Errorf("scales %v, want the standard deviation 1 and 1 for the constant", got)
	}
	if scales(nil) != nil {
		t.Error("scales of no rows is not nil")
	}
}

func TestServedPlanningRecoversAKnownModel(t *testing.T) {
	wantRecovered(t, costHistory(40), planCost, &servedPlanning{})
}

func TestServedMasterRecoversAKnownModel(t *testing.T) {
	wantRecovered(t, costHistory(40), masterCost, &servedMaster{})
}

func TestApprovalLogLinearPlusPlanRecoversAKnownModel(t *testing.T) {
	cs := costHistory(40)
	for i := range cs {
		f, _ := approvalFeatures(cs[i])
		cs[i].TotalMicros = cs[i].PlanMicros + int64(math.Exp(1.1*f[0]-0.2*f[1]+0.05*f[2]+0.3*f[3]))
	}
	wantRecovered(t, cs, totalCost, plusPlan{ridge("commission log-linear", afterPlan, approvalFeatures)})
}

func TestServedPiecesRecoverAKnownModel(t *testing.T) {
	cs := costHistory(40)
	wantRecovered(t, cs, piecesCost, newMidFlight(0, noCorrection))
	wantRecovered(t, cs, remainingCost(2), newMidFlight(2, noCorrection))
}

func TestMidFlightCorrectionRecoversACommissionsFactor(t *testing.T) {
	cs := costHistory(40)
	for i := range cs {
		cs[i] = costCommission(i, 0.5+float64(i%4)*0.5)
	}
	k := 3
	target := remainingCost(k)
	plain := Evaluate(cs, target, newMidFlight(k, noCorrection))
	cands := make([]Predictor, len(midFlightKappas))
	for i, kappa := range midFlightKappas {
		cands[i] = newMidFlight(k, kappa)
	}
	corrected := Evaluate(cs, target, pick("corrected", target, cands))
	if !(corrected.Miss < plain.Miss) || corrected.N != plain.N {
		t.Errorf("corrected miss ×%v (n %d), uncorrected ×%v (n %d): want the correction to help on the same commissions",
			corrected.Miss, corrected.N, plain.Miss, plain.N)
	}
}

func TestMidFlightShrinksTheMergedPiecesMiss(t *testing.T) {
	plain, corrected := newMidFlight(2, noCorrection), newMidFlight(2, 1)
	plain.Fit(costHistory(30))
	corrected.Fit(costHistory(30))
	twice := costCommission(4, 2)
	got := corrected.Predict(twice).P50 / plain.Predict(twice).P50
	if want := math.Pow(2, 2.0/3); math.Abs(got-want) > 0.02 {
		t.Errorf("correction ×%v, want 2^(2/(2+1)) = ×%v", got, want)
	}
}

func TestMidFlightIgnoresPiecesFinishedAfterTheKth(t *testing.T) {
	m := newMidFlight(2, 1)
	m.Fit(costHistory(30))
	c := costCommission(4, 2)
	reversed := Commission{CommissionRecord: c.CommissionRecord}
	for i := len(c.Pieces) - 1; i >= 0; i-- {
		reversed.Pieces = append(reversed.Pieces, c.Pieces[i])
	}
	want := m.Predict(c)
	if got := m.Predict(reversed); got != want {
		t.Errorf("the order of the pieces changed the forecast: %+v, want %+v", got, want)
	}
	last := byFinish(c.Pieces)[len(c.Pieces)-1]
	for i := range reversed.Pieces {
		if reversed.Pieces[i].PieceID == last.PieceID {
			reversed.Pieces[i].BuilderMicros *= 50
		}
	}
	if got := m.Predict(reversed); got != want {
		t.Errorf("the cost of a piece finished after the 2nd changed the forecast: %+v, want %+v", got, want)
	}
	first := byFinish(c.Pieces)[0]
	for i := range reversed.Pieces {
		if reversed.Pieces[i].PieceID == first.PieceID {
			reversed.Pieces[i].BuilderMicros *= 50
		}
	}
	if got := m.Predict(reversed); got.P50 <= want.P50 {
		t.Errorf("a costlier first piece left the forecast at %v, want more than %v", got.P50, want.P50)
	}
}

func TestMidFlightNeedsMorePiecesThanItHasSeen(t *testing.T) {
	m := newMidFlight(3, 1)
	m.Fit(costHistory(30))
	c := costCommission(2, 1)
	if len(c.Pieces) != 3 {
		t.Fatalf("fixture has %d pieces, want 3", len(c.Pieces))
	}
	if f := m.Predict(c); f.P50 != 0 {
		t.Errorf("a commission with no piece left was forecast %+v", f)
	}
	if _, ok := remainingCost(3).Of(c); ok {
		t.Error("a commission with no piece left has a remaining cost")
	}
}

func TestRecordedSkipsCommissionsWithoutAForecast(t *testing.T) {
	cs := costHistory(6)
	for i := range 3 {
		cs[i].ForecastP50Micros, cs[i].ForecastLowMicros, cs[i].ForecastHighMicros = 1_000_000, 500_000, 2_000_000
		cs[i].PlanningP50Micros = 700_000
	}
	approval := Evaluate(cs, totalCost, Recorded("approval", recordedApproval))
	planning := Evaluate(cs, planCost, Recorded("planning", recordedPlanning))
	if approval.N != 3 || planning.N != 3 {
		t.Errorf("scored %d approval and %d planning forecasts, want the 3 commissions that carry one", approval.N, planning.N)
	}
	got := recordedApproval(cs[0])
	plan := float64(cs[0].PlanMicros)
	if got != (Forecast{P50: plan + 1_000_000, Low: plan + 500_000, High: plan + 2_000_000}) {
		t.Errorf("recorded approval %+v, want the forecast plus planning's %v", got, plan)
	}
}

func TestPlusPlanAddsPlanningAndPassesOnNoForecast(t *testing.T) {
	c := costCommission(1, 1)
	got := plusPlan{Recorded("r", func(Commission) Forecast { return Forecast{P50: 10, Low: 5, High: 20} })}.Predict(c)
	plan := float64(c.PlanMicros)
	if got != (Forecast{P50: plan + 10, Low: plan + 5, High: plan + 20}) {
		t.Errorf("forecast %+v, want planning's %v added to each", got, plan)
	}
	if f := (plusPlan{Recorded("none", func(Commission) Forecast { return Forecast{} })}).Predict(c); f.P50 != 0 {
		t.Errorf("no forecast became %+v", f)
	}
}

func TestFirstGradesForecastsWithTheFirstPlansGrade(t *testing.T) {
	served := ServedRefit("base")
	served.Fit(costHistory(30))
	c := costCommission(3, 1)
	regraded := c
	regraded.Pieces = append([]wire.PieceRecord(nil), c.Pieces...)
	regraded.Pieces[0].Grade = 5
	if got, want := (firstGrades{served}).Predict(regraded), served.Predict(c); got != want {
		t.Errorf("first grades forecast %+v, want %+v (the forecast at the first grade)", got, want)
	}
	if regraded.Pieces[0].Grade != 5 {
		t.Error("firstGrades changed the commission it was given")
	}
}

func TestWidthForIsTheWideningThatHoldsTheShare(t *testing.T) {
	r := Result{Points: []Point{
		{Actual: 2, Pred: Forecast{P50: 1, Low: 0.5, High: 2}},    // needs ×1
		{Actual: 4, Pred: Forecast{P50: 1, Low: 0.5, High: 2}},    // needs ×2
		{Actual: 0.5, Pred: Forecast{P50: 1, Low: 0.25, High: 2}}, // needs ×0.5
		{Actual: 3, Pred: Forecast{P50: 1}},                       // no range
	}}
	if got := widthFor(r, 0.5); math.Abs(got-1) > 1e-9 {
		t.Errorf("width for half %v, want 1", got)
	}
	if got := widthFor(Result{}, 0.7); !math.IsNaN(got) {
		t.Errorf("width with no ranges %v, want NaN", got)
	}
}

func TestPicksCountsEveryChoice(t *testing.T) {
	cs := costHistory(12)
	p := pick("served", totalCost, []Predictor{MedianOf(totalCost), ServedRefit("base")})
	Evaluate(cs, totalCost, p)
	if got := p.counts["median"] + p.counts["served refit (base)"]; got != len(cs) {
		t.Errorf("counted %d choices over %d folds", got, len(cs))
	}
	if !strings.Contains(p.line(), "median ") || !strings.Contains(p.line(), "served refit (base) ") {
		t.Errorf("line %q does not name every candidate", p.line())
	}
}

func TestRunCostWritesEveryMomentAndIsTheSameEveryRun(t *testing.T) {
	ds := Dataset{Commissions: costHistory(24)}
	for i := range ds.Commissions {
		ds.Commissions[i].TotalMicros = int64(float64(ds.Commissions[i].TotalMicros) * noise(i))
	}
	first, err := runCost(ds, Options{Seed: 1})
	if err != nil {
		t.Fatal(err)
	}
	again, err := runCost(ds, Options{Seed: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != 1 || first[0].Topic != "cost" || first[0].Markdown() != again[0].Markdown() {
		t.Fatal("runCost is not one cost section, the same on every run")
	}
	page := first[0].Markdown()
	for _, want := range []string{"## At kickoff", "## At plan approval", "## Mid-flight, after 1 merged piece\n",
		"## Mid-flight, after 2 merged pieces", "## Mid-flight, after 3 merged pieces", "## Calibration",
		"Verdict (kickoff, total cost)", "Verdict (approval, total cost)", "Verdict (mid-flight k=3)",
		"95% interval", "Shared commissions: 24.", "width for 70%", "served pieces refit (no correction) ", "κ=16.0 ",
		"nested: served set or commission log-linear"} {
		if !strings.Contains(page, want) {
			t.Errorf("the page lacks %q", want)
		}
	}
	if strings.Index(page, "Verdict (approval, total cost)") > strings.Index(page, "### Master after planning") {
		t.Error("the approval verdict comes after the master's table, not straight after its own")
	}
	if strings.Contains(page, "%!") {
		t.Error("the page holds a formatting error")
	}
}

func TestRunCostRefusesAnEmptyDataset(t *testing.T) {
	if _, err := runCost(Dataset{}, Options{}); err == nil {
		t.Error("an empty dataset was studied")
	}
}
