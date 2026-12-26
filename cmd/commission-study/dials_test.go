package main

import (
	"fmt"
	"math"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/nickreck/guild/cloudapi/wire"
	"github.com/nickreck/guild/internal/work"
)

// dialCommission is a commission at a Discovery level with pieces of one grade.
func dialCommission(i, discovery, pieces, grade int, total float64) Commission {
	c := Commission{CommissionRecord: wire.CommissionRecord{WorkID: fmt.Sprintf("w%02d", i), TotalMicros: int64(total)},
		Dials: work.Dials{Discovery: discovery}}
	c.WallSec = int64(total / 1000)
	for j := range pieces {
		c.Pieces = append(c.Pieces, wire.PieceRecord{PieceID: fmt.Sprintf("p%d", j), Grade: grade})
	}
	return c
}

func discoveryDial() dial { return studiedDials[0] }

func TestDialEffectRecoversAPlantedEffect(t *testing.T) {
	rng := rand.New(rand.NewPCG(7, 0))
	var cs []Commission
	for i := range 40 {
		level, pieces, grade := 2+2*(i%2), 1+rng.IntN(6), 1+rng.IntN(5)
		logTotal := 14 + 0.7*math.Log(float64(pieces)) + 0.2*float64(grade) + 0.05*rng.NormFloat64()
		if level == 4 {
			logTotal += 0.5
		}
		cs = append(cs, dialCommission(i, level, pieces, grade, math.Exp(logTotal)))
	}
	ref, fx := dialEffects(cs, discoveryDial(), totalCost, rand.New(rand.NewPCG(1, 0)))
	if ref != "2" {
		t.Fatalf("reference %q, want 2 (the smaller of two equally common levels)", ref)
	}
	e := fx["4"]
	if math.Abs(e.coef-0.5) > 0.1 || e.lo > 0.5 || e.hi < 0.5 {
		t.Errorf("effect %+v, want 0.5 within 0.1 and inside its interval", e)
	}
}

func TestALevelWithFewerThanThreeCommissionsIsTooFew(t *testing.T) {
	var cs []Commission
	for i := range 8 {
		cs = append(cs, dialCommission(i, 3, 1+i%3, 2, 1e6*float64(1+i)))
	}
	cs = append(cs, dialCommission(8, 5, 2, 2, 5e6), dialCommission(9, 5, 3, 2, 6e6))
	out, comparisons := dialTable(cs, discoveryDial(), rand.New(rand.NewPCG(1, 0)))
	if comparisons != 0 {
		t.Errorf("%d coefficients with one level of three or more, want 0", comparisons)
	}
	if !strings.Contains(out, "| 5 | 2 | $5.50 | 1.53 | too few | too few |") {
		t.Errorf("level 5 (n 2) not marked too few:\n%s", out)
	}
	if !strings.Contains(out, "| 3 | 8 |") || !strings.Contains(out, "reference | reference |") {
		t.Errorf("level 3 is not the reference:\n%s", out)
	}
	if _, fx := dialEffects(cs, discoveryDial(), totalCost, rand.New(rand.NewPCG(1, 0))); fx != nil {
		t.Errorf("a coefficient %v with only one level of three or more", fx)
	}
}

func TestReferenceIsTheMostCommonLevel(t *testing.T) {
	if got := reference(map[string]int{"b": 2, "a": 2, "c": 1}); got != "a" {
		t.Errorf("reference %q, want a on a tie", got)
	}
	if got := reference(map[string]int{"b": 1, "c": 4}); got != "c" {
		t.Errorf("reference %q, want c", got)
	}
}

func TestDialsSectionIsObservationalAndCountsArms(t *testing.T) {
	cs := []Commission{dialCommission(0, 3, 1, 2, 1e6), dialCommission(1, 3, 2, 2, 2e6), dialCommission(2, 3, 3, 2, 3e6)}
	cs[0].DialArm, cs[1].DialArm = "lean", "lean"
	cs[2].RubricsHash = "0123456789abcdef"
	s := dialsSection(cs, 1)
	if s.Topic != "dials" {
		t.Errorf("topic %q", s.Topic)
	}
	body := s.Markdown()
	for _, want := range []string{"**Observational.**", "## Dial experiment arms", "| lean | 2 |", "| none | 1 |",
		"| 01234567 | 1 |", "## Consult limit", "| default | 3 |",
		"These tables give 0 coefficient intervals at 95% with no correction"} {
		if !strings.Contains(body, want) {
			t.Errorf("dials section lacks %q:\n%s", want, body)
		}
	}
}
