package main

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/nickreck/guild/cloudapi/forecast"
	"github.com/nickreck/guild/cloudapi/wire"
	"github.com/nickreck/guild/internal/factory"
)

// gradeFormula turns a piece's stored grade (and its record) into one number. ok is false when
// the piece's rubric version lacks what the formula needs: a missing category is missing, never
// scored as 1.
type gradeFormula struct {
	name string
	of   func(g factory.Grade, r wire.PieceRecord) (float64, bool)
}

// weightedMean is the mean of the piece's category scores under w, over the categories the
// piece's rubric has; ok is false when those categories weigh nothing.
func weightedMean(g factory.Grade, w factory.Weights) (float64, bool) {
	var sum, weight float64
	for _, c := range g.Categories {
		sum += w[c.ID] * float64(c.Score)
		weight += w[c.ID]
	}
	if weight <= 0 {
		return 0, false
	}
	return sum / weight, true
}

// shippedGrade is the grade the shipped weights give, rounded as factory.GradePiece rounds it.
func shippedGrade(g factory.Grade) (int, bool) {
	mean, ok := weightedMean(g, factory.DefaultWeights())
	if !ok {
		return 0, false
	}
	mean = math.Round(mean*1e6) / 1e6
	return min(5, max(1, int(math.Round(mean)))), true
}

func weightedFormula(name string, w factory.Weights) gradeFormula {
	return gradeFormula{name, func(g factory.Grade, _ wire.PieceRecord) (float64, bool) { return weightedMean(g, w) }}
}

func scores(g factory.Grade) []float64 {
	out := make([]float64, len(g.Categories))
	for i, c := range g.Categories {
		out[i] = float64(c.Score)
	}
	return out
}

// trueFacts counts the distinct facts the planner or code set. ok is false when the grade
// carries no fact record at all (neither facts nor any category's yes or code list), so an old
// grade is missing, not a grade with no true fact.
func trueFacts(g factory.Grade) (float64, bool) {
	recorded := g.Facts != nil
	seen := map[string]bool{}
	for _, c := range g.Categories {
		recorded = recorded || c.Yes != nil || c.Code != nil
		for _, id := range slices.Concat(c.Yes, c.Code) {
			seen[id] = true
		}
	}
	for _, f := range g.Facts {
		seen[f.ID] = true
	}
	return float64(len(seen)), recorded
}

func topTwoMean(g factory.Grade) (float64, bool) {
	s := scores(g)
	if len(s) < 2 {
		return 0, false
	}
	slices.Sort(s)
	return (s[len(s)-1] + s[len(s)-2]) / 2, true
}

func maxScore(g factory.Grade) (float64, bool) {
	s := scores(g)
	if len(s) == 0 {
		return 0, false
	}
	return slices.Max(s), true
}

func equalMean(g factory.Grade) (float64, bool) {
	s := scores(g)
	if len(s) == 0 {
		return 0, false
	}
	var sum float64
	for _, x := range s {
		sum += x
	}
	return sum / float64(len(s)), true
}

func categoryScore(id string) gradeFormula {
	return gradeFormula{"category " + id, func(g factory.Grade, _ wire.PieceRecord) (float64, bool) {
		for _, c := range g.Categories {
			if c.ID == id {
				return float64(c.Score), true
			}
		}
		return 0, false
	}}
}

// gradeOnly adapts a formula of the grade alone.
func gradeOnly(f func(factory.Grade) (float64, bool)) func(factory.Grade, wire.PieceRecord) (float64, bool) {
	return func(g factory.Grade, _ wire.PieceRecord) (float64, bool) { return f(g) }
}

// storedFinal is what Guild routes and forecasts with, and the baseline every formula is
// compared to.
var storedFinal = gradeFormula{"stored final grade", func(g factory.Grade, _ wire.PieceRecord) (float64, bool) {
	return float64(g.Final), true
}}

