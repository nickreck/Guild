package main

import (
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/nickreck/guild/internal/factory"
	"github.com/nickreck/guild/internal/store"
	"github.com/nickreck/guild/internal/store/storetest"
	"github.com/nickreck/guild/internal/work"
)

var base = time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)

// at is base plus some minutes.
func at(minutes float64) time.Time { return base.Add(time.Duration(minutes * float64(time.Minute))) }

// fixtureWork is one work item as the store mock holds it.
type fixtureWork struct {
	w        store.Work
	graph    factory.Graph
	rows     []store.WorkPiece
	entries  []store.WorkEntry
	managers []store.RoleSession
}

// fixtureMock is a store mock holding the work items, with what each session cost.
func fixtureMock(t *testing.T, costs map[string]int64, works ...fixtureWork) *storetest.Mock {
	t.Helper()
	byID := map[string]fixtureWork{}
	var list []store.Work
	for _, fw := range works {
		byID[fw.w.ID] = fw
		list = append(list, fw.w)
	}
	m := storetest.New()
	m.ListWorkFunc = func(bool) ([]store.Work, error) { return list, nil }
	m.EntriesOfKindFunc = func(id, kind string) ([]store.WorkEntry, error) {
		var out []store.WorkEntry
		for _, e := range byID[id].entries {
			if e.Kind == kind {
				out = append(out, e)
			}
		}
		return out, nil
	}
	m.LatestGraphFunc = func(id string, _ int) (store.WorkGraph, bool, error) {
		fw := byID[id]
		if len(fw.graph.Pieces) == 0 {
			return store.WorkGraph{}, false, nil
		}
		raw, err := json.Marshal(fw.graph)
		if err != nil {
			t.Fatal(err)
		}
		return store.WorkGraph{WorkID: id, Version: 1, GraphJSON: string(raw)}, true, nil
	}
	m.PiecesFunc = func(id string, _ int) ([]store.WorkPiece, error) { return byID[id].rows, nil }
	m.PieceSessionMapFunc = func(id string) (map[string][]string, error) {
		out := map[string][]string{}
		for _, e := range byID[id].entries {
			if e.Kind == work.KindPieceStarted {
				p, s := e.Data["piece"].(string), e.Data["session"].(string)
				out[p] = append(out[p], s)
			}
		}
		return out, nil
	}
	m.ReviewSessionMapFunc = func(string) (map[string][]string, error) { return map[string][]string{}, nil }
	m.WorkSessionsOfRoleFunc = func(id, _ string) ([]store.RoleSession, error) { return byID[id].managers, nil }
	m.CostBySessionFunc = func([]string) (map[string]int64, error) { return costs, nil }
	m.SessionsCostMicrosFunc = func(ids []string, _ time.Time) (int64, error) {
		var total int64
		for _, id := range ids {
			total += costs[id] / 2
		}
		return total, nil
	}
	return m
}

func ask(id int64, kind string, when float64, data map[string]any) store.WorkEntry {
	return store.WorkEntry{ID: id, Kind: kind, At: at(when), Data: data}
}

func reply(kind string, when float64, to int64, data map[string]any) store.WorkEntry {
	return store.WorkEntry{Kind: kind, At: at(when), ReplyTo: to, Data: data}
}

func started(piece, session string, when float64) store.WorkEntry {
	return store.WorkEntry{Kind: work.KindPieceStarted, At: at(when), Data: map[string]any{"piece": piece, "session": session}}
}

func pieceEntry(kind, piece string, when float64) store.WorkEntry {
	return store.WorkEntry{Kind: kind, At: at(when), Data: map[string]any{"piece": piece}}
}

var handoff = map[string]any{"kind": "handoff"}

var approved = map[string]any{"kind": "handoff", "approved": true}

