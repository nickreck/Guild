package main

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/nickreck/guild/cloudapi/wire"
	"github.com/nickreck/guild/internal/factory"
)

// fixtureGradeJSON are stored grades as Guild wrote them for the shipped rubric (weights 0.20,
// 0.15, 0.15, 0.10, 0.05, 0.05, 0.15, 0.15): means 1, 3 and exactly 2.5, which rounds up.
var fixtureGradeJSON = []string{
	`{"mean":1,"computed":1,"floor":0,"final":1,"categories":[{"id":"ambiguity","score":1},{"id":"blast_radius","score":1},{"id":"security","score":1},{"id":"external_impact","score":1},{"id":"cost","score":1},{"id":"latency","score":1},{"id":"novelty","score":1},{"id":"verifiability","score":1}]}`,
	`{"mean":3,"computed":3,"floor":3,"final":3,"categories":[{"id":"ambiguity","score":3},{"id":"blast_radius","score":3},{"id":"security","score":4},{"id":"external_impact","score":1},{"id":"cost","score":1},{"id":"latency","score":3},{"id":"novelty","score":4},{"id":"verifiability","score":3}]}`,
	`{"mean":2.5,"computed":3,"floor":0,"final":3,"categories":[{"id":"ambiguity","score":4},{"id":"blast_radius","score":3},{"id":"security","score":1},{"id":"external_impact","score":1},{"id":"cost","score":1},{"id":"latency","score":1},{"id":"novelty","score":3},{"id":"verifiability","score":3}]}`,
}

func TestRecomputedShippedGradeEqualsComputedOnStoredGrades(t *testing.T) {
	for i, raw := range fixtureGradeJSON {
		var g factory.Grade
		if err := json.Unmarshal([]byte(raw), &g); err != nil {
			t.Fatal(err)
		}
		got, ok := shippedGrade(g)
		if !ok || got != g.Computed {
			t.Errorf("fixture %d: recomputed %d (ok %v), stored computed %d", i, got, ok, g.Computed)
		}
	}
}

func TestShippedGradeAgreesWithGradePiece(t *testing.T) {
	r := factory.DefaultGrading()
	p := factory.Piece{ID: "p", Facts: map[string]factory.FactAnswer{
		"design_choices_remain": {Yes: true}, "new_mechanism": {Yes: true}, "needs_harness_or_fixtures": {Yes: true}}}
	g := factory.GradePiece(p, 0, r, nil)
	if got, ok := shippedGrade(g); !ok || got != g.Computed {
		t.Errorf("recomputed %d (ok %v), GradePiece computed %d", got, ok, g.Computed)
	}
}

// shippedIDs are the shipped rubric's categories in rubric order.
var shippedIDs = []string{"ambiguity", "blast_radius", "security", "external_impact", "cost", "latency", "novelty", "verifiability"}

// gradeWith is a grade with the given scores, every other category of ids at 1, Computed and
// Final set from the shipped weights.
func gradeWith(ids []string, scores map[string]int) factory.Grade {
	g := factory.Grade{}
	for _, id := range ids {
		g.Categories = append(g.Categories, factory.CategoryScore{ID: id, Score: max(1, scores[id])})
	}
	g.Computed, _ = shippedGrade(g)
	g.Final = g.Computed
	return g
}

func TestFormulasTreatAMissingCategoryAsMissing(t *testing.T) {
	g := gradeWith(shippedIDs, map[string]int{"novelty": 5})
	if _, ok := categoryScore("history").of(g, wire.PieceRecord{}); ok {
		t.Error("a category the piece's rubric lacks was scored")
	}
	if x, ok := categoryScore("novelty").of(g, wire.PieceRecord{}); !ok || x != 5 {
		t.Errorf("novelty scored %v (ok %v), want 5", x, ok)
	}
	extended := gradeWith(append(shippedIDs, "history"), map[string]int{"history": 5})
	if m, _ := weightedMean(extended, factory.DefaultWeights()); m != 1 {
		t.Errorf("shipped weights mean %v, want 1: a category without a shipped weight counts for nothing", m)
	}
	if m, _ := equalMean(extended); math.Abs(m-13.0/9) > 1e-12 {
		t.Errorf("equal-weight mean %v, want 13/9", m)
	}
	if _, ok := weightedMean(extended, factory.Weights{"other": 1}); ok {
		t.Error("a mean was given although no category of the piece has weight")
	}
}

