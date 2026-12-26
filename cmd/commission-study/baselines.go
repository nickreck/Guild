package main

import (
	"slices"
	"time"

	"github.com/nickreck/guild/cloudapi/forecast"
	"github.com/nickreck/guild/cloudapi/wire"
	"github.com/nickreck/guild/internal/factory"
)

// medianOf predicts the training commissions' median of the target, with their P15 to P85 as
// the range.
type medianOf struct {
	target         Target
	p50, low, high float64
}

// MedianOf is the baseline that knows nothing of the commission: the median of the target.
func MedianOf(t Target) Predictor { return &medianOf{target: t} }

func (m *medianOf) Name() string { return "median" }

func (m *medianOf) Fit(train []Commission) {
	var v []float64
	for _, c := range having(train, m.target) {
		x, _ := m.target.Of(c)
		v = append(v, x)
	}
	slices.Sort(v)
	m.p50, m.low, m.high = quantile(v, 0.5), quantile(v, 0.15), quantile(v, 0.85)
}

func (m *medianOf) Predict(Commission) Forecast {
	return Forecast{P50: m.p50, Low: m.low, High: m.high}
}

// recorded is a forecast Guild recorded on the commission itself.
type recorded struct {
	name string
	of   func(Commission) Forecast
}

// Recorded is a forecast read from the commission's record (what the owner was shown); it
// learns nothing. A commission without one (P50 0) is skipped, never scored as 0.
func Recorded(name string, of func(Commission) Forecast) Predictor { return recorded{name, of} }

func (r recorded) Name() string                  { return r.name }
func (r recorded) Fit([]Commission)              {}
func (r recorded) Predict(c Commission) Forecast { return r.of(c) }

// servedRefit is the forecast Guild serves, refitted on the training commissions the way the
// Guild cloud fits it.
type servedRefit struct {
	set    string
	ratio  forecast.PriceRatio
	models forecast.Models
}

// ServedRefit predicts a commission's total cost at plan approval: what planning cost, plus the
// served cost forecast (builders, reviewers and the master after planning) of its merged pieces,
// with models refitted on the training commissions on the named feature set.
func ServedRefit(set string) Predictor {
	return &servedRefit{set: set, ratio: factory.RatioFrom(factory.CatalogPrices{})}
}

func (s *servedRefit) Name() string { return "served refit (" + s.set + ")" }

func (s *servedRefit) Fit(train []Commission) {
	var pieces []forecast.PieceSample
	comms := make([]forecast.CommissionSample, 0, len(train))
	for _, c := range train {
		for _, p := range c.Pieces {
			pieces = append(pieces, pieceSample(p))
		}
		comms = append(comms, commissionSample(c.CommissionRecord))
	}
	s.models = forecast.Fit(pieces, comms, s.set, forecast.DefaultModels())
}

func (s *servedRefit) Predict(c Commission) Forecast {
	planned := make([]forecast.PlannedPiece, len(c.Pieces))
	for i, p := range c.Pieces {
		planned[i] = forecast.PlannedPiece{Traits: traitsOf(p), Builder: p.Builder, Reviewer: p.Reviewer}
	}
	f, ok := forecast.ForecastCost(s.models, planned, c.Planner, s.ratio)
	if !ok {
		return Forecast{}
	}
	plan := float64(c.PlanMicros)
	return Forecast{P50: plan + float64(f.P50Micros), Low: plan + float64(f.LowMicros), High: plan + float64(f.HighMicros)}
}

// traitsOf, pieceSample and commissionSample turn records into the forecast's samples as the
// Guild cloud does (its estimates store, which this repo cannot import).
func traitsOf(r wire.PieceRecord) forecast.Traits {
	return forecast.Traits{Grade: r.Grade, Yes: r.Yes, Blast: r.Blast, Specificity: r.Specificity,
		Kind: r.Kind, Effort: r.BuilderEffort, Categories: r.Categories, Facts: r.TrueFacts}
}

func pieceSample(r wire.PieceRecord) forecast.PieceSample {
	return forecast.PieceSample{Group: r.WorkID, Traits: traitsOf(r), BuilderRatio: r.BuilderRatio, ReviewerRatio: r.ReviewerRatio,
		BuilderMicros: r.BuilderMicros, ReviewMicros: r.ReviewerMicros, Duration: time.Duration(r.DurationSec) * time.Second}
}

// commissionSample counts what the master cost after planning only once the commission is
// finished, as the cloud does.
func commissionSample(r wire.CommissionRecord) forecast.CommissionSample {
	c := forecast.CommissionSample{Pieces: r.Pieces, Guess: r.GuessPieces, PlannerRatio: r.PlannerRatio,
		PlanMicros: r.PlanMicros, PlanTime: time.Duration(r.PlanSec) * time.Second}
	if r.Finished {
		c.MasterMicros = r.MasterMicros
	}
	return c
}
