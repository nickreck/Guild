package main

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"

	"github.com/nickreck/guild/cloudapi/forecast"
)

// dial is a setting a commission ran with, read as a level word.
type dial struct {
	name  string
	level func(Commission) string
}

func orDefault(n int) string {
	if n == 0 {
		return "default"
	}
	return strconv.Itoa(n)
}

func orNone(s string) string {
	if s == "" {
		return "none"
	}
	return s
}

// rubricsHashLen is how much of a rubrics hash names it in a table.
const rubricsHashLen = 8

// studiedDials are the settings the dials study groups by.
var studiedDials = []dial{
	{"Discovery", func(c Commission) string { return orDefault(c.Dials.Discovery) }},
	{"Plan detail", func(c Commission) string { return orDefault(c.Dials.PlanDetail) }},
	{"Requirements", func(c Commission) string { return orDefault(c.Dials.Requirements) }},
	{"Supervision", func(c Commission) string { return orDefault(c.Dials.Supervision) }},
	{"Review rounds setting", func(c Commission) string { return orDefault(c.ReviewRoundsSetting) }},
	{"Consult limit", func(c Commission) string { return orDefault(c.ConsultLimit) }},
	{"Planner model", func(c Commission) string { return orNone(c.Planner) }},
	{"Rubrics", func(c Commission) string { return orNone(c.RubricsHash[:min(len(c.RubricsHash), rubricsHashLen)]) }},
	{"Autonomy", func(c Commission) string { return orNone(c.Autonomy) }},
}

// minLevelN is the fewest commissions a level needs before it gets a coefficient.
const minLevelN = 3

// dialResamples is how many bootstrap resamples a dial coefficient's interval draws.
const dialResamples = 1000

var (
	totalCost = Target{"total cost", func(c Commission) (float64, bool) { return float64(c.TotalMicros), c.TotalMicros > 0 }}
	wallTime  = Target{"wall time", func(c Commission) (float64, bool) { return float64(c.WallSec), c.WallSec > 0 }}
)

// effect is a level's coefficient against the reference level, with a 95% bootstrap interval.
type effect struct {
	coef, lo, hi float64
}

// dialFit is one commission's row of a dial's regression: the controls, its level and the log
// target.
type dialFit struct {
	controls []float64
	level    string
	amount   float64
}

func meanGrade(c Commission) float64 {
	var sum float64
	for _, r := range c.Pieces {
		sum += float64(r.Grade)
	}
	return sum / float64(max(len(c.Pieces), 1))
}

// levelCounts counts the commissions at each level.
func levelCounts(cs []Commission, d dial) map[string]int {
	n := map[string]int{}
	for _, c := range cs {
		n[d.level(c)]++
	}
	return n
}

// reference is the most common level, the smaller word on a tie.
func reference(counts map[string]int) string {
	var ref string
	for _, level := range slices.Sorted(maps.Keys(counts)) {
		if ref == "" || counts[level] > counts[ref] {
			ref = level
		}
	}
	return ref
}

// dialEffects is each level's coefficient against the reference level in a log-linear model of
// the target on [1, log pieces, mean grade, one indicator per other level], on the commissions at
// levels with at least minLevelN commissions. Levels with fewer get none.
func dialEffects(cs []Commission, d dial, t Target, rng *rand.Rand) (string, map[string]effect) {
	cs = having(cs, t)
	counts := levelCounts(cs, d)
	for level, n := range counts {
		if n < minLevelN {
			delete(counts, level)
		}
	}
	ref := reference(counts)
	var others []string
	for level := range counts {
		if level != ref {
			others = append(others, level)
		}
	}
	slices.Sort(others)
	if len(others) == 0 {
		return ref, nil
	}
	var rows []dialFit
	for _, c := range cs {
		if _, ok := counts[d.level(c)]; !ok {
			continue
		}
		amount, _ := t.Of(c)
		rows = append(rows, dialFit{[]float64{1, math.Log(float64(len(c.Pieces))), meanGrade(c)}, d.level(c), amount})
	}
	point, ok := fitLevels(rows, others)
	if !ok {
		return ref, nil
	}
	boot := make([][]float64, len(others))
	sample := make([]dialFit, len(rows))
	for range dialResamples {
		for i := range sample {
			sample[i] = rows[rng.IntN(len(rows))]
		}
		if !everyLevelIn(sample, append([]string{ref}, others...)) {
			continue
		}
		if coefs, ok := fitLevels(sample, others); ok {
			for i, x := range coefs {
				boot[i] = append(boot[i], x)
			}
		}
	}
	out := map[string]effect{}
	for i, level := range others {
		slices.Sort(boot[i])
		out[level] = effect{point[i], quantile(boot[i], 0.025), quantile(boot[i], 0.975)}
	}
	return ref, out
}

