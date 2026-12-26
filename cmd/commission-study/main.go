// Command commission-study is an offline study of how well a whole commission's cost and time
// can be predicted, run on a snapshot of a Guild database. It is a research tool and is not
// shipped. Every score is out of sample (leave one commission out, any choice nested inside).
//
//	sqlite3 -readonly ~/.guild/guild.db ".backup '$TMPDIR/guild-snap.db'"
//	go run ./cmd/commission-study -db $TMPDIR/guild-snap.db -study all -out docs/commission-study
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nickreck/guild/internal/paths"
	"github.com/nickreck/guild/internal/store"
)

// Options are the settings every study gets.
type Options struct {
	// Seed seeds every bootstrap, so a rerun gives the same numbers.
	Seed uint64
}

// study builds the sections of one topic from the dataset.
type study func(Dataset, Options) ([]Section, error)

// errNotBuilt is what a study returns until its piece of the work replaces its stub.
var errNotBuilt = errors.New("not built yet")

// studies are the topics -study can name, besides "all".
var studies = map[string]study{
	"cost":    runCost,
	"time":    runTime,
	"rubric":  runRubric,
	"sandbox": runSandbox,
}

// opener opens the store at a path; the closer releases it.
type opener func(path string) (store.API, io.Closer, error)

func openStore(path string) (store.API, io.Closer, error) {
	st, err := store.Open(path)
	if err != nil {
		return nil, nil, err
	}
	return st, st, nil
}

func main() {
	if err := run(os.Args[1:], os.Stdout, openStore); err != nil {
		fmt.Fprintln(os.Stderr, "commission-study:", err)
		os.Exit(1)
	}
}

// config is what the command line asked for.
type config struct {
	db, study, out, dump string
	seed                 uint64
}

func parseArgs(args []string) (config, error) {
	var c config
	fs := flag.NewFlagSet("commission-study", flag.ContinueOnError)
	fs.StringVar(&c.db, "db", "", "a snapshot of a Guild database (never the live one)")
	fs.StringVar(&c.study, "study", "all", "cost, time, rubric, sandbox or all")
	fs.StringVar(&c.out, "out", "", "the folder the sections are written to (none when empty)")
	fs.StringVar(&c.dump, "dump", "", "a file to write the joined dataset to, as JSON")
	fs.Uint64Var(&c.seed, "seed", 1, "the bootstrap seed")
	if err := fs.Parse(args); err != nil {
		return c, err
	}
	if c.db == "" {
		return c, errors.New("-db is required")
	}
	if _, ok := studies[c.study]; !ok && c.study != "all" {
		return c, fmt.Errorf("unknown study %q (cost, time, rubric, sandbox or all)", c.study)
	}
	return c, refuseLiveDB(c.db)
}

// refuseLiveDB refuses the database of the default Guild home and of $GUILD_HOME: opening one
// migrates it, under a daemon that may be running. Only a snapshot may be studied.
func refuseLiveDB(path string) error {
	if _, err := os.Stat(path); err != nil {
		return fmt.Errorf("the snapshot: %w", err)
	}
	live := []string{paths.DB()}
	if home, err := os.UserHomeDir(); err == nil {
		live = append(live, filepath.Join(home, ".guild", "guild.db"))
	}
	got := resolved(path)
	for _, l := range live {
		if got == resolved(l) {
			return fmt.Errorf("%s is a live Guild database; study a snapshot (sqlite3 -readonly DB \".backup SNAP\")", path)
		}
	}
	return nil
}

// resolved is the absolute path with symbolic links followed as far as they exist.
func resolved(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		return filepath.Clean(path)
	}
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		return real
	}
	if dir, err := filepath.EvalSymlinks(filepath.Dir(abs)); err == nil {
		return filepath.Join(dir, filepath.Base(abs))
	}
	return abs
}

func run(args []string, stdout io.Writer, open opener) error {
	c, err := parseArgs(args)
	if err != nil {
		return err
	}
	api, closer, err := open(c.db)
	if err != nil {
		return fmt.Errorf("opening the snapshot: %w", err)
	}
	defer func() {
		if err := closer.Close(); err != nil {
			slog.Warn("closing the snapshot", "error", err)
		}
	}()
	ds, err := load(api)
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "%d commissions kept, %d work items left out\n", len(ds.Commissions), len(ds.Left))
	if c.dump != "" {
		if err := dump(ds, c.dump); err != nil {
			return err
		}
	}
	return runStudies(ds, c, studies, stdout)
}

func dump(ds Dataset, path string) error {
	raw, err := json.MarshalIndent(ds, "", "  ")
	if err != nil {
		return fmt.Errorf("encoding the dataset: %w", err)
	}
	if err := os.WriteFile(path, append(raw, '\n'), 0o600); err != nil {
		return fmt.Errorf("writing the dataset: %w", err)
	}
	return nil
}

// runStudies runs the chosen studies in name order, checks no section holds the owner's words,
// and writes them. Studies not built yet are reported, not failed.
func runStudies(ds Dataset, c config, known map[string]study, stdout io.Writer) error {
	names := []string{c.study}
	if c.study == "all" {
		names = slices.Sorted(maps.Keys(known))
	}
	var notBuilt []string
	var sections []Section
	for _, name := range names {
		got, err := known[name](ds, Options{Seed: c.seed})
		if errors.Is(err, errNotBuilt) {
			notBuilt = append(notBuilt, name)
			continue
		}
		if err != nil {
			return fmt.Errorf("study %s: %w", name, err)
		}
		sections = append(sections, got...)
	}
	if len(notBuilt) > 0 {
		fmt.Fprintf(stdout, "not built: %s\n", strings.Join(notBuilt, ", "))
	}
	for _, s := range sections {
		if ids := leaks(ds, s.Markdown()); len(ids) > 0 {
			return fmt.Errorf("section %s holds the objective or title of %s", s.Topic, strings.Join(ids, ", "))
		}
	}
	if c.out == "" {
		return nil
	}
	if err := os.MkdirAll(c.out, 0o755); err != nil {
		return fmt.Errorf("making the output folder: %w", err)
	}
	for _, s := range sections {
		if err := writeSection(c.out, s); err != nil {
			return err
		}
	}
	return nil
}