// storedComputed is the stored weighted-mean grade before the floors lift it.
var storedComputed = gradeFormula{"stored computed grade (no floors)", func(g factory.Grade, _ wire.PieceRecord) (float64, bool) {
	return float64(g.Computed), true
}}

// gradeFormulas are the formulas compared, each category of cats scored alone last.
func gradeFormulas(cats []string) []gradeFormula {
	fs := []gradeFormula{
		storedFinal,
		storedComputed,
		{"no grade", func(factory.Grade, wire.PieceRecord) (float64, bool) { return 0, true }},
		{"shipped weights, rounded", gradeOnly(func(g factory.Grade) (float64, bool) {
			n, ok := shippedGrade(g)
			return float64(n), ok
		})},
		weightedFormula("shipped weights, unrounded", factory.DefaultWeights()),
		{"stored mean", gradeOnly(func(g factory.Grade) (float64, bool) { return g.Mean, true })},
		{"equal weights", gradeOnly(equalMean)},
		{"max category", gradeOnly(maxScore)},
		{"top-2 mean", gradeOnly(topTwoMean)},
		{"true facts", gradeOnly(trueFacts)},
		{"tier", func(_ factory.Grade, r wire.PieceRecord) (float64, bool) { return float64(r.Tier), r.Tier > 0 }},
	}
	for _, id := range cats {
		fs = append(fs, categoryScore(id))
	}
	return fs
}

// piecePart is an amount of a piece predicted by a log-linear model on [1, grade] and, when
// ratio is set, the log price ratio of the model that did the work.
type piecePart struct {
	name   string
	amount func(wire.PieceRecord) float64
	ratio  func(wire.PieceRecord) float64
}

var (
	builderCost  = piecePart{"builder cost", func(r wire.PieceRecord) float64 { return float64(r.BuilderMicros) }, func(r wire.PieceRecord) float64 { return r.BuilderRatio }}
	reviewerCost = piecePart{"reviewer cost", func(r wire.PieceRecord) float64 { return float64(r.ReviewerMicros) }, func(r wire.PieceRecord) float64 { return r.ReviewerRatio }}
	duration     = piecePart{"duration", func(r wire.PieceRecord) float64 { return float64(r.DurationSec) }, nil}
)

// row is the feature vector of a piece, ok false when the grade or the price ratio is missing.
func (pp piecePart) row(c Commission, r wire.PieceRecord, f gradeFormula) ([]float64, bool) {
	g, ok := c.Grades[r.PieceID]
	if !ok {
		return nil, false
	}
	x, ok := f.of(g, r)
	if !ok {
		return nil, false
	}
	if pp.ratio == nil {
		return []float64{1, x}, true
	}
	ratio := pp.ratio(r)
	if ratio <= 0 {
		return nil, false
	}
	return []float64{1, x, math.Log(ratio)}, true
}

// fitPart fits the part's model on every piece of train it can read.
func fitPart(train []Commission, f gradeFormula, pp piecePart) (forecast.LogModel, bool) {
	var xs [][]float64
	var ys []float64
	for _, c := range train {
		for _, r := range c.Pieces {
			if x, ok := pp.row(c, r, f); ok && pp.amount(r) > 0 {
				xs, ys = append(xs, x), append(ys, pp.amount(r))
			}
		}
	}
	return forecast.FitLog(xs, ys, nil)
}

// rolled is a Predictor of a commission's sum of piece parts: each part is fitted per piece on
// the training commissions, and the commission's prediction sums its merged pieces. It predicts
// nothing when one piece cannot be read.
type rolled struct {
	formula gradeFormula
	parts   []piecePart
	models  []forecast.LogModel
}

func (m *rolled) Name() string { return m.formula.name }

func (m *rolled) Fit(train []Commission) {
	m.models = m.models[:0]
	for _, pp := range m.parts {
		model, ok := fitPart(train, m.formula, pp)
		if !ok {
			m.models = m.models[:0]
			return
		}
		m.models = append(m.models, model)
	}
}

