package main

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Section is one generated page of the study: written to <out>/<Topic>.md.
type Section struct {
	Topic string
	Title string
	Body  string
}

// Markdown is the page as written.
func (s Section) Markdown() string {
	return "# " + s.Title + "\n\n" + strings.TrimRight(s.Body, "\n") + "\n"
}

func writeSection(dir string, s Section) error {
	path := filepath.Join(dir, s.Topic+".md")
	if err := os.WriteFile(path, []byte(s.Markdown()), 0o644); err != nil {
		return fmt.Errorf("writing section %s: %w", s.Topic, err)
	}
	return nil
}

// table is a markdown table with the columns in the order given.
func table(header []string, rows [][]string) string {
	var b strings.Builder
	line := func(cells []string) { b.WriteString("| " + strings.Join(cells, " | ") + " |\n") }
	line(header)
	sep := make([]string, len(header))
	for i := range sep {
		sep[i] = "---"
	}
	line(sep)
	for _, r := range rows {
		line(r)
	}
	return b.String()
}

// num is x to 3 significant digits, without an exponent; "n/a" when it is not a number.
func num(x float64) string {
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return "n/a"
	}
	if x == 0 {
		return "0"
	}
	digits := 3 - 1 - int(math.Floor(math.Log10(math.Abs(x))))
	scale := math.Pow(10, float64(digits))
	rounded := math.Round(x*scale) / scale
	return strconv.FormatFloat(rounded, 'f', max(digits, 0), 64)
}

// resultHeader and resultRow are the standard columns of an out-of-sample score.
var resultHeader = []string{"predictor", "n", "median miss", "bias", "in P15–P85"}

func resultRow(r Result) []string {
	return []string{r.Predictor, strconv.Itoa(r.N), "×" + num(r.Miss), num(r.Bias), percent(r.InRange)}
}

// resultTable is the standard table of out-of-sample scores, in the order given.
func resultTable(rs []Result) string {
	rows := make([][]string, len(rs))
	for i, r := range rs {
		rows[i] = resultRow(r)
	}
	return table(resultHeader, rows)
}

// verdict is the plain reading of a Compare interval of candidate over baseline.
func verdict(lo, hi float64) string {
	switch {
	case math.IsNaN(lo) || math.IsNaN(hi):
		return "too little data"
	case hi < 1:
		return "beats the baseline"
	case lo > 1:
		return "worse than the baseline"
	}
	return "no better than noise"
}

// compareLine says how a candidate did against a baseline, with the bootstrap interval.
func compareLine(candidate, baseline Result, seed uint64) string {
	ratio, lo, hi := Compare(candidate, baseline, seed)
	return fmt.Sprintf("%s ÷ %s median miss: %s (95%% interval %s to %s): %s.", candidate.Predictor, baseline.Predictor,
		num(ratio), num(lo), num(hi), verdict(lo, hi))
}

func percent(x float64) string {
	if math.IsNaN(x) {
		return "n/a"
	}
	return num(100*x) + "%"
}

// minPrivateLen is the shortest owner text the leak check looks for: shorter ones (a lab title,
// a word) would match ordinary report words.
const minPrivateLen = 16

// leaks are the work ids whose objective or title appears in the text. A generated section must
// hold numbers, work ids and fixed words only.
func leaks(ds Dataset, text string) []string {
	var out []string
	for _, c := range ds.Commissions {
		for _, private := range []string{c.Objective, c.Title} {
			if p := strings.TrimSpace(private); len(p) >= minPrivateLen && strings.Contains(text, p) {
				out = append(out, c.WorkID)
				break
			}
		}
	}
	return out
}
