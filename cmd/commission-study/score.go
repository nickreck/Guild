package main

import (
	"math"
	"math/rand/v2"
	"slices"
)

// Forecast is a predicted amount: likely (P50) and a range meant to hold it 70% of the time
// (P15 to P85). Low and High are 0 when the predictor gives no range; P50 is 0 when it cannot
// predict at all, which leaves the commission unscored.
type Forecast struct {
	P50, Low, High float64
}

// Predictor learns from training commissions and predicts one target of another. Fit is called
// again before every prediction round, so it must replace what it learnt before.
type Predictor interface {
	Name() string
	Fit(train []Commission)
	Predict(c Commission) Forecast
}

// Target is what a study predicts: an amount of a commission, ok false when the commission does
// not have it (it is then neither trained on nor scored).
type Target struct {
	Name string
	Of   func(Commission) (float64, bool)
}

// Point is one out-of-sample prediction.
type Point struct {
	WorkID string
	Actual float64
	Pred   Forecast
}

// Result is how a predictor did out of sample: the median miss factor (exp of the median
// |log(actual/pred)|), the bias (geometric mean of actual/pred), the share of actuals inside
// the predicted range (NaN when it gave none), and how many commissions were scored.
type Result struct {
	Predictor string
	Target    string
	N         int
	Miss      float64
	Bias      float64
	InRange   float64
	Points    []Point
}

// bootstrapResamples is how many paired resamples Compare draws.
const bootstrapResamples = 2000

// having are the commissions that have the target.
func having(cs []Commission, t Target) []Commission {
	var out []Commission
	for _, c := range cs {
		if v, ok := t.Of(c); ok && v > 0 {
			out = append(out, c)
		}
	}
	return out
}

// Evaluate scores a predictor leaving one commission out at a time: it is fitted on every other
// commission that has the target and predicts the one left out. Commissions it cannot predict
// are not scored.
func Evaluate(cs []Commission, t Target, p Predictor) Result {
	return score(p.Name(), t.Name, loco(having(cs, t), t, p))
}

// loco is the leave-one-commission-out predictions on commissions that all have the target.
func loco(cs []Commission, t Target, p Predictor) []Point {
	var pts []Point
	for i, c := range cs {
		p.Fit(slices.Concat(cs[:i], cs[i+1:]))
		f := p.Predict(c)
		if f.P50 <= 0 || math.IsNaN(f.P50) || math.IsInf(f.P50, 0) {
			continue
		}
		actual, _ := t.Of(c)
		pts = append(pts, Point{WorkID: c.WorkID, Actual: actual, Pred: f})
	}
	return pts
}

func score(predictor, target string, pts []Point) Result {
	r := Result{Predictor: predictor, Target: target, N: len(pts), Points: pts, InRange: math.NaN()}
	if len(pts) == 0 {
		r.Miss, r.Bias = math.NaN(), math.NaN()
		return r
	}
	r.Miss = medianMiss(pts)
	var sumLog float64
	var ranged, inside int
	for _, p := range pts {
		sumLog += math.Log(p.Actual / p.Pred.P50)
		if p.Pred.Low > 0 && p.Pred.High > 0 {
			ranged++
			if p.Actual >= p.Pred.Low && p.Actual <= p.Pred.High {
				inside++
			}
		}
	}
	r.Bias = math.Exp(sumLog / float64(len(pts)))
	if ranged > 0 {
		r.InRange = float64(inside) / float64(ranged)
	}
	return r
}

func medianMiss(pts []Point) float64 {
	logs := make([]float64, len(pts))
	for i, p := range pts {
		logs[i] = math.Abs(math.Log(p.Actual / p.Pred.P50))
	}
	return math.Exp(median(logs))
}

// Compare is the candidate's median miss over the baseline's on the commissions both scored,
// with a 95% interval from a paired bootstrap over those commissions, seeded so it is the same
// every run. The candidate beats the baseline beyond noise only when hi < 1.
func Compare(candidate, baseline Result, seed uint64) (ratio, lo, hi float64) {
	base := make(map[string]Point, len(baseline.Points))
	for _, p := range baseline.Points {
		base[p.WorkID] = p
	}
	var a, b []Point
	for _, p := range candidate.Points {
		if q, ok := base[p.WorkID]; ok {
			a, b = append(a, p), append(b, q)
		}
	}
	if len(a) == 0 {
		return math.NaN(), math.NaN(), math.NaN()
	}
	ratio = medianMiss(a) / medianMiss(b)
	rng := rand.New(rand.NewPCG(seed, 0))
	ratios := make([]float64, 0, bootstrapResamples)
	ra, rb := make([]Point, len(a)), make([]Point, len(a))
	for range bootstrapResamples {
		for j := range ra {
			k := rng.IntN(len(a))
			ra[j], rb[j] = a[k], b[k]
		}
		// A perfect baseline (miss 1) makes the ratio meaningless, so that resample is dropped.
		baseMiss := medianMiss(rb)
		r := medianMiss(ra) / baseMiss
		if baseMiss == 1 || math.IsNaN(r) || math.IsInf(r, 0) {
			continue
		}
		ratios = append(ratios, r)
	}
	slices.Sort(ratios)
	return ratio, quantile(ratios, 0.025), quantile(ratios, 0.975)
}

// Nested is a predictor that, every time it is fitted, picks the candidate with the lowest
// leave-one-commission-out median miss on the training commissions alone and fits it on all of
// them, so the choice itself is out of sample. A tie goes to the earlier candidate.
type Nested struct {
	Label      string
	Target     Target
	Candidates []Predictor
	chosen     Predictor
}

// Name is the label of the nested choice.
func (n *Nested) Name() string { return n.Label }

// Fit chooses a candidate on the training commissions that have the target and fits it on them.
func (n *Nested) Fit(train []Commission) {
	inner := having(train, n.Target)
	best := math.Inf(1)
	n.chosen = nil
	for _, c := range n.Candidates {
		pts := loco(inner, n.Target, c)
		if len(pts) == 0 {
			continue
		}
		if m := medianMiss(pts); m < best {
			best, n.chosen = m, c
		}
	}
	if n.chosen != nil {
		n.chosen.Fit(inner)
	}
}

// Predict is the chosen candidate's prediction, none when no candidate could predict.
func (n *Nested) Predict(c Commission) Forecast {
	if n.chosen == nil {
		return Forecast{}
	}
	return n.chosen.Predict(c)
}

// Chosen is the name of the candidate the last Fit chose, "" when none could predict.
func (n *Nested) Chosen() string {
	if n.chosen == nil {
		return ""
	}
	return n.chosen.Name()
}

func median(v []float64) float64 {
	if len(v) == 0 {
		return math.NaN()
	}
	s := slices.Clone(v)
	slices.Sort(s)
	return quantile(s, 0.5)
}

// quantile interpolates linearly in a sorted slice.
func quantile(sorted []float64, q float64) float64 {
	if len(sorted) == 0 {
		return math.NaN()
	}
	pos := q * float64(len(sorted)-1)
	i := int(pos)
	if i+1 >= len(sorted) {
		return sorted[len(sorted)-1]
	}
	return sorted[i] + (pos-float64(i))*(sorted[i+1]-sorted[i])
}