func (m *rolled) Predict(c Commission) Forecast {
	if len(m.models) != len(m.parts) {
		return Forecast{}
	}
	var sum float64
	for _, r := range c.Pieces {
		for i, pp := range m.parts {
			x, ok := pp.row(c, r, m.formula)
			if !ok {
				return Forecast{}
			}
			sum += m.models[i].Median(x)
		}
	}
	return Forecast{P50: sum}
}

// sumTarget is the commission's sum of the parts over its merged pieces.
func sumTarget(name string, parts ...piecePart) Target {
	return Target{name, func(c Commission) (float64, bool) {
		var sum float64
		for _, r := range c.Pieces {
			for _, pp := range parts {
				sum += pp.amount(r)
			}
		}
		return sum, len(c.Pieces) > 0
	}}
}

// pieceResult scores one part per piece, leaving one commission out at a time.
func pieceResult(cs []Commission, f gradeFormula, pp piecePart) Result {
	var pts []Point
	for i, c := range cs {
		model, ok := fitPart(slices.Concat(cs[:i], cs[i+1:]), f, pp)
		if !ok {
			continue
		}
		for _, r := range c.Pieces {
			if x, ok := pp.row(c, r, f); ok && pp.amount(r) > 0 {
				pts = append(pts, Point{WorkID: c.WorkID + "/" + r.PieceID, Actual: pp.amount(r), Pred: Forecast{P50: model.Median(x)}})
			}
		}
	}
	return score(f.name, pp.name, pts)
}

// weightGrid are the multiples of a category's unit weight the search tries.
var weightGrid = []float64{0, 0.5, 1, 2, 3}

// Search limits: coordinate sweeps and inner folds.
const (
	searchSweeps = 3
	innerFolds   = 5
)

// unitWeights are the weights a multiple of 1 stands for: the shipped weight, or for a category
// the shipped rubric does not have, the mean shipped weight. The search starts from the shipped
// weights, so such a category starts at 0.
func unitWeights(cats []string) (unit, start factory.Weights) {
	shipped := factory.DefaultWeights()
	var mean float64
	for _, w := range shipped {
		mean += w / float64(len(shipped))
	}
	unit, start = factory.Weights{}, factory.Weights{}
	for _, id := range cats {
		if w, ok := shipped[id]; ok {
			unit[id], start[id] = w, 1
			continue
		}
		unit[id], start[id] = mean, 0
	}
	return unit, start
}

func scaled(unit, mult factory.Weights) factory.Weights {
	out := factory.Weights{}
	for id, m := range mult {
		out[id] = m * unit[id]
	}
	return out
}

// kFoldMiss is the median miss of the rolled model under w, fitted on all but one fold of the
// commissions at a time (fold = position mod k).
func kFoldMiss(cs []Commission, t Target, parts []piecePart, w factory.Weights) float64 {
	m := &rolled{formula: weightedFormula("", w), parts: parts}
	var pts []Point
	for fold := range innerFolds {
		var train, test []Commission
		for i, c := range cs {
			if i%innerFolds == fold {
				test = append(test, c)
				continue
			}
			train = append(train, c)
		}
		m.Fit(train)
		for _, c := range test {
			if f := m.Predict(c); f.P50 > 0 {
				actual, _ := t.Of(c)
				pts = append(pts, Point{WorkID: c.WorkID, Actual: actual, Pred: f})
			}
		}
	}
	if len(pts) == 0 {
		return math.Inf(1)
	}
	return medianMiss(pts)
}

// searchWeights is coordinate descent over each category's multiple of its unit weight, scored
// by inner k-fold, from the shipped weights, for at most searchSweeps sweeps. A tie keeps the
// current value. It returns the multiples.
func searchWeights(cs []Commission, t Target, parts []piecePart, cats []string) factory.Weights {
	cs = having(cs, t)
	unit, mult := unitWeights(cats)
	best := kFoldMiss(cs, t, parts, scaled(unit, mult))
	for range searchSweeps {
		changed := false
		for _, id := range cats {
			current := mult[id]
			for _, m := range weightGrid {
				if m == current {
					continue
				}
				mult[id] = m
				if miss := kFoldMiss(cs, t, parts, scaled(unit, mult)); miss < best {
					best, current, changed = miss, m, true
				}
			}
			mult[id] = current
		}
		if !changed {
			break
		}
	}
	return mult
}

