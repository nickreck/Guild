package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nickreck/guild/internal/store"
)

// snapshot is an empty file standing in for a snapshot of a Guild database.
func snapshot(t *testing.T, path string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// isolate points HOME and GUILD_HOME at fresh folders, so nothing reads the real Guild home.
func isolate(t *testing.T) (home string) {
	t.Helper()
	home = t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GUILD_HOME", "")
	return home
}

func TestDBRefusesTheDefaultGuildHomesDatabase(t *testing.T) {
	home := isolate(t)
	live := snapshot(t, filepath.Join(home, ".guild", "guild.db"))
	if _, err := parseArgs([]string{"-db", live}); err == nil || !strings.Contains(err.Error(), "live Guild database") {
		t.Fatalf("the default home's database was accepted: %v", err)
	}
	link := filepath.Join(t.TempDir(), "snap.db")
	if err := os.Symlink(live, link); err != nil {
		t.Fatal(err)
	}
	if _, err := parseArgs([]string{"-db", link}); err == nil {
		t.Error("a link to the default home's database was accepted")
	}
	t.Chdir(filepath.Join(home, ".guild"))
	if _, err := parseArgs([]string{"-db", "guild.db"}); err == nil {
		t.Error("a relative path to the default home's database was accepted")
	}
}

func TestDBRefusesGuildHomesDatabase(t *testing.T) {
	isolate(t)
	guildHome := t.TempDir()
	t.Setenv("GUILD_HOME", guildHome)
	live := snapshot(t, filepath.Join(guildHome, "guild.db"))
	if _, err := parseArgs([]string{"-db", live}); err == nil {
		t.Fatal("$GUILD_HOME's database was accepted")
	}
}

func TestDBTakesASnapshotAndRefusesAMissingOne(t *testing.T) {
	isolate(t)
	snap := snapshot(t, filepath.Join(t.TempDir(), "guild.db"))
	c, err := parseArgs([]string{"-db", snap, "-study", "cost", "-seed", "9"})
	if err != nil || c.db != snap || c.study != "cost" || c.seed != 9 {
		t.Fatalf("config %+v, error %v", c, err)
	}
	if _, err := parseArgs([]string{"-db", filepath.Join(t.TempDir(), "missing.db")}); err == nil {
		t.Error("a missing snapshot was accepted (opening it would make an empty database)")
	}
	if _, err := parseArgs(nil); err == nil {
		t.Error("no -db was accepted")
	}
	if _, err := parseArgs([]string{"-db", snap, "-study", "weather"}); err == nil {
		t.Error("an unknown study was accepted")
	}
}

func TestEveryStubSaysItIsNotBuilt(t *testing.T) {
	for name, s := range map[string]study{"cost": runCost, "time": runTime, "rubric": runRubric, "sandbox": runSandbox} {
		if _, err := s(Dataset{}, Options{}); !errors.Is(err, errNotBuilt) {
			t.Errorf("%s: %v, want errNotBuilt", name, err)
		}
	}
}

// mockOpener opens the fixture store whatever the path, and records that it was closed.
func mockOpener(api store.API) (opener, *bool) {
	closed := new(bool)
	return func(string) (store.API, io.Closer, error) {
		return api, closerFunc(func() error { *closed = true; return nil }), nil
	}, closed
}

type closerFunc func() error

func (f closerFunc) Close() error { return f() }

func TestStudyAllReportsWhichStudiesAreNotBuilt(t *testing.T) {
	isolate(t)
	snap := snapshot(t, filepath.Join(t.TempDir(), "snap.db"))
	open, closed := mockOpener(fixtureMock(t, fixtureCosts, studied(), planning()))
	var out bytes.Buffer
	if err := run([]string{"-db", snap, "-study", "all"}, &out, open); err != nil {
		t.Fatal(err)
	}
	want := "1 commissions kept, 1 work items left out\nnot built: cost, rubric, sandbox, time\n"
	if out.String() != want || !*closed {
		t.Errorf("output %q (closed %v), want %q", out.String(), *closed, want)
	}
}

func TestDumpHoldsTheDatasetWithoutTheOwnersWords(t *testing.T) {
	isolate(t)
	dir := t.TempDir()
	snap := snapshot(t, filepath.Join(dir, "snap.db"))
	open, _ := mockOpener(fixtureMock(t, fixtureCosts, studied()))
	dumpPath := filepath.Join(dir, "ds.json")
	if err := run([]string{"-db", snap, "-study", "cost", "-dump", dumpPath}, io.Discard, open); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(dumpPath)
	if err != nil {
		t.Fatal(err)
	}
	fw := studied()
	if bytes.Contains(raw, []byte(fw.w.Objective)) || bytes.Contains(raw, []byte(fw.w.Title)) {
		t.Error("the dump holds the owner's objective or title")
	}
	var ds Dataset
	if err := json.Unmarshal(raw, &ds); err != nil {
		t.Fatal(err)
	}
	if len(ds.Commissions) != 1 || ds.Commissions[0].WallSec != 40*60 || ds.Commissions[0].Grades["p1"].Mean != 2.6 {
		t.Errorf("dumped %+v", ds.Commissions)
	}
}

func TestSectionsAreWrittenAndASectionWithTheOwnersWordsIsRefused(t *testing.T) {
	ds, err := load(fixtureMock(t, fixtureCosts, studied()))
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "sections")
	clean := map[string]study{"clean": func(Dataset, Options) ([]Section, error) {
		return []Section{{Topic: "clean", Title: "Clean", Body: "w-studied: 3 pieces\n\n"}}, nil
	}}
	if err := runStudies(ds, config{study: "clean", out: out}, clean, io.Discard); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(out, "clean.md"))
	if err != nil || string(got) != "# Clean\n\nw-studied: 3 pieces\n" {
		t.Errorf("wrote %q (%v)", got, err)
	}
	leaky := map[string]study{"leaky": func(d Dataset, _ Options) ([]Section, error) {
		return []Section{{Topic: "leaky", Title: "Leaky", Body: "about " + d.Commissions[0].Objective}}, nil
	}}
	leakOut := filepath.Join(t.TempDir(), "leaky")
	err = runStudies(ds, config{study: "leaky", out: leakOut}, leaky, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "w-studied") {
		t.Fatalf("a section with the objective was not refused: %v", err)
	}
	if _, err := os.Stat(leakOut); !os.IsNotExist(err) {
		t.Error("a refused run still wrote its output")
	}
	failing := map[string]study{"broken": func(Dataset, Options) ([]Section, error) { return nil, errBoom }}
	if err := runStudies(ds, config{study: "broken"}, failing, io.Discard); !errors.Is(err, errBoom) {
		t.Errorf("a failing study gave %v", err)
	}
}

