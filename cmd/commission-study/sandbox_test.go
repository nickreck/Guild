package main

import (
	"math"
	"strings"
	"testing"

	"github.com/nickreck/guild/cloudapi/wire"
)

// labCommission is a finished commission whose whole cost was planning, so its parts add up.
func labCommission(title string, totalMicros, wallSec float64) Commission {
	c := Commission{Title: title}
	c.TotalMicros = int64(math.Round(totalMicros))
	c.PlanMicros = c.TotalMicros
	c.WallSec = int64(math.Round(wallSec))
	return c
}

// plantedLab is, on repos of their own, two preset groups whose log cost scatters by exactly ±0.3 and log wall time by
// ±0.5 around each group's centre (so the pooled σ is 0.3 and 0.5), and a discovery5 arm of R1
// that costs twice as much.
func plantedLab() []Commission {
	var cs []Commission
	add := func(req, arm string, cost, wall float64) {
		cs = append(cs, labGroupOf("lab "+req+" "+arm, " cfg=real repo=own", cost, wall)...)
	}
	add("R1", "preset", 1e6, 6000)
	add("R2", "preset", 4e6, 12000)
	add("R1", "discovery5", 2e6, 6000)
	return cs
}

// labGroupOf is three replicates titled prefix#k suffix, scattered by ±0.3 in log cost and ±0.5
// in log wall time around cost and wall.
func labGroupOf(prefix, suffix string, cost, wall float64) []Commission {
	var cs []Commission
	for i, k := range []float64{-1, 0, 1} {
		title := prefix + "#" + string(rune('1'+i)) + suffix
		cs = append(cs, labCommission(title, cost*math.Exp(0.3*k), wall*math.Exp(0.5*k)))
	}
	return cs
}