// searched is a Predictor that searches the weights on its training commissions, then fits the
// rolled model with them. picks keeps every fit's multiples, one per outer fold.
type searched struct {
	target Target
	parts  []piecePart
	cats   []string
	model  rolled
	picks  []factory.Weights
}

func (s *searched) Name() string { return "searched weights (nested)" }

func (s *searched) Fit(train []Commission) {
	mult := searchWeights(train, s.target, s.parts, s.cats)
	s.picks = append(s.picks, mult)
	unit, _ := unitWeights(s.cats)
	s.model = rolled{formula: weightedFormula(s.Name(), scaled(unit, mult)), parts: s.parts}
	s.model.Fit(train)
}

func (s *searched) Predict(c Commission) Forecast { return s.model.Predict(c) }

// categoriesOf are the category ids the stored grades use, the shipped ones first in rubric
// order, then the others by name.
func categoriesOf(cs []Commission) []string {
	var out []string
	for _, cat := range factory.DefaultGrading().Categories {
		out = append(out, cat.ID)
	}
	var extra []string
	for _, c := range cs {
		for _, g := range c.Grades {
			for _, cat := range g.Categories {
				if !slices.Contains(out, cat.ID) && !slices.Contains(extra, cat.ID) {
					extra = append(extra, cat.ID)
				}
			}
		}
	}
	slices.Sort(extra)
	return append(out, extra...)
}

// recomputeCounts counts the merged pieces whose shipped-weights grade differs from the stored
// computed grade, apart for pieces graded on exactly the shipped categories and the others.
type recomputeCounts struct {
	shipped, shippedMismatch, other, otherMismatch int
}

