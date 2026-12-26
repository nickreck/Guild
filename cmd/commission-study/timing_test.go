package main

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/nickreck/guild/cloudapi/wire"
	"github.com/nickreck/guild/internal/factory"
	"github.com/nickreck/guild/internal/store"
	"github.com/nickreck/guild/internal/work"
)

// diamond is a 3-piece fork: a (10 minutes) then b (20) and c (30), both after a.
func diamond() Commission {
	g := factory.Graph{Pieces: []factory.Piece{{ID: "a"}, {ID: "b", DependsOn: []string{"a"}}, {ID: "c", DependsOn: []string{"a"}}}}
	return Commission{Graph: g, Pieces: []wire.PieceRecord{
		{PieceID: "a", Grade: 3, DurationSec: 600}, {PieceID: "b", Grade: 2, DurationSec: 1200}, {PieceID: "c", Grade: 1, DurationSec: 1800}}}
}

func TestCriticalPathOfADiamondFollowsTheBuilderLimit(t *testing.T) {
	c := diamond()
	d := actualDurations(c)
	if got := criticalPath(c, d); got != 40*time.Minute {
		t.Errorf("critical path at %d builders = %v, want 40m (a, then b and c side by side)", 3, got)
	}
	one := factory.EstimateDuration(c.Graph, []int{3, 2, 1}, nil, []time.Duration{10 * time.Minute, 20 * time.Minute, 30 * time.Minute},
		nil, "", 1).P50
	if one != 60*time.Minute {
		t.Errorf("one builder = %v, want 60m (one after another)", one)
	}
	if got := summed(c, d); got != 60*time.Minute {
		t.Errorf("sum = %v, want 60m", got)
	}
}

func TestCriticalPathCountsAnUnmergedPieceAsDone(t *testing.T) {
	c := diamond()
	c.Pieces = c.Pieces[1:]
	if got := criticalPath(c, actualDurations(c)); got != 30*time.Minute {
		t.Errorf("critical path without a = %v, want 30m", got)
	}
}

func TestChainLengthCountsTheLongestDependencyChain(t *testing.T) {
	g := diamond().Graph
	g.Pieces = append(g.Pieces, factory.Piece{ID: "d", DependsOn: []string{"b", "c"}}, factory.Piece{ID: "e"})
	if got := chainLength(g); got != 3 {
		t.Errorf("chain length = %d, want 3 (a, b or c, d)", got)
	}
	if got := chainLength(factory.Graph{}); got != 0 {
		t.Errorf("empty graph chain length = %d, want 0", got)
	}
}

func TestSharesOfTheWallTimeSumToOne(t *testing.T) {
	c := Commission{Timeline: Timeline{WallSec: 1000, PlanAgentSec: 137, OwnerWaitPlanSec: 51, ApprovalWaitSec: 3, BuildAgentSec: 777, OwnerWaitBuildSec: 32}}
	s, ok := shares(c)
	if !ok {
		t.Fatal("no shares")
	}
	var total float64
	for _, x := range s {
		total += x
	}
	if math.Abs(total-1) > 1e-9 || s[3] != 0.777 {
		t.Errorf("shares %v sum to %v, want 1", s, total)
	}
	if _, ok := shares(Commission{}); ok {
		t.Error("a commission with no wall time has shares")
	}
}

// TestOverlappingOwnerWaitsCountOnce reads the owner wait of a timeline whose question (2–8)
// overlaps another (4–6) while planning and whose question (20–25) overlaps a budget request
// (22–30) while building: 6 + 3 + 10 minutes, and agent time plus owner wait is the wall time.
func TestOverlappingOwnerWaitsCountOnce(t *testing.T) {
	resolved := at(25)
	entries := map[string][]store.WorkEntry{
		work.KindOwnerQuestion: {ask(1, work.KindOwnerQuestion, 2, nil), ask(2, work.KindOwnerQuestion, 4, nil),
			{ID: 4, Kind: work.KindOwnerQuestion, At: at(20), ResolvedAt: &resolved}},
		work.KindOwnerAnswer:     {reply(work.KindOwnerAnswer, 8, 1, nil), reply(work.KindOwnerAnswer, 6, 2, nil)},
		work.KindApprovalRequest: {ask(3, work.KindApprovalRequest, 10, handoff), ask(5, work.KindApprovalRequest, 22, map[string]any{"kind": "budget"})},
		work.KindApproval:        {reply(work.KindApproval, 13, 3, approved), reply(work.KindApproval, 30, 5, map[string]any{"kind": "budget", "approved": true})},
		work.KindPieceMerged:     {pieceEntry(work.KindPieceMerged, "p1", 40)},
	}
	tl, note := timelineOf(base, 0, entries)
	c := Commission{Timeline: tl}
	if got := ownerWaitSec(c); got != 19*60 || note != "" {
		t.Errorf("owner wait = %ds (note %q), want %d", got, note, 19*60)
	}
	if agentSec(c)+ownerWaitSec(c) != c.WallSec {
		t.Errorf("agent %d + owner %d != wall %d", agentSec(c), ownerWaitSec(c), c.WallSec)
	}
	if got := buildSec(c); got != 27*60 {
		t.Errorf("build time = %ds, want %d (approval at 13 to merge at 40)", got, 27*60)
	}
}