func everyLevelIn(rows []dialFit, levels []string) bool {
	seen := map[string]bool{}
	for _, r := range rows {
		seen[r.level] = true
	}
	for _, l := range levels {
		if !seen[l] {
			return false
		}
	}
	return true
}

// fitLevels fits the rows and returns the coefficients of the level indicators, in order.
func fitLevels(rows []dialFit, levels []string) ([]float64, bool) {
	xs := make([][]float64, len(rows))
	ys := make([]float64, len(rows))
	for i, r := range rows {
		x := slices.Clone(r.controls)
		for _, l := range levels {
			x = append(x, float64(b2i(r.level == l)))
		}
		xs[i], ys[i] = x, r.amount
	}
	m, ok := forecast.FitLog(xs, ys, nil)
	if !ok {
		return nil, false
	}
	return m.Coef[len(rows[0].controls):], true
}

func dialsSection(cs []Commission, seed uint64) Section {
	var b strings.Builder
	b.WriteString("**Observational.** The owner chose these settings per request, and the settings changed over time alongside the code, the rubrics and the models. A level's difference mixes its effect with the kind of request it was used for, so nothing here is causal. Coefficients control for log pieces and the mean final grade only.\n\n")
	fmt.Fprintf(&b, "%d commissions. Coefficient: the level's log difference from the reference level (the most common one) in a log-linear model on [log pieces, mean grade, level], with a 95%% bootstrap interval over commissions (%d resamples). A level with fewer than %d commissions gets none.\n\n",
		len(cs), dialResamples, minLevelN)
	comparisons := 0
	for i, d := range studiedDials {
		text, n := dialTable(cs, d, rand.New(rand.NewPCG(seed, uint64(i))))
		b.WriteString(text)
		comparisons += n
	}
	fmt.Fprintf(&b, "These tables give %d coefficient intervals at 95%% with no correction for multiplicity, so about %s of them could exclude 0 by chance alone.\n\n",
		comparisons, num(float64(comparisons)/20))
	b.WriteString("## Dial experiment arms\n\n")
	arms := map[string]int{}
	for _, c := range cs {
		arms[orNone(c.DialArm)]++
	}
	var rows [][]string
	for _, arm := range slices.Sorted(maps.Keys(arms)) {
		rows = append(rows, []string{arm, strconv.Itoa(arms[arm])})
	}
	b.WriteString(table([]string{"arm", "commissions"}, rows))
	b.WriteString("\nThe randomised dial experiment started on 2026-12-26, so almost no commission carries an arm yet.\n")
	return Section{Topic: "dials", Title: "Dials and settings (observational)", Body: b.String()}
}

// dialTable is one dial's levels: n, median cost and wall time, and each level's coefficients,
// with how many coefficients it gives.
func dialTable(cs []Commission, d dial, rng *rand.Rand) (string, int) {
	costRef, costFx := dialEffects(cs, d, totalCost, rng)
	timeRef, timeFx := dialEffects(cs, d, wallTime, rng)
	byLevel := map[string][]Commission{}
	for _, c := range cs {
		byLevel[d.level(c)] = append(byLevel[d.level(c)], c)
	}
	levels := slices.SortedFunc(maps.Keys(byLevel), func(a, b string) int {
		return cmp.Or(cmp.Compare(len(a), len(b)), cmp.Compare(a, b))
	})
	var rows [][]string
	for _, level := range levels {
		group := byLevel[level]
		rows = append(rows, []string{level, strconv.Itoa(len(group)), "$" + num(medianAmount(group, totalCost)/1e6),
			num(medianAmount(group, wallTime) / 3600), effectCell(level, len(group), costRef, costFx),
			effectCell(level, len(group), timeRef, timeFx)})
	}
	return "## " + d.name + "\n\n" + table([]string{"level", "n", "median total cost", "median wall hours",
		"cost coefficient", "time coefficient"}, rows) + "\n", len(costFx) + len(timeFx)
}

func medianAmount(cs []Commission, t Target) float64 {
	var v []float64
	for _, c := range having(cs, t) {
		x, _ := t.Of(c)
		v = append(v, x)
	}
	return median(v)
}

func effectCell(level string, n int, ref string, fx map[string]effect) string {
	switch {
	case n < minLevelN:
		return "too few"
	case level == ref:
		return "reference"
	}
	e, ok := fx[level]
	if !ok {
		return "n/a"
	}
	return num(e.coef) + " (" + num(e.lo) + " to " + num(e.hi) + ")"
}