func countRecompute(cs []Commission) recomputeCounts {
	shippedIDs := categoriesOf(nil)
	var n recomputeCounts
	for _, c := range cs {
		for _, r := range c.Pieces {
			g, ok := c.Grades[r.PieceID]
			if !ok {
				continue
			}
			got, _ := shippedGrade(g)
			mismatch := got != g.Computed
			ids := make([]string, len(g.Categories))
			for i, cat := range g.Categories {
				ids[i] = cat.ID
			}
			if slices.Equal(ids, shippedIDs) {
				n.shipped++
				n.shippedMismatch += b2i(mismatch)
				continue
			}
			n.other++
			n.otherMismatch += b2i(mismatch)
		}
	}
	return n
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// runRubric compares grade formulas and searched weights as predictors of piece and commission
// cost and time, and studies the dials.
func runRubric(ds Dataset, o Options) ([]Section, error) {
	return []Section{rubricSection(ds.Commissions, o.Seed), dialsSection(ds.Commissions, o.Seed)}, nil
}

// rolledTargets are the commission-level sums the rubric study scores.
var rolledTargets = []struct {
	target Target
	parts  []piecePart
}{
	{sumTarget("builders+reviewers cost", builderCost, reviewerCost), []piecePart{builderCost, reviewerCost}},
	{sumTarget("sum of piece durations", duration), []piecePart{duration}},
}

func rubricSection(cs []Commission, seed uint64) Section {
	var b strings.Builder
	cats := categoriesOf(cs)
	rc := countRecompute(cs)
	pieces := 0
	for _, c := range cs {
		pieces += len(c.Pieces)
	}
	fmt.Fprintf(&b, "%d commissions, %d merged pieces. Every score leaves one commission out; the weight search is nested inside that fold.\n\n", len(cs), pieces)
	b.WriteString("## Recomputing the shipped grade\n\n")
	fmt.Fprintf(&b, "The shipped weights, rounded as Guild rounds, give a grade other than the stored computed grade on %d of %d pieces graded on the shipped categories, and on %d of %d pieces graded on a rubric with other categories (those rubrics carry their own weights, so a difference there is expected).\n\n",
		rc.shippedMismatch, rc.shipped, rc.otherMismatch, rc.other)
	b.WriteString("A category missing from a piece's rubric version is missing, not scored as 1: weighted means use the categories the piece has, and a single-category formula skips pieces without it.\n\n")
	fmt.Fprintf(&b, "The true-facts formula skips %d of %d pieces whose stored grade carries no fact record, and a commission with such a piece is not scored on it.\n\n",
		piecesWithout(cs, trueFacts), pieces)

	formulas := gradeFormulas(cats)
	b.WriteString(pieceTable(cs, formulas))
	for _, rt := range rolledTargets {
		b.WriteString(rolledTable(cs, formulas, rt.target, rt.parts, seed))
		b.WriteString(floorsLine(cs, rt.target, rt.parts, seed))
		b.WriteString(searchReport(cs, rt.target, rt.parts, cats, seed))
	}
	b.WriteString("## How many comparisons\n\n")
	fmt.Fprintf(&b, "This page makes %d comparisons against the stored final grade at 95%% with no correction for multiplicity, so about %s of them could look like a win by chance alone. The weighted-mean formulas (shipped weights rounded and unrounded, stored mean, equal weights) are nearly the same number per piece, so where they win together that is one finding, not four.\n\n",
		len(rolledTargets)*len(formulas), num(float64(len(rolledTargets)*len(formulas))/20))
	b.WriteString("## Caveat: grades also route\n\n")
	b.WriteString("The final grade also picks the builder's model and effort, so a different weighting would change which model builds a piece and hence what it costs. This offline study sees only how well a grade predicts cost and time under the routing that happened; it cannot see that causal effect.\n")
	return Section{Topic: "rubric", Title: "Rubrics, grade formulas and weights", Body: b.String()}
}

// piecesWithout counts the merged pieces whose grade the formula cannot read.
func piecesWithout(cs []Commission, of func(factory.Grade) (float64, bool)) int {
	n := 0
	for _, c := range cs {
		for _, r := range c.Pieces {
			if _, ok := of(c.Grades[r.PieceID]); !ok {
				n++
			}
		}
	}
	return n
}

// floorsLine reads the stored computed grade against the stored final grade: they differ only
// by the floors (final = max(computed, floor)).
func floorsLine(cs []Commission, t Target, parts []piecePart, seed uint64) string {
	lifted, pieces := 0, 0
	for _, c := range cs {
		for _, r := range c.Pieces {
			g := c.Grades[r.PieceID]
			pieces++
			lifted += b2i(g.Final > g.Computed)
		}
	}
	computed := Evaluate(cs, t, &rolled{formula: storedComputed, parts: parts})
	final := Evaluate(cs, t, &rolled{formula: storedFinal, parts: parts})
	return fmt.Sprintf("Floors lifted the grade of %d of %d pieces. The stored computed grade differs from the stored final grade only by them, so its ratio is what the floors do to the forecast of %s (below 1: the grade predicts better without them): %s\n\n",
		lifted, pieces, t.Name, compareLine(computed, final, seed))
}

// pieceTable is each formula's out-of-sample miss per piece: builder cost on [1, g, log builder
// ratio], reviewer cost on [1, g, log reviewer ratio], duration on [1, g].
func pieceTable(cs []Commission, formulas []gradeFormula) string {
	var b strings.Builder
	b.WriteString("## Piece misses per grade formula\n\n")
	b.WriteString("Log-linear per piece: builder cost on [grade, log builder price ratio], reviewer cost on [grade, log reviewer price ratio], duration on [grade]. Median miss factor, n pieces.\n\n")
	var rows [][]string
	for _, f := range formulas {
		row := []string{f.name}
		for _, pp := range []piecePart{builderCost, reviewerCost, duration} {
			r := pieceResult(cs, f, pp)
			row = append(row, "×"+num(r.Miss)+" ("+strconv.Itoa(r.N)+")")
		}
		rows = append(rows, row)
	}
	b.WriteString(table([]string{"formula", "builder cost", "reviewer cost", "duration"}, rows))
	b.WriteString("\n")
	return b.String()
}

// rolledTable is each formula's commission-level miss, compared to the stored final grade.
func rolledTable(cs []Commission, formulas []gradeFormula, t Target, parts []piecePart, seed uint64) string {
	var b strings.Builder
	fmt.Fprintf(&b, "## Commission %s, summed from the piece models\n\n", t.Name)
	base := Evaluate(cs, t, &rolled{formula: storedFinal, parts: parts})
	var rows [][]string
	for _, f := range formulas {
		if f.name == storedFinal.name {
			rows = append(rows, []string{f.name, strconv.Itoa(base.N), "×" + num(base.Miss), num(base.Bias), "1", "baseline"})
			continue
		}
		r := Evaluate(cs, t, &rolled{formula: f, parts: parts})
		ratio, lo, hi := Compare(r, base, seed)
		rows = append(rows, []string{f.name, strconv.Itoa(r.N), "×" + num(r.Miss), num(r.Bias),
			num(ratio) + " (" + num(lo) + " to " + num(hi) + ")", verdict(lo, hi)})
	}
	b.WriteString(table([]string{"formula", "n", "median miss", "bias", "÷ stored final (95% interval)", "verdict"}, rows))
	b.WriteString("\n")
	return b.String()
}

// searchReport scores the nested weight search on the target and shows its picks.
func searchReport(cs []Commission, t Target, parts []piecePart, cats []string, seed uint64) string {
	var b strings.Builder
	fmt.Fprintf(&b, "### Searched weights for %s\n\n", t.Name)
	fmt.Fprintf(&b, "Coordinate descent over each category's weight as a multiple (%s) of its unit weight (the shipped weight; for a category the shipped rubric lacks, the mean shipped weight, starting at 0), at most %d sweeps, scored by %d-fold by commission inside each outer fold.\n\n",
		joinNums(weightGrid), searchSweeps, innerFolds)
	s := &searched{target: t, parts: parts, cats: cats}
	r := Evaluate(cs, t, s)
	base := Evaluate(cs, t, &rolled{formula: storedFinal, parts: parts})
	b.WriteString(resultTable([]Result{r, base}))
	b.WriteString("\n" + compareLine(r, base, seed) + "\n\n")

	unit, _ := unitWeights(cats)
	all := scaled(unit, searchWeights(cs, t, parts, cats))
	shipped := factory.DefaultWeights()
	var rows [][]string
	for _, id := range cats {
		modal, share := stability(s.picks, id)
		rows = append(rows, []string{id, num(shipped[id]), num(all[id]), num(shipped[id] / weightSum(shipped, cats)),
			num(all[id] / weightSum(all, cats)), num(modal), percent(share)})
	}
	b.WriteString(table([]string{"category", "shipped weight", "all-data searched weight", "shipped share", "searched share",
		"most picked multiple", "folds picking it"}, rows))
	fmt.Fprintf(&b, "\nStability is over the %d outer folds.\n\n", len(s.picks))
	return b.String()
}

func weightSum(w factory.Weights, cats []string) float64 {
	var sum float64
	for _, id := range cats {
		sum += w[id]
	}
	return sum
}

// stability is the multiple most folds picked for a category (the smaller on a tie) and the
// share of folds that picked it.
func stability(picks []factory.Weights, id string) (modal, share float64) {
	if len(picks) == 0 {
		return math.NaN(), math.NaN()
	}
	counts := map[float64]int{}
	for _, p := range picks {
		counts[p[id]]++
	}
	best := -1
	for _, m := range weightGrid {
		if counts[m] > best {
			modal, best = m, counts[m]
		}
	}
	return modal, float64(best) / float64(len(picks))
}

func joinNums(xs []float64) string {
	out := make([]string, len(xs))
	for i, x := range xs {
		out[i] = num(x)
	}
	return strings.Join(out, ", ")
}