// linearCommission is a commission whose build time is exactly 300 s × pieces^0.8 × planSec^0.5.
func linearCommission(i int) Commission {
	pieces := 1 + i%6
	plan := int64(300 + 97*(i%5))
	g := factory.Graph{}
	for k := range pieces {
		g.Pieces = append(g.Pieces, factory.Piece{ID: fmt.Sprint(k)})
	}
	recs := []wire.PieceRecord{{PieceID: "0", Grade: 1 + i%3}}
	build := 300 * math.Pow(float64(pieces), 0.8) * math.Sqrt(float64(plan))
	return Commission{CommissionRecord: wire.CommissionRecord{WorkID: fmt.Sprintf("w%02d", i), Pieces: pieces, PlanSec: plan},
		Graph: g, Pieces: recs, Timeline: Timeline{BuildAgentSec: int64(math.Round(build))}}
}

func TestTheBuildModelRecoversAKnownModel(t *testing.T) {
	var cs []Commission
	for i := range 30 {
		cs = append(cs, linearCommission(i))
	}
	r := Evaluate(cs, buildTime, ridged("nested", buildTime, buildFeatures))
	if r.N != 30 || r.Miss > 1.05 {
		t.Errorf("n %d miss %v, want 30 scored within ×1.05", r.N, r.Miss)
	}
}

func TestFeaturesRefuseWhatHasNoLog(t *testing.T) {
	good := linearCommission(1)
	noPieces := good
	noPieces.CommissionRecord.Pieces = 0
	noPlan := good
	noPlan.PlanSec = 0
	noGraph := good
	noGraph.Graph = factory.Graph{}
	noMerged := good
	noMerged.Pieces = nil
	for name, c := range map[string]Commission{"no pieces": noPieces, "no planning time": noPlan, "no graph": noGraph, "no merged piece": noMerged} {
		if _, ok := buildFeatures(c); ok {
			t.Errorf("%s: build features ok", name)
		}
	}
	if got := skippedBy([]Commission{good, noPlan, noGraph}, buildFeatures); got != 2 {
		t.Errorf("skipped %d, want 2", got)
	}
	if _, ok := planFeatures(Commission{}); ok {
		t.Error("no guess: planning features ok")
	}
	m := &logLinear{target: buildTime, features: buildFeatures, lambda: 1}
	var train []Commission
	for i := range 10 {
		train = append(train, linearCommission(i))
	}
	m.Fit(append(train, noPlan))
	if got := m.Predict(noPlan); got.P50 != 0 {
		t.Errorf("predicted %v for a commission with no planning time, want none", got)
	}
	if got := m.Predict(good); !(got.P50 > 0) || got.Low >= got.P50 || got.High <= got.P50 {
		t.Errorf("predicted %+v, want a P50 inside its range", got)
	}
}

func TestForecastPiecesScheduleTheRefittedDurations(t *testing.T) {
	var train []Commission
	for i := range 12 {
		c := diamond()
		c.WorkID = fmt.Sprint("w", i)
		for k := range c.Pieces {
			c.Pieces[k].DurationSec = 600
		}
		train = append(train, c)
	}
	sum := &forecastPieces{combine: summed}
	cp := &forecastPieces{combine: criticalPath}
	sum.Fit(train)
	cp.Fit(train)
	if got := sum.Predict(diamond()).P50; math.Abs(got-1800) > 2 {
		t.Errorf("sum of forecasts = %v, want 1800", got)
	}
	if got := cp.Predict(diamond()).P50; math.Abs(got-1200) > 2 {
		t.Errorf("critical path of forecasts = %v, want 1200", got)
	}
}

func askingCommission(id string, requirements, questions int, wait int64) Commission {
	c := Commission{CommissionRecord: wire.CommissionRecord{WorkID: id, OwnerQuestions: questions}}
	c.Dials.Requirements = requirements
	c.OwnerWaitBuildSec = wait
	return c
}

