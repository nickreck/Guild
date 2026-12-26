package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/nickreck/guild/cloudapi/wire"
	"github.com/nickreck/guild/internal/factory"
	"github.com/nickreck/guild/internal/store"
	"github.com/nickreck/guild/internal/work"
)

// Dataset is every finished commission the study can learn from, with why the others were left
// out and anything the loader had to correct.
type Dataset struct {
	Commissions []Commission `json:"commissions"`
	Left        []Exclusion  `json:"left_out"`
	Notes       []string     `json:"notes"`
}

// Exclusion is a work item the study leaves out, and why (one of the reason constants).
type Exclusion struct {
	WorkID string `json:"work_id"`
	Reason string `json:"reason"`
}

// Why a work item is left out of the dataset.
const (
	reasonNoRecord    = "no commission record"
	reasonNotFinished = "not finished"
	reasonNoMerged    = "no merged piece"
	reasonNoCost      = "no recorded cost"
)

// Commission is one finished commission: its cost record, its merged pieces' records, its plan
// graph with each piece's grade, the settings it ran with, and where its wall time went. Title
// and Objective are the owner's words: they are never dumped or written to a section.
type Commission struct {
	wire.CommissionRecord
	Pieces      []wire.PieceRecord       `json:"merged_pieces"`
	Failed      int                      `json:"failed"`
	Skipped     int                      `json:"skipped"`
	Graph       factory.Graph            `json:"-"`
	Grades      map[string]factory.Grade `json:"grades"`
	RubricsHash string                   `json:"rubrics_hash"`
	Dials       work.Dials               `json:"dials"`
	// ReviewRoundsSetting and ConsultLimit are the item's own limits (0 means the default).
	ReviewRoundsSetting int    `json:"review_rounds_setting"`
	ConsultLimit        int    `json:"consult_limit"`
	Title               string `json:"-"`
	Objective           string `json:"-"`
	Timeline
}

// Timeline is where a commission's wall time went, in seconds. WallSec (creation to the last
// piece merged) is exactly PlanAgentSec + OwnerWaitPlanSec + ApprovalWaitSec + BuildAgentSec +
// OwnerWaitBuildSec. Owner waits are the union of every approval request and owner question
// until it was answered, so overlapping waits count once. Planning ends at the request the
// owner approved (revisions before it count as planning); MergeWaitSec, from the last piece
// merged to the pull request merged, comes after the wall time.
type Timeline struct {
	ApprovedAt        time.Time `json:"approved_at,omitzero"`
	LastMergeAt       time.Time `json:"last_merge_at"`
	WallSec           int64     `json:"wall_sec"`
	PlanAgentSec      int64     `json:"plan_agent_sec"`
	OwnerWaitPlanSec  int64     `json:"owner_wait_plan_sec"`
	ApprovalWaitSec   int64     `json:"approval_wait_sec"`
	BuildAgentSec     int64     `json:"build_agent_sec"`
	OwnerWaitBuildSec int64     `json:"owner_wait_build_sec"`
	MergeWaitSec      int64     `json:"merge_wait_sec"`
}

// timelineKinds are the ledger entries the timeline is read from.
var timelineKinds = []string{work.KindApprovalRequest, work.KindApproval, work.KindOwnerQuestion, work.KindOwnerAnswer,
	work.KindPieceMerged, work.KindPRMerged}

// load reads the dataset through the store: the cost records Guild already builds, joined with
// each commission's graph, grades, settings and ledger.
func load(api store.API) (Dataset, error) {
	svc := &work.Service{Store: api}
	pieces, records, err := svc.EstimateRecords()
	if err != nil {
		return Dataset{}, fmt.Errorf("building the cost records: %w", err)
	}
	works, err := api.ListWork(true)
	if err != nil {
		return Dataset{}, fmt.Errorf("listing the work items: %w", err)
	}
	byWork := map[string][]wire.PieceRecord{}
	for _, p := range pieces {
		byWork[p.WorkID] = append(byWork[p.WorkID], p)
	}
	recordOf := make(map[string]wire.CommissionRecord, len(records))
	for _, r := range records {
		recordOf[r.WorkID] = r
	}
	var ds Dataset
	for _, w := range works {
		r, ok := recordOf[w.ID]
		reason := exclusionReason(r, ok, byWork[w.ID])
		if reason != "" {
			ds.Left = append(ds.Left, Exclusion{WorkID: w.ID, Reason: reason})
			continue
		}
		c, err := join(api, w, r, byWork[w.ID], &ds)
		if err != nil {
			return Dataset{}, fmt.Errorf("reading work item %s: %w", w.ID, err)
		}
		ds.Commissions = append(ds.Commissions, c)
	}
	slices.SortFunc(ds.Commissions, func(a, b Commission) int { return a.CreatedAt.Compare(b.CreatedAt) })
	return ds, nil
}