func sandboxBody(t *testing.T, cs []Commission) string {
	t.Helper()
	sections, err := runSandbox(Dataset{Commissions: cs}, Options{Seed: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(sections) != 1 || sections[0].Topic != "sandbox" {
		t.Fatalf("sections = %+v, want one sandbox section", sections)
	}
	return sections[0].Body
}

func TestRunSandboxRecoversAPlantedSigmaAndItsMissFloor(t *testing.T) {
	body := sandboxBody(t, plantedLab())
	for _, want := range []string{
		"| total cost ($) | 0.300 | 6 | ×1.22 |",
		"| wall time (min) | 0.500 | 6 | ×1.40 |",
		"| R2 preset | 3 | 4.00 (2.96 to 5.40) |",
		"exp(0.674·σ)",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("the section lacks %q:\n%s", want, body)
		}
	}
	if got, want := missFloor(0.3), math.Exp(0.674*0.3); math.Abs(got-want) > 1e-12 {
		t.Errorf("missFloor(0.3) = %v, want %v", got, want)
	}
}

func TestRunSandboxComparesAnArmWithItsPresetAsAPilot(t *testing.T) {
	body := sandboxBody(t, plantedLab())
	for _, want := range []string{
		"## Pilot: R1 discovery5 against R1 preset (n=3 against n=3)",
		"too few runs for a verdict",
		"| total cost ($) | 1.48, 2.00, 2.70 | 0.741, 1.00, 1.35 | ×2.00 |",
		"| wall time (min) | 60.7, 100, 165 | 60.7, 100, 165 | ×1.00 |",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("the section lacks %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, "Pilot: R2") {
		t.Errorf("a request with only its preset got a pilot:\n%s", body)
	}
}

func TestRunSandboxIgnoresOtherTitlesAndPrintsNoTitle(t *testing.T) {
	want := sandboxBody(t, plantedLab())
	others := append(plantedLab(),
		labCommission("lab R1 preset#4", 9e6, 99999),
		labCommission("lab R1 preset#4 cfg=real repo=own and more", 9e6, 99999),
		labCommission("Add retries to the webhook sender", 9e6, 99999))
	if got := sandboxBody(t, others); got != want {
		t.Errorf("other titles changed the section:\n%s\nwant:\n%s", got, want)
	}
	if strings.Contains(want, "#1") || strings.Contains(want, "cfg=") {
		t.Errorf("the section holds a lab title:\n%s", want)
	}
	if !strings.Contains(want, "Claude config: real.") {
		t.Errorf("the section does not say which claude config ran:\n%s", want)
	}
}

func TestRunSandboxComparesRunsOnASharedRepoApart(t *testing.T) {
	cs := append(plantedLab(), labGroupOf("lab R1 preset", " cfg=real", 3e6, 3000)...)
	body := sandboxBody(t, cs)
	floor, overlap := strings.Index(body, "## Noise floor"), strings.Index(body, "## Overlap run (confounded)")
	if floor < 0 || overlap < floor {
		t.Fatalf("want the noise floor, then the overlap run:\n%s", body)
	}
	for _, want := range []string{
		"12 finished lab commissions: 9 on a repo of their own and 3 sharing one repo.",
		"| total cost ($) | 0.300 | 6 | ×1.22 |",
		"| R1 preset | 3 | 3 | 3.00 | 1.00 | ×3.00 | 50.0 | 100 | ×0.500 |",
		ownIntro,
		"0 work items were left out",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("the section lacks %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, "**Confounded.**") || strings.Contains(body, "## Clean rerun") {
		t.Errorf("independent runs were labelled confounded:\n%s", body)
	}
}

func TestRunSandboxLabelsAFloorFromASharedRepoOnlyAsConfounded(t *testing.T) {
	body := sandboxBody(t, labGroupOf("lab R1 preset", " cfg=real", 3e6, 3000))
	ds := Dataset{Commissions: labGroupOf("lab R1 preset", " cfg=real", 3e6, 3000), Left: []Exclusion{{WorkID: "w9"}}}
	sections, err := runSandbox(ds, Options{})
	if err != nil || len(sections) != 1 {
		t.Fatalf("runSandbox = %v, %v", sections, err)
	}
	if !strings.Contains(sections[0].Body, "1 work item was left out") {
		t.Errorf("want one work item left out, in the singular:\n%s", sections[0].Body)
	}
	for _, want := range []string{"**Confounded.**", "rough upper bound", "| total cost ($) | 0.300 | 2 | ×1.22 |", "## Clean rerun"} {
		if !strings.Contains(body, want) {
			t.Errorf("the section lacks %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, "## Overlap run") || strings.Contains(body, ownIntro) {
		t.Errorf("runs on a shared repo alone were compared or called independent:\n%s", body)
	}
}

func TestRunSandboxGivesNoSectionWithoutLabCommissions(t *testing.T) {
	sections, err := runSandbox(Dataset{Commissions: []Commission{labCommission("Fix the build", 1e6, 60)}}, Options{})
	if err != nil || sections != nil {
		t.Fatalf("runSandbox = %v, %v; want no section and no error", sections, err)
	}
}

func TestRunSandboxCountsTotalsThatAreNotTheSumOfTheirParts(t *testing.T) {
	cs := plantedLab()
	cs[0].Pieces = []wire.PieceRecord{{BuilderMicros: 5, ReviewerMicros: 7}}
	cs[0].PlanMicros -= 12
	cs[1].MasterMicros = 1
	body := sandboxBody(t, cs)
	if !strings.Contains(body, "for 8 of 9 commissions") {
		t.Errorf("want 8 of 9 totals adding up:\n%s", body)
	}
}

func TestLogSDNeedsTwoPositiveValues(t *testing.T) {
	for name, xs := range map[string][]float64{"one value": {2}, "a zero": {1, 0, 2}, "negative": {1, -1}} {
		if got := logSD(xs); !math.IsNaN(got) {
			t.Errorf("%s: logSD = %v, want NaN", name, got)
		}
	}
	if got, want := logSD([]float64{1, math.E}), math.Sqrt(0.5); math.Abs(got-want) > 1e-12 {
		t.Errorf("logSD(1, e) = %v, want %v", got, want)
	}
	groups := []labGroup{{runs: []labRun{{c: labCommission("", 1e6, 1)}}}}
	if sigma, df := pooledLogSD(groups, labMetrics[0].of); !math.IsNaN(sigma) || df != 0 {
		t.Errorf("pooled over single runs = %v, %d; want NaN, 0", sigma, df)
	}
}
