package main

import (
	"fmt"
	"math"
	"testing"

	"github.com/nickreck/guild/cloudapi/wire"
)

// slope predicts the target as a multiple of one feature, fitted through the origin.
type slope struct {
	name    string
	target  Target
	feature func(Commission) float64
	k       float64
}

func (s *slope) Name() string { return s.name }

func (s *slope) Fit(train []Commission) {
	var xy, xx float64
	for _, c := range train {
		y, _ := s.target.Of(c)
		x := s.feature(c)
		xy, xx = xy+x*y, xx+x*x
	}
	s.k = xy / xx
}

func (s *slope) Predict(c Commission) Forecast {
	p := s.k * s.feature(c)
	return Forecast{P50: p, Low: p / 1.5, High: p * 1.5}
}

var total = Target{Name: "total", Of: func(c Commission) (float64, bool) { return float64(c.TotalMicros), c.TotalMicros > 0 }}

func pieces(c Commission) float64 { return float64(c.CommissionRecord.Pieces) }

func repos(c Commission) float64 { return float64(c.Repos) }

// synthetic is n commissions whose total is f(pieces, i); repos vary independently of it.
func synthetic(n int, f func(pieces, i int) float64) []Commission {
	cs := make([]Commission, n)
	for i := range cs {
		p := 1 + i%7
		cs[i] = Commission{CommissionRecord: wire.CommissionRecord{WorkID: fmt.Sprintf("w%02d", i), Pieces: p, Repos: 1 + (i*5)%3,
			TotalMicros: int64(math.Round(f(p, i)))}}
	}
	return cs
}

// noise is a fixed, deterministic factor between about 0.5 and 2.
func noise(i int) float64 { return math.Exp(0.7 * math.Sin(float64(i)*2.3)) }

func TestLeaveOneOutOnAnExactModelMissesByNothing(t *testing.T) {
	cs := synthetic(20, func(p, _ int) float64 { return 2e6 * float64(p) })
	r := Evaluate(cs, total, &slope{name: "slope", target: total, feature: pieces})
	if r.N != 20 || math.Abs(r.Miss-1) > 1e-9 || math.Abs(r.Bias-1) > 1e-9 || r.InRange != 1 {
		t.Errorf("result %+v, want n 20, miss 1.000, bias 1, all in range", r)
	}
	if num(r.Miss) != "1.00" {
		t.Errorf("miss reads %s, want 1.00", num(r.Miss))
	}
}

func TestEvaluateNeverTrainsOnTheCommissionItPredicts(t *testing.T) {
	cs := synthetic(5, func(p, _ int) float64 { return 1e6 * float64(p) })
	spy := &trainSpy{}
	Evaluate(cs, total, spy)
	if spy.leaks != 0 || spy.fits != 5 {
		t.Errorf("fitted %d times, trained on the predicted commission %d times", spy.fits, spy.leaks)
	}
}

// trainSpy counts fits whose training set held the commission predicted next.
type trainSpy struct {
	train       map[string]bool
	fits, leaks int
}

func (s *trainSpy) Name() string { return "spy" }

func (s *trainSpy) Fit(train []Commission) {
	s.fits++
	s.train = map[string]bool{}
	for _, c := range train {
		s.train[c.WorkID] = true
	}
}

func (s *trainSpy) Predict(c Commission) Forecast {
	if s.train[c.WorkID] {
		s.leaks++
	}
	return Forecast{P50: 1}
}

func TestScoreReadsBiasRangeAndSkipsWhatItCannotPredict(t *testing.T) {
	pts := []Point{
		{WorkID: "a", Actual: 2, Pred: Forecast{P50: 1, Low: 0.5, High: 3}},
		{WorkID: "b", Actual: 1, Pred: Forecast{P50: 2, Low: 1.5, High: 3}},
		{WorkID: "c", Actual: 4, Pred: Forecast{P50: 1}},
	}
	r := score("p", "t", pts)
	if math.Abs(r.Miss-2) > 1e-12 || math.Abs(r.Bias-math.Pow(4, 1.0/3)) > 1e-12 || r.InRange != 0.5 {
		t.Errorf("result %+v, want miss 2, bias 4^(1/3), half in range", r)
	}
	if r := score("p", "t", pts[2:]); !math.IsNaN(r.InRange) {
		t.Errorf("in range %v without any range, want n/a", r.InRange)
	}
	recorded := Recorded("recorded", func(c Commission) Forecast { return Forecast{P50: float64(c.ForecastP50Micros)} })
	cs := synthetic(4, func(p, _ int) float64 { return 1e6 * float64(p) })
	cs[1].ForecastP50Micros, cs[3].ForecastP50Micros = 2e6, 4e6
	if r := Evaluate(cs, total, recorded); r.N != 2 {
		t.Errorf("scored %d commissions, want only the 2 with a recorded forecast", r.N)
	}
}