// exclusionReason is why a work item cannot be studied, or "" when it can.
func exclusionReason(r wire.CommissionRecord, ok bool, pieces []wire.PieceRecord) string {
	switch {
	case !ok:
		return reasonNoRecord
	case !r.Finished:
		return reasonNotFinished
	case !slices.ContainsFunc(pieces, isMerged):
		return reasonNoMerged
	case r.TotalMicros <= 0:
		return reasonNoCost
	}
	return ""
}

func isMerged(p wire.PieceRecord) bool { return p.Status == wire.PieceMerged }

// join adds to a commission's record what the record does not carry.
func join(api store.API, w store.Work, r wire.CommissionRecord, pieces []wire.PieceRecord, ds *Dataset) (Commission, error) {
	c := Commission{CommissionRecord: r, RubricsHash: w.RubricsHash, Dials: work.ParsePolicy(w.PolicyJSON, w.Autonomy).Dials,
		ReviewRoundsSetting: w.ReviewRounds, ConsultLimit: w.ConsultLimit, Title: w.Title, Objective: w.Objective}
	for _, p := range pieces {
		switch p.Status {
		case wire.PieceMerged:
			c.Pieces = append(c.Pieces, p)
		case wire.PieceFailed:
			c.Failed++
		case wire.PieceSkipped:
			c.Skipped++
		}
	}
	var err error
	if c.Graph, c.Grades, err = graphOf(api, w.ID); err != nil {
		return c, err
	}
	entries := map[string][]store.WorkEntry{}
	for _, kind := range timelineKinds {
		if entries[kind], err = api.EntriesOfKind(w.ID, kind); err != nil {
			return c, fmt.Errorf("reading the %s entries: %w", kind, err)
		}
	}
	var note string
	c.Timeline, note = timelineOf(w.CreatedAt, r.PlanSec, entries)
	if note != "" {
		ds.Notes = append(ds.Notes, w.ID+": "+note)
	}
	return c, nil
}

// graphOf is the newest plan graph of a work item and the stored grade of each of its pieces.
// (work.Service reads the same in an unexported helper.)
func graphOf(api store.API, workID string) (factory.Graph, map[string]factory.Grade, error) {
	var g factory.Graph
	stored, ok, err := api.LatestGraph(workID, 0)
	if err != nil {
		return g, nil, fmt.Errorf("reading the plan graph: %w", err)
	}
	if !ok {
		return g, nil, nil
	}
	if err := json.Unmarshal([]byte(stored.GraphJSON), &g); err != nil {
		return g, nil, fmt.Errorf("decoding plan graph version %d: %w", stored.Version, err)
	}
	rows, err := api.Pieces(workID, stored.Version)
	if err != nil {
		return g, nil, fmt.Errorf("reading the pieces of plan version %d: %w", stored.Version, err)
	}
	grades := make(map[string]factory.Grade, len(rows))
	for _, row := range rows {
		if row.GradeJSON == "" {
			continue
		}
		var grade factory.Grade
		if err := json.Unmarshal([]byte(row.GradeJSON), &grade); err != nil {
			return g, nil, fmt.Errorf("decoding the grade of piece %s: %w", row.ID, err)
		}
		grades[row.ID] = grade
	}
	return g, grades, nil
}

// interval is a span of time, start before end.
type interval struct{ start, end time.Time }

func (iv interval) clip(lo, hi time.Time) time.Duration {
	s, e := maxTime(iv.start, lo), minTime(iv.end, hi)
	if !e.After(s) {
		return 0
	}
	return e.Sub(s)
}

