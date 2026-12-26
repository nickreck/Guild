package main

import (
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// labTitle is the title scripts/commission-lab.sh gives a commission: the request, the arm, the
// replicate, the claude config it ran on and, since each commission got a repo of its own, that
// ("lab R1 preset#2 cfg=real repo=own"). Without it the lab's commissions shared one repo.
var labTitle = regexp.MustCompile(`^lab (R\d+) ([a-z0-9]+)#\d+ cfg=([a-z]+)( repo=own)?$`)

// presetArm is the arm every other arm of a request is compared with.
const presetArm = "preset"

// missFloorZ is the median of |Z| for a standard normal Z: a predictor that knows a group's true
// log mean still misses a run by exp(missFloorZ·σ) at the median.
const missFloorZ = 0.674

// labRun is one finished lab commission with what its title says about it.
type labRun struct {
	request, arm, mode string
	// shared is a run on the repo every run of its lab shared: they saw each other as overlapping
	// work and coordinated, so they are not independent replicates.
	shared bool
	c      Commission
}

// labRuns are the commissions whose title the lab gave, in dataset order.
func labRuns(cs []Commission) []labRun {
	var out []labRun
	for _, c := range cs {
		if m := labTitle.FindStringSubmatch(c.Title); m != nil {
			out = append(out, labRun{request: m[1], arm: m[2], mode: m[3], shared: m[4] == "", c: c})
		}
	}
	return out
}

// labMetric is one measure of a lab run, and whether its run-to-run σ is reported.
type labMetric struct {
	name  string
	of    func(Commission) float64
	sigma bool
}

var labMetrics = []labMetric{
	{"total cost ($)", func(c Commission) float64 { return float64(c.TotalMicros) / 1e6 }, true},
	{"planning cost ($)", func(c Commission) float64 { return float64(c.PlanMicros) / 1e6 }, false},
	{"wall time (min)", func(c Commission) float64 { return float64(c.WallSec) / 60 }, true},
	{"merged pieces", func(c Commission) float64 { return float64(len(c.Pieces)) }, false},
}

// runSandbox reports the run-to-run noise of the lab's commissions. A dataset without lab
// commissions (the owner's own) gives no section, so the page made from the lab snapshot stays.
func runSandbox(ds Dataset, _ Options) ([]Section, error) {
	runs := labRuns(ds.Commissions)
	if len(runs) == 0 {
		return nil, nil
	}
	var own, shared []labRun
	for _, r := range runs {
		if r.shared {
			shared = append(shared, r)
		} else {
			own = append(own, r)
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%d finished lab commissions: %d on a repo of their own and %d sharing one repo. %s left out of the lab snapshot (not finished, cancelled or without cost). Claude config: %s.\n\n",
		len(runs), len(own), len(shared), workItems(len(ds.Left)), strings.Join(modes(runs), ", "))
	fmt.Fprintf(&b, "Each total equals planning + master + builders + reviewers of the merged pieces for %d of %d commissions.\n\n",
		countAdding(runs), len(runs))
	switch {
	case len(own) == 0:
		b.WriteString(noiseReport(groupRuns(shared), sharedIntro))
		b.WriteString(cleanRerun)
	case len(shared) == 0:
		b.WriteString(noiseReport(groupRuns(own), ownIntro))
	default:
		b.WriteString(noiseReport(groupRuns(own), ownIntro))
		b.WriteString(overlapReport(groupRuns(shared), groupRuns(own)))
	}
	return []Section{{Topic: "sandbox", Title: "Sandbox: run-to-run noise", Body: b.String()}}, nil
}

// What the runs the noise is measured on are: independent replicates, or, when the lab has none,
// the confounded runs on a shared repo.
const (
	ownIntro    = "Commissions on a repo of their own: independent replicates."
	sharedIntro = "**Confounded.** " + sharedRepo + " Overlap and coordination add spread of their own, so read σ and the floor below as a rough upper bound."
	// sharedRepo is why runs on a shared repo are not independent replicates.
	sharedRepo = "These commissions ran 4 at a time on one shared repo, so Guild flagged them to each other as overlapping work and their masters coordinated: they are not independent replicates, and their spread is not clean run-to-run noise (scripts/commission-lab/runs.md has the overlap notices and the runs that needed a nudge)."
)

// cleanRerun is how to measure the clean floor when no commission ran on a repo of its own.
const cleanRerun = `
## Clean rerun

No commission ran on a repo of its own yet. Its result replaces the upper bound above:

    scripts/commission-lab.sh run            # prints LAB=...; or run again in a lab: run LAB
    go run ./cmd/commission-study -db LAB/lab-snap.db -study sandbox -out docs/commission-study
    scripts/commission-lab.sh down LAB
`

// noiseReport is the per-group table, the pooled noise floor and the pilots of the runs, after
// intro says what they are.
func noiseReport(groups []labGroup, intro string) string {
	var b strings.Builder
	b.WriteString("## Per group\n\n" + intro + " Median (range) of each measure; σ is the standard deviation of the log across replicates (≈ the coefficient of variation).\n\n")
	b.WriteString(groupTable(groups))
	b.WriteString("\n## Noise floor\n\n")
	b.WriteString(floorTable(groups))
	fmt.Fprintf(&b, "\nσ is pooled within groups: √(Σ (log x − group mean)² ÷ Σ (n − 1)) over groups with 2 or more runs. Even a predictor that knew each group's true median would miss a run by exp(%.3f·σ) at the median (the median of |Z| for a normal Z is %.3f).\n", missFloorZ, missFloorZ)
	b.WriteString(pilots(groups))
	return b.String()
}

// overlapReport compares the runs that shared one repo with the independent runs of the same
// group: what running alongside overlapping work did to cost and time.
func overlapReport(shared, own []labGroup) string {
	ownOf := map[string]labGroup{}
	for _, g := range own {
		ownOf[g.label()] = g
	}
	header := []string{"group", "n shared", "n own"}
	for _, m := range labMetrics {
		if m.sigma {
			header = append(header, m.name+" shared", m.name+" own", "ratio of medians")
		}
	}
	rows := make([][]string, len(shared))
	for i, g := range shared {
		o := ownOf[g.label()]
		rows[i] = []string{g.label(), strconv.Itoa(len(g.runs)), strconv.Itoa(len(o.runs))}
		for _, m := range labMetrics {
			if m.sigma {
				s, w := median(g.values(m.of)), median(o.values(m.of))
				rows[i] = append(rows[i], num(s), num(w), times(s/w))
			}
		}
	}
	return "\n## Overlap run (confounded)\n\n" + sharedRepo + " Medians against the runs on a repo of their own.\n\n" +
		table(header, rows)
}

// labGroup is the runs of one request and arm.
type labGroup struct {
	request, arm string
	runs         []labRun
}

func (g labGroup) label() string { return g.request + " " + g.arm }

func (g labGroup) values(of func(Commission) float64) []float64 {
	out := make([]float64, len(g.runs))
	for i, r := range g.runs {
		out[i] = of(r.c)
	}
	return out
}

// groupRuns groups the runs by request and arm, sorted by label.
func groupRuns(runs []labRun) []labGroup {
	byLabel := map[string]*labGroup{}
	for _, r := range runs {
		key := labGroup{request: r.request, arm: r.arm}
		g, ok := byLabel[key.label()]
		if !ok {
			g = &key
			byLabel[key.label()] = g
		}
		g.runs = append(g.runs, r)
	}
	out := make([]labGroup, 0, len(byLabel))
	for _, label := range slices.Sorted(maps.Keys(byLabel)) {
		out = append(out, *byLabel[label])
	}
	return out
}

func modes(runs []labRun) []string {
	seen := map[string]bool{}
	for _, r := range runs {
		seen[r.mode] = true
	}
	return slices.Sorted(maps.Keys(seen))
}

// countAdding counts the runs whose total is exactly the sum of its parts: nothing outside the
// commission's own sessions was counted in it.
func countAdding(runs []labRun) int {
	n := 0
	for _, r := range runs {
		sum := r.c.PlanMicros + r.c.MasterMicros
		for _, p := range r.c.Pieces {
			sum += p.BuilderMicros + p.ReviewerMicros
		}
		if sum == r.c.TotalMicros {
			n++
		}
	}
	return n
}

func groupTable(groups []labGroup) string {
	header := []string{"group", "n"}
	for _, m := range labMetrics {
		header = append(header, m.name)
	}
	for _, m := range labMetrics {
		if m.sigma {
			header = append(header, "σ log "+m.name)
		}
	}
	rows := make([][]string, len(groups))
	for i, g := range groups {
		row := []string{g.label(), strconv.Itoa(len(g.runs))}
		for _, m := range labMetrics {
			xs := g.values(m.of)
			row = append(row, fmt.Sprintf("%s (%s to %s)", num(median(xs)), num(slices.Min(xs)), num(slices.Max(xs))))
		}
		for _, m := range labMetrics {
			if m.sigma {
				row = append(row, num(logSD(g.values(m.of))))
			}
		}
		rows[i] = row
	}
	return table(header, rows)
}

func floorTable(groups []labGroup) string {
	var rows [][]string
	for _, m := range labMetrics {
		if !m.sigma {
			continue
		}
		sigma, df := pooledLogSD(groups, m.of)
		rows = append(rows, []string{m.name, num(sigma), strconv.Itoa(df), times(missFloor(sigma))})
	}
	return table([]string{"measure", "pooled σ of log", "degrees of freedom", "best possible median miss"}, rows)
}

// pilots compares every other arm of a request with its preset: the ratio of medians, with every
// run shown, since a few runs a side is a pilot and not a verdict.
func pilots(groups []labGroup) string {
	preset := map[string]labGroup{}
	for _, g := range groups {
		if g.arm == presetArm {
			preset[g.request] = g
		}
	}
	var b strings.Builder
	for _, g := range groups {
		base, ok := preset[g.request]
		if g.arm == presetArm || !ok {
			continue
		}
		fmt.Fprintf(&b, "\n## Pilot: %s against %s (n=%d against n=%d)\n\nA pilot: too few runs for a verdict.\n\n",
			g.label(), base.label(), len(g.runs), len(base.runs))
		var rows [][]string
		for _, m := range labMetrics {
			if !m.sigma {
				continue
			}
			arm, ref := g.values(m.of), base.values(m.of)
			rows = append(rows, []string{m.name, points(arm), points(ref), times(median(arm) / median(ref))})
		}
		b.WriteString(table([]string{"measure", g.label(), base.label(), "ratio of medians"}, rows))
	}
	return b.String()
}

// points are the values, sorted, each to 3 significant digits.
func points(xs []float64) string {
	sorted := slices.Sorted(slices.Values(xs))
	out := make([]string, len(sorted))
	for i, x := range sorted {
		out[i] = num(x)
	}
	return strings.Join(out, ", ")
}

// logSD is the sample standard deviation of log x; NaN with fewer than 2 values or any x ≤ 0.
func logSD(xs []float64) float64 {
	sum, df := sumSquaredLogDev(xs)
	if df < 1 {
		return math.NaN()
	}
	return math.Sqrt(sum / float64(df))
}

// pooledLogSD is the within-group standard deviation of log x pooled over the groups with at
// least 2 positive values, and its degrees of freedom.
func pooledLogSD(groups []labGroup, of func(Commission) float64) (float64, int) {
	var sum float64
	var df int
	for _, g := range groups {
		s, d := sumSquaredLogDev(g.values(of))
		if d >= 1 {
			sum += s
			df += d
		}
	}
	if df == 0 {
		return math.NaN(), 0
	}
	return math.Sqrt(sum / float64(df)), df
}

// sumSquaredLogDev is Σ (log x − mean log x)² and n − 1; 0, 0 when any x ≤ 0.
func sumSquaredLogDev(xs []float64) (float64, int) {
	logs := make([]float64, len(xs))
	var mean float64
	for i, x := range xs {
		if x <= 0 {
			return 0, 0
		}
		logs[i] = math.Log(x)
		mean += logs[i]
	}
	if len(logs) < 2 {
		return 0, 0
	}
	mean /= float64(len(logs))
	var sum float64
	for _, l := range logs {
		sum += (l - mean) * (l - mean)
	}
	return sum, len(logs) - 1
}

// missFloor is the median miss ratio of a predictor that knows the true log mean, when runs
// scatter around it with log standard deviation sigma.
func missFloor(sigma float64) float64 { return math.Exp(missFloorZ * sigma) }

// times is a ratio written ×r, or n/a when there is none.
func times(r float64) string {
	if math.IsNaN(r) || math.IsInf(r, 0) {
		return "n/a"
	}
	return "×" + num(r)
}

// workItems is "1 work item was" or "n work items were".
func workItems(n int) string {
	if n == 1 {
		return "1 work item was"
	}
	return strconv.Itoa(n) + " work items were"
}