func TestCompareIsTheSameForASeedAndOneForTheSamePredictor(t *testing.T) {
	cs := synthetic(30, func(p, i int) float64 { return 1e6 * float64(p) * noise(i) })
	a := Evaluate(cs, total, &slope{name: "pieces", target: total, feature: pieces})
	b := Evaluate(cs, total, MedianOf(total))
	r1, lo1, hi1 := Compare(a, b, 7)
	r2, lo2, hi2 := Compare(a, b, 7)
	if r1 != r2 || lo1 != lo2 || hi1 != hi2 {
		t.Errorf("seed 7 gave %v [%v, %v] then %v [%v, %v]", r1, lo1, hi1, r2, lo2, hi2)
	}
	if _, lo3, hi3 := Compare(a, b, 8); lo3 == lo1 && hi3 == hi1 {
		t.Error("another seed gave the very same interval")
	}
	if !(lo1 <= r1 && r1 <= hi1) {
		t.Errorf("ratio %v outside its interval [%v, %v]", r1, lo1, hi1)
	}
	same := Evaluate(cs, total, &slope{name: "pieces again", target: total, feature: pieces})
	if r, lo, hi := Compare(a, same, 1); r != 1 || lo > 1 || hi < 1 {
		t.Errorf("identical predictors: %v [%v, %v], want 1 inside", r, lo, hi)
	}
}

func TestCompareUsesOnlyCommissionsBothScored(t *testing.T) {
	a := Result{Points: []Point{{WorkID: "x", Actual: 2, Pred: Forecast{P50: 1}}, {WorkID: "y", Actual: 1, Pred: Forecast{P50: 1}}}}
	b := Result{Points: []Point{{WorkID: "y", Actual: 1, Pred: Forecast{P50: 2}}}}
	if r, _, _ := Compare(a, b, 1); r != 0.5 {
		t.Errorf("ratio %v, want 0.5 from y alone", r)
	}
	if r, lo, hi := Compare(a, Result{}, 1); !math.IsNaN(r) || verdict(lo, hi) != "too little data" {
		t.Errorf("no shared commission gave %v [%v, %v]", r, lo, hi)
	}
}

func TestNestedPicksTheTrueModel(t *testing.T) {
	cs := synthetic(21, func(p, i int) float64 { return 3e6 * float64(p) * (1 + 0.05*math.Sin(float64(i))) })
	byRepos := &slope{name: "repos", target: total, feature: repos}
	byPieces := &slope{name: "pieces", target: total, feature: pieces}
	n := &Nested{Label: "nested", Target: total, Candidates: []Predictor{byRepos, byPieces}}
	n.Fit(cs)
	if n.Chosen() != "pieces" {
		t.Fatalf("chose %q, want pieces", n.Chosen())
	}
	if got := n.Predict(cs[0]).P50; math.Abs(got/float64(cs[0].TotalMicros)-1) > 0.1 {
		t.Errorf("predicted %v for %d", got, cs[0].TotalMicros)
	}
	r := Evaluate(cs, total, n)
	if r.N != 21 || r.Miss > 1.06 {
		t.Errorf("nested out of sample: %+v", r)
	}
}

func TestNestedWithNothingToChooseFromPredictsNothing(t *testing.T) {
	n := &Nested{Label: "nested", Target: total, Candidates: []Predictor{Recorded("none", func(Commission) Forecast { return Forecast{} })}}
	n.Fit(synthetic(5, func(p, _ int) float64 { return float64(p) }))
	if n.Chosen() != "" || n.Predict(Commission{}).P50 != 0 {
		t.Errorf("chose %q", n.Chosen())
	}
}