// timelineOf splits a commission's wall time. Every time is cut to whole seconds first, so the
// parts add up exactly. The note says what had to be clamped, if anything.
func timelineOf(created time.Time, planSec int64, entries map[string][]store.WorkEntry) (Timeline, string) {
	var t Timeline
	lastEntry := newest(entries[work.KindPieceMerged])
	if lastEntry == nil {
		return t, "no piece_merged entry: no timeline"
	}
	created = wholeSecond(created)
	last := wholeSecond(lastEntry.At)
	t.LastMergeAt = last
	if pr := newest(entries[work.KindPRMerged]); pr != nil && pr.At.After(last) {
		t.MergeWaitSec = seconds(wholeSecond(pr.At).Sub(last))
	}
	planEnd := created.Add(time.Duration(planSec) * time.Second)
	split := planEnd
	if approvedAt, askedAt, ok := planApproval(entries); ok {
		split, planEnd = wholeSecond(approvedAt), wholeSecond(askedAt)
		t.ApprovedAt = split
		t.ApprovalWaitSec = seconds(split.Sub(planEnd))
	}
	var planWait, buildWait time.Duration
	for _, iv := range union(ownerWaits(entries)) {
		planWait += iv.clip(created, planEnd)
		buildWait += iv.clip(split, last)
	}
	t.OwnerWaitPlanSec, t.OwnerWaitBuildSec = seconds(planWait), seconds(buildWait)
	t.WallSec = seconds(last.Sub(created))
	t.PlanAgentSec = seconds(planEnd.Sub(created)) - t.OwnerWaitPlanSec
	t.BuildAgentSec = seconds(last.Sub(split)) - t.OwnerWaitBuildSec
	if t.PlanAgentSec < 0 || t.BuildAgentSec < 0 || t.WallSec < 0 {
		t.PlanAgentSec, t.BuildAgentSec, t.WallSec = max(t.PlanAgentSec, 0), max(t.BuildAgentSec, 0), max(t.WallSec, 0)
		return t, "entries out of order: negative agent time clamped to 0"
	}
	return t, ""
}

// planApproval is when the plan was first approved (as the record's BuildSec counts it) and when
// that approval was asked for: the handoff request it replies to, else the newest one before it,
// else the approval itself (the system approved it without asking the owner).
func planApproval(entries map[string][]store.WorkEntry) (approvedAt, askedAt time.Time, ok bool) {
	i := slices.IndexFunc(entries[work.KindApproval], func(e store.WorkEntry) bool {
		approved, _ := e.Data["approved"].(bool)
		return approved && e.Data["kind"] == "handoff"
	})
	if i < 0 {
		return approvedAt, askedAt, false
	}
	approval := entries[work.KindApproval][i]
	askedAt = approval.At
	for _, r := range entries[work.KindApprovalRequest] {
		if r.Data["kind"] != "handoff" || r.At.After(approval.At) {
			continue
		}
		askedAt = r.At
		if r.ID != 0 && r.ID == approval.ReplyTo {
			break
		}
	}
	return approval.At, askedAt, true
}

// ownerWaits are the spans the owner was waited on: each approval request and owner question
// until its first reply, else until it was resolved; one never answered is left out.
func ownerWaits(entries map[string][]store.WorkEntry) []interval {
	replies := firstReplies(entries[work.KindApproval], entries[work.KindOwnerAnswer])
	var out []interval
	for _, asks := range [][]store.WorkEntry{entries[work.KindApprovalRequest], entries[work.KindOwnerQuestion]} {
		for _, e := range asks {
			end, ok := replies[e.ID]
			if !ok && e.ResolvedAt != nil {
				end, ok = *e.ResolvedAt, true
			}
			if ok && end.After(e.At) {
				out = append(out, interval{wholeSecond(e.At), wholeSecond(end)})
			}
		}
	}
	return out
}

// firstReplies is the time of the first entry replying to each entry id.
func firstReplies(lists ...[]store.WorkEntry) map[int64]time.Time {
	out := map[int64]time.Time{}
	for _, es := range lists {
		for _, e := range es {
			if e.ReplyTo == 0 {
				continue
			}
			if at, seen := out[e.ReplyTo]; !seen || e.At.Before(at) {
				out[e.ReplyTo] = e.At
			}
		}
	}
	return out
}

// union merges overlapping intervals, sorted by start.
func union(ivs []interval) []interval {
	slices.SortFunc(ivs, func(a, b interval) int { return a.start.Compare(b.start) })
	var out []interval
	for _, iv := range ivs {
		if n := len(out); n > 0 && !iv.start.After(out[n-1].end) {
			out[n-1].end = maxTime(out[n-1].end, iv.end)
			continue
		}
		out = append(out, iv)
	}
	return out
}

func newest(es []store.WorkEntry) *store.WorkEntry {
	if len(es) == 0 {
		return nil
	}
	return &es[len(es)-1]
}

func wholeSecond(t time.Time) time.Time { return t.Truncate(time.Second) }

func seconds(d time.Duration) int64 { return int64(d / time.Second) }

func maxTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}