func TestOwnerWaitIsWaitPerAskTimesAsksAtTheLevel(t *testing.T) {
	train := []Commission{
		askingCommission("a", 5, 2, 200), askingCommission("b", 5, 4, 400), askingCommission("c", 5, 3, 300),
		askingCommission("d", 1, 0, 0), askingCommission("e", 1, 0, 0), askingCommission("f", 1, 0, 0),
		askingCommission("g", 3, 6, 600),
	}
	approvedByOwner := askingCommission("h", 0, 0, 0)
	approvedByOwner.ApprovalWaitSec = 100
	train = append(train, approvedByOwner)
	m := &ownerWaitModel{}
	m.Fit(train)
	if got := m.Predict(askingCommission("x", 5, 0, 0)).P50; got != 300 {
		t.Errorf("Requirements 5 = %v, want 100 s per ask × 3 asks", got)
	}
	if got := m.Predict(askingCommission("x", 1, 0, 0)).P50; got != 0 {
		t.Errorf("Requirements 1 = %v, want 0 (no asks there)", got)
	}
	if got := m.Predict(askingCommission("x", 3, 0, 0)).P50; got != 100*16.0/8 {
		t.Errorf("Requirements 3 (one commission) = %v, want 100 × the mean asks of all", got)
	}
}

// fixed predicts the same amount for every commission.
type fixed float64

func (f fixed) Name() string                { return "fixed" }
func (f fixed) Fit([]Commission)            {}
func (f fixed) Predict(Commission) Forecast { return Forecast{P50: float64(f)} }

func TestFirstOfFallsBackToTheNextPredictor(t *testing.T) {
	if got := (firstOf{"f", []Predictor{fixed(0), fixed(7), fixed(9)}}).Predict(Commission{}).P50; got != 7 {
		t.Errorf("first of = %v, want 7", got)
	}
	if got := (firstOf{"f", []Predictor{fixed(0)}}).Predict(Commission{}).P50; got != 0 {
		t.Errorf("first of nothing = %v, want 0", got)
	}
}

func TestComposedNeedsEveryAgentPartButAllowsNoOwnerWait(t *testing.T) {
	if got := (composed{"c", []Predictor{fixed(3), fixed(4)}, fixed(0)}).Predict(Commission{}).P50; got != 7 {
		t.Errorf("composed = %v, want 7", got)
	}
	if got := (composed{"c", []Predictor{fixed(3), fixed(0)}, fixed(5)}).Predict(Commission{}).P50; got != 0 {
		t.Errorf("composed with a failed agent part = %v, want none", got)
	}
}

func TestMissSplitAndOwnerShare(t *testing.T) {
	cs := []Commission{
		{Timeline: Timeline{PlanAgentSec: 10, BuildAgentSec: 90, OwnerWaitBuildSec: 50}},
		{Timeline: Timeline{PlanAgentSec: 100, BuildAgentSec: 100}},
	}
	agentErr, ownerErr := missSplit(cs, composed{"c", []Predictor{fixed(100)}, fixed(20)})
	if fmt.Sprint(agentErr, ownerErr) != "[0 100] [30 20]" {
		t.Fatalf("errors %v %v", agentErr, ownerErr)
	}
	summed, typical := ownerShare(agentErr, ownerErr)
	if math.Abs(summed-50.0/150) > 1e-12 || math.Abs(typical-(1+20.0/120)/2) > 1e-12 {
		t.Errorf("shares %v %v", summed, typical)
	}
}

func TestComparerCountsAndShowsTheSharedCommissions(t *testing.T) {
	a := Result{Predictor: "a", Points: []Point{{WorkID: "x", Actual: 2, Pred: Forecast{P50: 1}}, {WorkID: "y", Actual: 2, Pred: Forecast{P50: 1}}}}
	b := Result{Predictor: "b", Points: []Point{{WorkID: "y", Actual: 3, Pred: Forecast{P50: 1}}, {WorkID: "z", Actual: 3, Pred: Forecast{P50: 1}}}}
	k := &comparer{seed: 1}
	line := k.line(a, b)
	if !strings.Contains(line, "(on 1 shared commissions)") || k.count != 1 {
		t.Errorf("line %q, count %d", line, k.count)
	}
}

func TestTimeSectionIsDeterministicAndHasEveryTable(t *testing.T) {
	var cs []Commission
	for i := range 20 {
		c := linearCommission(i)
		c.WallSec = c.BuildAgentSec + 600
		c.PlanAgentSec = 600
		c.GuessPieces = 1 + i%4
		c.Pieces[0].DurationSec = c.BuildAgentSec
		c.Pieces[0].BuilderRatio = 1
		cs = append(cs, c)
	}
	s, err := runTime(Dataset{Commissions: cs}, Options{Seed: 1})
	if err != nil || len(s) != 1 {
		t.Fatalf("sections %v, error %v", s, err)
	}
	again, _ := runTime(Dataset{Commissions: cs}, Options{Seed: 1})
	if s[0].Body != again[0].Body {
		t.Error("two runs differ")
	}
	for _, want := range []string{"## Where the wall time goes", "oracle: critical path of actual piece durations", "## Owner wait",
		"## Total wall time", "of the summed absolute error", "comparisons at 95%"} {
		if !strings.Contains(s[0].Body, want) {
			t.Errorf("section lacks %q", want)
		}
	}
}