func TestLeaksIgnoresShortTitles(t *testing.T) {
	ds := Dataset{Commissions: []Commission{{Title: "lab R1 #2", Objective: "an objective long enough to look for"}}}
	ds.Commissions[0].WorkID = "w1"
	if got := leaks(ds, "lab R1 #2: 3 runs"); len(got) != 0 {
		t.Errorf("a lab title counted as a leak: %v", got)
	}
	if got := leaks(ds, "x an objective long enough to look for y"); len(got) != 1 || got[0] != "w1" {
		t.Errorf("leaks %v, want w1", got)
	}
}

func TestNumKeepsThreeSignificantDigits(t *testing.T) {
	for x, want := range map[float64]string{12345: "12300", 1: "1.00", 0.0012345: "0.00123", -2.5: "-2.50", 0: "0", 999.6: "1000",
		math.NaN(): "n/a", math.Inf(1): "n/a"} {
		if got := num(x); got != want {
			t.Errorf("num(%v) = %q, want %q", x, got, want)
		}
	}
}

func TestResultTableAndVerdict(t *testing.T) {
	got := resultTable([]Result{{Predictor: "median", N: 3, Miss: 1.5, Bias: 0.9, InRange: 2.0 / 3}, {Predictor: "x", Miss: math.NaN(), Bias: math.NaN(), InRange: math.NaN()}})
	want := "| predictor | n | median miss | bias | in P15–P85 |\n| --- | --- | --- | --- | --- |\n" +
		"| median | 3 | ×1.50 | 0.900 | 66.7% |\n| x | 0 | ×n/a | n/a | n/a |\n"
	if got != want {
		t.Errorf("table\n%s\nwant\n%s", got, want)
	}
	for _, c := range []struct {
		lo, hi float64
		want   string
	}{{0.7, 0.95, "beats the baseline"}, {0.9, 1.1, "no better than noise"}, {1.05, 1.3, "worse than the baseline"}, {math.NaN(), 1, "too little data"}} {
		if got := verdict(c.lo, c.hi); got != c.want {
			t.Errorf("verdict(%v, %v) = %q, want %q", c.lo, c.hi, got, c.want)
		}
	}
	a := Result{Predictor: "a", Points: []Point{{WorkID: "x", Actual: 1, Pred: Forecast{P50: 1}}}}
	if got := compareLine(a, a, 1); got != "a ÷ a median miss: 1.00 (95% interval 1.00 to 1.00): no better than noise." {
		t.Errorf("compare line %q", got)
	}
}
