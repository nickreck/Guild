//go:build integration

package main

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/nickreck/guild/internal/factory"
	"github.com/nickreck/guild/internal/store"
	"github.com/nickreck/guild/internal/work"
)

// seedCommission writes one merged commission through the store's own methods: planned, asked
// for approval at 10 minutes, approved at 12, its one piece built from 15 and merged at 30.
func seedCommission(t *testing.T, st *store.Store) {
	t.Helper()
	const id = "w-seeded"
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(st.SaveWork(store.Work{ID: id, Title: "seeded", Objective: "seeded objective", Phase: work.PhaseMerged, Autonomy: 2, CreatedAt: base}))
	must(st.SaveSession(store.Session{ID: "m1", Name: "master", Model: "opus", Status: "exited", Role: "manager", WorkID: id, StartedAt: at(0)}))
	must(st.SaveSession(store.Session{ID: "b1", Name: "builder", Model: "sonnet", Status: "exited", Role: "worker", WorkID: id, StartedAt: at(15)}))
	for _, u := range []struct {
		session string
		micros  int64
		when    float64
	}{{"m1", 400_000, 5}, {"m1", 100_000, 20}, {"b1", 900_000, 25}} {
		micros := u.micros
		must(st.AddUsage(store.Usage{SessionID: u.session, Model: "sonnet", CostMicros: &micros, DedupeKey: u.session + at(u.when).String(), At: at(u.when)}))
	}
	graph, err := json.Marshal(factory.Graph{Pieces: []factory.Piece{{ID: "p1", Kind: factory.KindBackend}}})
	must(err)
	grade, err := json.Marshal(factory.Grade{Mean: 2, Computed: 2, Final: 2, Categories: []factory.CategoryScore{{ID: "ambiguity", Score: 2}}})
	must(err)
	must(st.SaveGraph(store.WorkGraph{WorkID: id, Version: 1, GraphJSON: string(graph), CreatedAt: at(9)},
		[]store.WorkPiece{{ID: "p1", Kind: "backend", Grade: 2, Model: "sonnet", Status: store.PieceStatusMerged, GradeJSON: string(grade)}}))
	add := func(e store.WorkEntry) store.WorkEntry {
		t.Helper()
		e.WorkID = id
		got, _, err := st.AppendEntry(e)
		must(err)
		return got
	}
	req := add(store.WorkEntry{Kind: work.KindApprovalRequest, At: at(10), Data: map[string]any{"kind": "handoff"}})
	add(store.WorkEntry{Kind: work.KindApproval, At: at(12), ReplyTo: req.ID, Data: map[string]any{"kind": "handoff", "approved": true}})
	add(store.WorkEntry{Kind: work.KindPieceStarted, At: at(15), Data: map[string]any{"piece": "p1", "session": "b1"}})
	add(store.WorkEntry{Kind: work.KindPieceMerged, At: at(30), Data: map[string]any{"piece": "p1"}})
	add(store.WorkEntry{Kind: work.KindPhase, At: at(31), Data: map[string]any{"from": work.PhaseInReview, "to": work.PhaseMerged}})
}

func TestLoadReadsACommissionFromARealDatabase(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "guild.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := st.Close(); err != nil {
			t.Error(err)
		}
	})
	seedCommission(t, st)
	ds, err := load(st)
	if err != nil {
		t.Fatal(err)
	}
	if len(ds.Commissions) != 1 || len(ds.Left) != 0 {
		t.Fatalf("kept %d, left out %+v", len(ds.Commissions), ds.Left)
	}
	c := ds.Commissions[0]
	if c.TotalMicros != 1_400_000 || c.PlanMicros != 400_000 || len(c.Pieces) != 1 || c.Grades["p1"].Mean != 2 {
		t.Errorf("record total %d plan %d pieces %d grades %+v", c.TotalMicros, c.PlanMicros, len(c.Pieces), c.Grades)
	}
	want := Timeline{ApprovedAt: at(12), LastMergeAt: at(30), WallSec: 30 * 60, PlanAgentSec: 10 * 60, ApprovalWaitSec: 2 * 60, BuildAgentSec: 18 * 60}
	if c.Timeline.WallSec != want.WallSec || c.PlanAgentSec != want.PlanAgentSec || c.ApprovalWaitSec != want.ApprovalWaitSec ||
		c.BuildAgentSec != want.BuildAgentSec || !c.ApprovedAt.Equal(want.ApprovedAt) || !c.LastMergeAt.Equal(want.LastMergeAt) {
		t.Errorf("timeline\n got %+v\nwant %+v", c.Timeline, want)
	}
}