func TestMedianOfPredictsTheTrainingMedianAndRange(t *testing.T) {
	cs := synthetic(7, func(p, _ int) float64 { return float64(p) })
	m := MedianOf(total)
	m.Fit(cs)
	if f := m.Predict(Commission{}); f.P50 != 4 || math.Abs(f.Low-1.9) > 1e-9 || math.Abs(f.High-6.1) > 1e-9 {
		t.Errorf("forecast %+v, want 4 (1.9 to 6.1)", f)
	}
	if r := Evaluate(cs[:1], total, MedianOf(total)); r.N != 0 {
		t.Errorf("a median of nothing was scored: %+v", r)
	}
}

func servedCommission(id, builder string) Commission {
	p := wire.PieceRecord{WorkID: id, PieceID: "p1", Status: wire.PieceMerged, Grade: 3, Yes: 2, Blast: 2, Specificity: 0.5,
		Kind: "backend", Builder: builder, Reviewer: "sonnet", BuilderRatio: 1, ReviewerRatio: 1,
		BuilderMicros: 2_000_000, ReviewerMicros: 300_000, DurationSec: 1200}
	return Commission{CommissionRecord: wire.CommissionRecord{WorkID: id, Finished: true, Pieces: 1, Planner: "opus", PlannerRatio: 5,
		PlanMicros: 1_000_000, MasterMicros: 500_000, TotalMicros: 3_800_000, PlanSec: 600}, Pieces: []wire.PieceRecord{p}}
}

func TestServedRefitAddsWhatPlanningCostToTheForecast(t *testing.T) {
	s := ServedRefit("base")
	s.Fit([]Commission{servedCommission("a", "sonnet"), servedCommission("b", "sonnet")})
	f := s.Predict(servedCommission("c", "sonnet"))
	if f.P50 <= 1_000_000 || f.Low <= 1_000_000 || f.Low >= f.P50 || f.High <= f.P50 {
		t.Errorf("forecast %+v, want planning's 1000000 plus a range around a positive cost", f)
	}
	if f := s.Predict(servedCommission("d", "no-such-model")); f.P50 != 0 {
		t.Errorf("a builder without a price was forecast %+v, want none", f)
	}
}

func TestQuantileInterpolates(t *testing.T) {
	if q := quantile([]float64{1, 2, 3, 4}, 0.5); q != 2.5 {
		t.Errorf("median of 1..4 is %v", q)
	}
	if q := quantile([]float64{5}, 0.975); q != 5 {
		t.Errorf("quantile of one value is %v", q)
	}
	if !math.IsNaN(median(nil)) {
		t.Error("the median of nothing must be NaN")
	}
}

// targetSpy predicts 1 and counts the commissions without the target it was fitted on.
type targetSpy struct{ without int }

func (s *targetSpy) Name() string { return "target spy" }

func (s *targetSpy) Fit(train []Commission) {
	for _, c := range train {
		if _, ok := total.Of(c); !ok {
			s.without++
		}
	}
}

func (s *targetSpy) Predict(Commission) Forecast { return Forecast{P50: 1} }

func TestNestedFitsTheChosenCandidateOnlyOnCommissionsWithTheTarget(t *testing.T) {
	cs := synthetic(6, func(p, _ int) float64 { return float64(p) })
	cs[2].TotalMicros = 0
	spy := &targetSpy{}
	n := &Nested{Label: "nested", Target: total, Candidates: []Predictor{spy}}
	n.Fit(cs)
	if n.Chosen() != "target spy" || spy.without != 0 {
		t.Errorf("chose %q; fitted on %d commissions without the target", n.Chosen(), spy.without)
	}
}

func TestComparePerfectBaselineGivesNoInterval(t *testing.T) {
	cs := synthetic(10, func(p, i int) float64 { return 1e6 * float64(p) * noise(i) })
	perfect := Evaluate(cs, total, Recorded("perfect", func(c Commission) Forecast { return Forecast{P50: float64(c.TotalMicros)} }))
	other := Evaluate(cs, total, MedianOf(total))
	_, lo, hi := Compare(other, perfect, 1)
	if !math.IsNaN(lo) || !math.IsNaN(hi) || verdict(lo, hi) != "too little data" {
		t.Errorf("against a perfect baseline the interval is [%v, %v], want n/a", lo, hi)
	}
}