// studied is a merged commission (minutes from its creation): two owner questions overlap during
// planning (2–6 and 4–8), the plan is asked for at 10 and approved at 13; while building, a
// question resolved without an answer (20–25) overlaps a budget request (22–30); p2 fails, p1
// merges at 40 and the pull request at 45.
func studied() fixtureWork {
	resolved := at(25)
	grade := factory.Grade{Mean: 2.6, Computed: 3, Final: 3, Categories: []factory.CategoryScore{{ID: "ambiguity", Score: 2}}}
	gradeJSON, _ := json.Marshal(grade)
	return fixtureWork{
		w: store.Work{ID: "w-studied", Title: "a title the owner wrote", Objective: "an objective the owner wrote at length",
			Phase: work.PhaseMerged, Autonomy: 3, CreatedAt: base, RubricsHash: "r1", ReviewRounds: 2, ConsultLimit: 4},
		graph: factory.Graph{Pieces: []factory.Piece{{ID: "p1", Kind: factory.KindBackend}, {ID: "p2", Kind: factory.KindUI, DependsOn: []string{"p1"}}}},
		rows: []store.WorkPiece{
			{WorkID: "w-studied", ID: "p1", Grade: 3, Model: "sonnet", Status: store.PieceStatusMerged, GradeJSON: string(gradeJSON), FinishedAt: new(at(40))},
			{WorkID: "w-studied", ID: "p2", Grade: 2, Model: "sonnet", Status: store.PieceStatusFailed, FinishedAt: new(at(18))},
		},
		entries: []store.WorkEntry{
			ask(1, work.KindOwnerQuestion, 2, nil), reply(work.KindOwnerAnswer, 6, 1, nil),
			ask(2, work.KindOwnerQuestion, 4, nil), reply(work.KindOwnerAnswer, 8, 2, nil),
			ask(3, work.KindApprovalRequest, 10, handoff), reply(work.KindApproval, 13, 3, approved),
			started("p1", "b1", 15), started("p2", "b2", 16), pieceEntry(work.KindPieceFailed, "p2", 18),
			{ID: 4, Kind: work.KindOwnerQuestion, At: at(20), ResolvedAt: &resolved},
			ask(5, work.KindApprovalRequest, 22, map[string]any{"kind": "budget"}), reply(work.KindApproval, 30, 5, map[string]any{"kind": "budget", "approved": true}),
			pieceEntry(work.KindPieceMerged, "p1", 40),
			{Kind: work.KindPRMerged, At: at(45)},
		},
		managers: []store.RoleSession{{ID: "m1", Model: "opus"}},
	}
}

// failedOnly is a done commission whose only piece failed.
func failedOnly() fixtureWork {
	return fixtureWork{
		w:     store.Work{ID: "w-failed", Phase: work.PhaseDone, Autonomy: 1, CreatedAt: at(100)},
		graph: factory.Graph{Pieces: []factory.Piece{{ID: "q1", Kind: factory.KindBackend}}},
		rows:  []store.WorkPiece{{WorkID: "w-failed", ID: "q1", Model: "sonnet", Status: store.PieceStatusFailed}},
		entries: []store.WorkEntry{ask(1, work.KindApprovalRequest, 101, handoff), reply(work.KindApproval, 102, 1, approved),
			started("q1", "c1", 103), pieceEntry(work.KindPieceFailed, "q1", 110)},
		managers: []store.RoleSession{{ID: "m2", Model: "opus"}},
	}
}

// building is a commission still building, with one piece merged.
func building() fixtureWork {
	fw := failedOnly()
	fw.w.ID, fw.w.Phase = "w-building", work.PhaseImplementing
	fw.rows = []store.WorkPiece{{WorkID: "w-building", ID: "q1", Model: "sonnet", Status: store.PieceStatusMerged}}
	fw.entries = append(fw.entries[:3], pieceEntry(work.KindPieceMerged, "q1", 110))
	return fw
}

// planning is a commission still planning: it has no record.
func planning() fixtureWork {
	return fixtureWork{w: store.Work{ID: "w-planning", Phase: work.PhasePlanning, CreatedAt: at(200)}}
}

var fixtureCosts = map[string]int64{"m1": 2_000_000, "b1": 3_000_000, "b2": 500_000, "m2": 1_000_000, "c1": 400_000}

func TestLoadJoinsAFinishedCommissionAndSaysWhyOthersAreLeftOut(t *testing.T) {
	ds, err := load(fixtureMock(t, fixtureCosts, studied(), failedOnly(), building(), planning()))
	if err != nil {
		t.Fatal(err)
	}
	if len(ds.Commissions) != 1 {
		t.Fatalf("kept %d commissions, want 1: %+v", len(ds.Commissions), ds.Left)
	}
	wantLeft := []Exclusion{{"w-failed", reasonNoMerged}, {"w-building", reasonNotFinished}, {"w-planning", reasonNoRecord}}
	if !slices.Equal(ds.Left, wantLeft) {
		t.Errorf("left out %+v, want %+v", ds.Left, wantLeft)
	}
	c := ds.Commissions[0]
	if c.WorkID != "w-studied" || len(c.Pieces) != 1 || c.Pieces[0].PieceID != "p1" || c.Failed != 1 || c.Skipped != 0 {
		t.Errorf("pieces: %+v failed %d skipped %d", c.Pieces, c.Failed, c.Skipped)
	}
	if c.TotalMicros != 5_500_000 || c.PlanSec != 600 {
		t.Errorf("record total %d plan sec %d, want 5500000 and 600", c.TotalMicros, c.PlanSec)
	}
	if c.Grades["p1"].Mean != 2.6 || len(c.Graph.Pieces) != 2 || c.Graph.Pieces[1].DependsOn[0] != "p1" {
		t.Errorf("graph %+v grades %+v", c.Graph, c.Grades)
	}
	if c.RubricsHash != "r1" || c.ReviewRoundsSetting != 2 || c.ConsultLimit != 4 || c.Dials != work.PresetDials(3) {
		t.Errorf("settings: hash %q rounds %d consults %d dials %+v", c.RubricsHash, c.ReviewRoundsSetting, c.ConsultLimit, c.Dials)
	}
	if c.Title == "" || c.Objective == "" {
		t.Error("the owner's words must stay in memory for the leak check")
	}
}