func TestGradeSummaries(t *testing.T) {
	g := gradeWith(shippedIDs, map[string]int{"security": 4, "novelty": 3})
	g.Categories[0].Yes = []string{"a", "b"}
	g.Categories[0].Code = []string{"b"}
	g.Categories[2].Code = []string{"c"}
	if x, _ := maxScore(g); x != 4 {
		t.Errorf("max %v, want 4", x)
	}
	if x, _ := topTwoMean(g); x != 3.5 {
		t.Errorf("top-2 mean %v, want 3.5", x)
	}
	if x, ok := trueFacts(g); !ok || x != 3 {
		t.Errorf("true facts %v (ok %v), want 3 (a fact both planner and code set counts once)", x, ok)
	}
	if _, ok := topTwoMean(factory.Grade{Categories: g.Categories[:1]}); ok {
		t.Error("a top-2 mean of one category")
	}
}

func TestTrueFactsIsMissingWhenTheGradeRecordsNoFacts(t *testing.T) {
	var factless factory.Grade
	if err := json.Unmarshal([]byte(fixtureGradeJSON[1]), &factless); err != nil {
		t.Fatal(err)
	}
	if _, ok := trueFacts(factless); ok {
		t.Error("a grade with no fact record was counted as having no true facts")
	}
	none := gradeWith(shippedIDs, nil)
	none.Categories[0].Yes, none.Categories[0].Code = []string{}, []string{}
	if x, ok := trueFacts(none); !ok || x != 0 {
		t.Errorf("a grade recording no true facts gave %v (ok %v), want 0", x, ok)
	}
	fromFacts := gradeWith(shippedIDs, nil)
	fromFacts.Facts = []factory.FactResult{{ID: "a"}, {ID: "b"}}
	if x, ok := trueFacts(fromFacts); !ok || x != 2 {
		t.Errorf("facts list only gave %v (ok %v), want 2", x, ok)
	}
	c := Commission{Pieces: []wire.PieceRecord{{PieceID: "a"}, {PieceID: "b"}}, Grades: map[string]factory.Grade{"a": factless, "b": none}}
	if n := piecesWithout([]Commission{c}, trueFacts); n != 1 {
		t.Errorf("%d pieces without facts, want 1", n)
	}
}

func TestCountRecomputeSplitsShippedAndOtherRubrics(t *testing.T) {
	good := gradeWith(shippedIDs, map[string]int{"novelty": 4})
	wrong := gradeWith(shippedIDs, nil)
	wrong.Computed = 4
	other := gradeWith(append(shippedIDs, "history"), nil)
	other.Computed = 2
	c := Commission{CommissionRecord: wire.CommissionRecord{WorkID: "w"},
		Pieces: []wire.PieceRecord{{PieceID: "a"}, {PieceID: "b"}, {PieceID: "c"}, {PieceID: "ungraded"}},
		Grades: map[string]factory.Grade{"a": good, "b": wrong, "c": other}}
	got := countRecompute([]Commission{c})
	if want := (recomputeCounts{shipped: 2, shippedMismatch: 1, other: 1, otherMismatch: 1}); got != want {
		t.Errorf("counts %+v, want %+v", got, want)
	}
}

// pieceCosts is a synthetic commission's pieces: amounts drawn from a known model of the grades.
type pieceCosts func(g factory.Grade, ratio float64, rng *rand.Rand) (builder, reviewer, seconds float64)

// syntheticRubric is n commissions of 2 to 5 pieces with random category scores and price
// ratios, every amount from the model.
func syntheticRubric(n int, seed uint64, model pieceCosts) []Commission {
	rng := rand.New(rand.NewPCG(seed, 0))
	ratios := []float64{1, 2, 5}
	var cs []Commission
	for i := range n {
		c := Commission{CommissionRecord: wire.CommissionRecord{WorkID: fmt.Sprintf("w%02d", i), TotalMicros: 1},
			Grades: map[string]factory.Grade{}}
		for j := range 2 + rng.IntN(4) {
			scores := map[string]int{}
			for _, id := range shippedIDs {
				scores[id] = 1 + rng.IntN(5)
			}
			g := gradeWith(shippedIDs, scores)
			ratio := ratios[rng.IntN(len(ratios))]
			b, r, s := model(g, ratio, rng)
			id := fmt.Sprintf("p%d", j)
			c.Grades[id] = g
			c.Pieces = append(c.Pieces, wire.PieceRecord{WorkID: c.WorkID, PieceID: id, Grade: g.Final, Tier: g.Final,
				BuilderRatio: ratio, ReviewerRatio: ratio, BuilderMicros: int64(b), ReviewerMicros: int64(r), DurationSec: int64(s)})
		}
		cs = append(cs, c)
	}
	return cs
}

func byFinalGrade(g factory.Grade, ratio float64, _ *rand.Rand) (float64, float64, float64) {
	f := float64(g.Final)
	return 1e6 * math.Exp(0.4*f) * ratio, 2e5 * math.Exp(0.2*f) * ratio, 600 * math.Exp(0.3*f)
}

