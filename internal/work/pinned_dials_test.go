package work

import "testing"

// Plan detail is always at the strictest: no preset, request or stored dial vector loosens it.
func TestPlanDetailIsAlwaysAtTheStrictest(t *testing.T) {
	for level := MinLevel; level <= MaxLevel; level++ {
		if got := PresetDials(level).PlanDetail; got != MaxDial {
			t.Errorf("preset %d has plan detail %d", level, got)
		}
		pol := PolicyFor(level, &Dials{PlanDetail: 1})
		if pol.Dials.PlanDetail != MaxDial {
			t.Errorf("level %d: a request for plan detail 1 gave %d", level, pol.Dials.PlanDetail)
		}
		if pol.Custom {
			t.Errorf("level %d: asking for plan detail 1 made the job custom", level)
		}
		if err := (Dials{PlanDetail: 2}).ValidateAt(level); err != nil {
			t.Errorf("level %d: %v", level, err)
		}
	}
	if got := ResolveDials(Dials{Discovery: 1, Requirements: 1, PlannerFreedom: 1, PlanDetail: 1, Supervision: 1, ConsultRights: 3}).Dials.PlanDetail; got != MaxDial {
		t.Errorf("resolved plan detail %d", got)
	}
}

// The dial is not offered or tunable, and the owner cannot name it.
func TestPlanDetailIsNotOffered(t *testing.T) {
	if !IsPinnedDial(DialPlanDetail) || !IsPinnedDial(DialCodeReview) || IsPinnedDial(DialDiscovery) {
		t.Fatal("the pinned dials are code review, test level and plan detail")
	}
	for _, id := range TunableDialIDs() {
		if id == DialPlanDetail {
			t.Errorf("plan detail is tunable: %v", TunableDialIDs())
		}
	}
	for _, d := range DialInfos() {
		if d.ID == DialPlanDetail {
			t.Errorf("plan detail is offered")
		}
	}
}