func TestTimelineCountsOverlappingOwnerWaitsOnce(t *testing.T) {
	ds, err := load(fixtureMock(t, fixtureCosts, studied()))
	if err != nil {
		t.Fatal(err)
	}
	got := ds.Commissions[0].Timeline
	want := Timeline{ApprovedAt: at(13), LastMergeAt: at(40), WallSec: 40 * 60,
		OwnerWaitPlanSec: 6 * 60, ApprovalWaitSec: 3 * 60, PlanAgentSec: 4 * 60,
		OwnerWaitBuildSec: 10 * 60, BuildAgentSec: 17 * 60, MergeWaitSec: 5 * 60}
	if got != want {
		t.Errorf("timeline\n got %+v\nwant %+v", got, want)
	}
	if len(ds.Notes) != 0 {
		t.Errorf("notes %v, want none", ds.Notes)
	}
}

func TestTimelinePartsAddUpWithMillisecondTimes(t *testing.T) {
	entries := map[string][]store.WorkEntry{
		work.KindApprovalRequest: {ask(1, work.KindApprovalRequest, 10.0151, handoff)},
		work.KindApproval:        {reply(work.KindApproval, 13.0087, 1, approved)},
		work.KindOwnerQuestion:   {ask(2, work.KindOwnerQuestion, 2.0123, nil)},
		work.KindOwnerAnswer:     {reply(work.KindOwnerAnswer, 6.9991, 2, nil)},
		work.KindPieceMerged:     {pieceEntry(work.KindPieceMerged, "p1", 40.0119)},
	}
	tl, note := timelineOf(base.Add(700*time.Millisecond), 600, entries)
	sum := tl.PlanAgentSec + tl.OwnerWaitPlanSec + tl.ApprovalWaitSec + tl.BuildAgentSec + tl.OwnerWaitBuildSec
	if sum != tl.WallSec || note != "" {
		t.Errorf("parts add to %d, wall %d (note %q): %+v", sum, tl.WallSec, note, tl)
	}
}

func TestASystemApprovalWithoutARequestEndsPlanningWithNoApprovalWait(t *testing.T) {
	entries := map[string][]store.WorkEntry{
		work.KindApproval:    {{Kind: work.KindApproval, At: at(7), Data: approved}},
		work.KindPieceMerged: {pieceEntry(work.KindPieceMerged, "p1", 20)},
	}
	tl, _ := timelineOf(base, 400, entries)
	if !tl.ApprovedAt.Equal(at(7)) || tl.ApprovalWaitSec != 0 || tl.PlanAgentSec != 7*60 || tl.BuildAgentSec != 13*60 {
		t.Errorf("timeline %+v", tl)
	}
}

func TestWithoutAnApprovalPlanningEndsAfterPlanSec(t *testing.T) {
	entries := map[string][]store.WorkEntry{work.KindPieceMerged: {pieceEntry(work.KindPieceMerged, "p1", 20)}}
	tl, _ := timelineOf(base, 300, entries)
	if !tl.ApprovedAt.IsZero() || tl.PlanAgentSec != 300 || tl.BuildAgentSec != 15*60 || tl.MergeWaitSec != 0 {
		t.Errorf("timeline %+v", tl)
	}
}

func TestATimelineOutOfOrderIsClampedWithANote(t *testing.T) {
	entries := map[string][]store.WorkEntry{
		work.KindApproval:    {{Kind: work.KindApproval, At: at(30), Data: approved}},
		work.KindPieceMerged: {pieceEntry(work.KindPieceMerged, "p1", 20)},
	}
	tl, note := timelineOf(base, 300, entries)
	if tl.BuildAgentSec != 0 || note == "" {
		t.Errorf("timeline %+v note %q, want build clamped to 0 with a note", tl, note)
	}
	if _, note := timelineOf(base, 300, nil); note == "" {
		t.Error("a commission without a merge has no timeline and must say so")
	}
}

func TestLoadFailsWhenAnEntryCannotBeRead(t *testing.T) {
	m := fixtureMock(t, fixtureCosts, studied())
	read := m.EntriesOfKindFunc
	m.EntriesOfKindFunc = func(id, kind string) ([]store.WorkEntry, error) {
		if kind == work.KindOwnerAnswer {
			return nil, errBoom
		}
		return read(id, kind)
	}
	if _, err := load(m); err == nil {
		t.Fatal("an unreadable ledger must fail the load, not read as no waiting")
	}
}

func TestLoadFailsOnADamagedGrade(t *testing.T) {
	fw := studied()
	fw.rows[0].GradeJSON = "{"
	if _, err := load(fixtureMock(t, fixtureCosts, fw)); err == nil {
		t.Fatal("a damaged grade must fail the load")
	}
}

var errBoom = errors.New("boom")