func TestRolledRecoversAKnownModel(t *testing.T) {
	cs := syntheticRubric(20, 1, byFinalGrade)
	for _, rt := range rolledTargets {
		r := Evaluate(cs, rt.target, &rolled{formula: storedFinal, parts: rt.parts})
		if r.N != len(cs) || r.Miss > 1.05 {
			t.Errorf("%s: n %d, miss %v; want every commission and a miss under 1.05", rt.target.Name, r.N, r.Miss)
		}
	}
}

func TestPieceResultRecoversAKnownModelAndSkipsAPieceWithoutARatio(t *testing.T) {
	cs := syntheticRubric(15, 2, byFinalGrade)
	pieces := 0
	for _, c := range cs {
		pieces += len(c.Pieces)
	}
	cs[0].Pieces[0].BuilderRatio = 0
	r := pieceResult(cs, storedFinal, builderCost)
	if r.N != pieces-1 || r.Miss > 1.05 {
		t.Errorf("n %d, miss %v; want %d pieces and a miss under 1.05", r.N, r.Miss, pieces-1)
	}
	m := &rolled{formula: storedFinal, parts: []piecePart{builderCost}}
	m.Fit(cs[1:])
	if f := m.Predict(cs[0]); f.P50 != 0 {
		t.Errorf("a commission with an unreadable piece was predicted: %v", f)
	}
}

func TestRolledPredictsNothingWhenAPartCannotBeFitted(t *testing.T) {
	m := &rolled{formula: storedFinal, parts: []piecePart{builderCost}}
	m.Fit(nil)
	c := syntheticRubric(1, 3, byFinalGrade)[0]
	if f := m.Predict(c); f.P50 != 0 {
		t.Errorf("predicted %v with no model", f)
	}
}

// byNovelty makes cost and time depend on novelty alone, with a little noise.
func byNovelty(g factory.Grade, ratio float64, rng *rand.Rand) (float64, float64, float64) {
	nov := float64(g.Score("novelty"))
	noise := math.Exp(0.05 * rng.NormFloat64())
	return 1e6 * math.Exp(0.6*nov) * ratio * noise, 2e5 * math.Exp(0.6*nov) * ratio * noise, 600 * math.Exp(0.6*nov) * noise
}

func TestWeightSearchPutsTheTopWeightOnTheCategoryThatDrivesCost(t *testing.T) {
	cs := syntheticRubric(30, 4, byNovelty)
	cost := rolledTargets[0]
	unit, _ := unitWeights(shippedIDs)
	w := scaled(unit, searchWeights(cs, cost.target, cost.parts, shippedIDs))
	for _, id := range shippedIDs {
		if id != "novelty" && w[id] >= w["novelty"] {
			t.Errorf("weight of %s %v, novelty %v: novelty should weigh most (%v)", id, w[id], w["novelty"], w)
		}
	}
}

func TestSearchedIsNestedAndKeepsOnePickPerFold(t *testing.T) {
	cs := syntheticRubric(12, 5, byNovelty)
	cost := rolledTargets[0]
	s := &searched{target: cost.target, parts: cost.parts, cats: shippedIDs}
	r := Evaluate(cs, cost.target, s)
	if len(s.picks) != len(cs) || r.N != len(cs) {
		t.Fatalf("%d picks and %d scored, want %d of each", len(s.picks), r.N, len(cs))
	}
	base := Evaluate(cs, cost.target, &rolled{formula: weightedFormula("shipped", factory.DefaultWeights()), parts: cost.parts})
	if r.Miss >= base.Miss {
		t.Errorf("searched miss %v not below the shipped weights' %v on data driven by one category", r.Miss, base.Miss)
	}
}

// spyFold wraps a predictor and records every commission whose amounts are read while it is
// being fitted; predicting one of those fails the test.
type spyFold struct {
	t       *testing.T
	inner   Predictor
	reading bool
	read    map[string]bool
	folds   int
}

func (s *spyFold) Name() string { return s.inner.Name() }

func (s *spyFold) Fit(train []Commission) {
	s.read, s.reading = map[string]bool{}, true
	s.inner.Fit(train)
	s.reading = false
	s.folds++
	if len(s.read) != len(train) {
		s.t.Errorf("fold %d: the fit read %d commissions, want its %d training ones", s.folds, len(s.read), len(train))
	}
}

func (s *spyFold) Predict(c Commission) Forecast {
	if s.read[c.WorkID] {
		s.t.Errorf("fold %d: the search read the held-out commission %s", s.folds, c.WorkID)
	}
	return s.inner.Predict(c)
}

func (s *spyFold) note(workID string) {
	if s.reading {
		s.read[workID] = true
	}
}

func (s *spyFold) part(pp piecePart) piecePart {
	amount := pp.amount
	pp.amount = func(r wire.PieceRecord) float64 { s.note(r.WorkID); return amount(r) }
	return pp
}

func (s *spyFold) target(t Target) Target {
	of := t.Of
	t.Of = func(c Commission) (float64, bool) { s.note(c.WorkID); return of(c) }
	return t
}

func TestTheSearchNeverReadsTheHeldOutCommission(t *testing.T) {
	cs := syntheticRubric(8, 7, byNovelty)
	cost := rolledTargets[0]
	spy := &spyFold{t: t}
	parts := []piecePart{spy.part(builderCost), spy.part(reviewerCost)}
	spy.inner = &searched{target: spy.target(cost.target), parts: parts, cats: shippedIDs}
	if r := Evaluate(cs, cost.target, spy); r.N != len(cs) || spy.folds != len(cs) {
		t.Errorf("%d scored over %d folds, want %d of each", r.N, spy.folds, len(cs))
	}
}

func TestUnitWeightsStartFromTheShippedWeights(t *testing.T) {
	unit, start := unitWeights([]string{"novelty", "history"})
	if unit["novelty"] != 0.15 || start["novelty"] != 1 {
		t.Errorf("novelty unit %v start %v, want 0.15 and 1", unit["novelty"], start["novelty"])
	}
	if math.Abs(unit["history"]-0.125) > 1e-12 || start["history"] != 0 {
		t.Errorf("history unit %v start %v, want the mean shipped weight 0.125 and 0", unit["history"], start["history"])
	}
}

func TestStabilityTakesTheMostPickedMultipleAndTheSmallerOnATie(t *testing.T) {
	picks := []factory.Weights{{"a": 2, "b": 1}, {"a": 2, "b": 3}, {"a": 0, "b": 1}, {"a": 2, "b": 3}}
	if m, s := stability(picks, "a"); m != 2 || s != 0.75 {
		t.Errorf("a: %v picked by %v, want 2 by 0.75", m, s)
	}
	if m, s := stability(picks, "b"); m != 1 || s != 0.5 {
		t.Errorf("b: %v picked by %v, want 1 by 0.5", m, s)
	}
	if m, _ := stability(nil, "a"); !math.IsNaN(m) {
		t.Errorf("no picks gave %v", m)
	}
}

func TestCategoriesOfPutsTheShippedOnesFirst(t *testing.T) {
	c := Commission{Grades: map[string]factory.Grade{"p": gradeWith(append(shippedIDs, "zeta", "alpha"), nil)}}
	got := strings.Join(categoriesOf([]Commission{c}), ",")
	if want := strings.Join(append(shippedIDs, "alpha", "zeta"), ","); got != want {
		t.Errorf("categories %s, want %s", got, want)
	}
}

func TestRunRubricWritesBothSectionsDeterministically(t *testing.T) {
	cs := syntheticRubric(10, 6, byNovelty)
	for i := range cs {
		cs[i].TotalMicros, cs[i].WallSec = int64(1e6*(i+1)), int64(600*(i+1))
	}
	ds := Dataset{Commissions: cs}
	first, err := runRubric(ds, Options{Seed: 1})
	if err != nil {
		t.Fatal(err)
	}
	again, _ := runRubric(ds, Options{Seed: 1})
	if len(first) != 2 || first[0].Topic != "rubric" || first[1].Topic != "dials" {
		t.Fatalf("sections %+v, want rubric and dials", first)
	}
	for i := range first {
		if first[i].Markdown() != again[i].Markdown() {
			t.Errorf("section %s differs between runs", first[i].Topic)
		}
	}
	rubric := first[0].Markdown()
	for _, want := range []string{"on 0 of", "## Piece misses per grade formula", "| shipped weights, rounded |",
		"### Searched weights for builders+reviewers cost", "### Searched weights for sum of piece durations",
		"searched weights (nested) ÷ stored final grade", "all-data searched weight", "folds picking it",
		"## Caveat: grades also route", "| stored final grade | 10 |", "| stored computed grade (no floors) |",
		"Floors lifted the grade of", "## How many comparisons", fmt.Sprintf("This page makes %d comparisons", 2*(11+len(shippedIDs))),
		"one finding, not four", fmt.Sprintf("The true-facts formula skips %[1]d of %[1]d pieces", piecesWithout(cs, trueFacts))} {
		if !strings.Contains(rubric, want) {
			t.Errorf("rubric section lacks %q", want)
		}
	}
}
