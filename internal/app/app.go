// Package app wires the Whiskerpath subcommands to the internal packages.
package app

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"whiskerpath/internal/gap"
	"whiskerpath/internal/graph"
	"whiskerpath/internal/guide"
	"whiskerpath/internal/plan"
	"whiskerpath/internal/profile"
	"whiskerpath/internal/progress"
	"whiskerpath/internal/tiers"
)

// ErrUsage marks a command-line mistake; main exits with status 2.
var ErrUsage = errors.New("usage error")

// App holds the settings shared by every subcommand.
type App struct {
	Out, Err   io.Writer
	DataDir    string
	SkillsPath string
	TiersPath  string
	Now        func() time.Time
	// NewGuide returns the API client; tests replace it.
	NewGuide func() guide.Client
	// RunMap starts the interactive map; tests replace it.
	RunMap func(ctx context.Context, w *World, plain bool) error
}

// New returns an App with default paths, writing to stdout and stderr.
func New() *App {
	return &App{
		Out:        os.Stdout,
		Err:        os.Stderr,
		DataDir:    "data",
		SkillsPath: "skills.json",
		TiersPath:  "STACK_TIERS.md",
		Now:        time.Now,
		NewGuide:   guide.NewFromEnv,
	}
}

const usage = `Whiskerpath: your learning path as a trail map, with a cat.

Usage:
  whiskerpath [-data DIR] [-skills FILE] [-tiers FILE] <command> [flags]

Commands:
  profile set --name N --goal "G" --skill "Name:level:years" ...
  profile show
  gap [--add SKILL] [--remove SKILL]
  path
  progress done STEP_ID
  progress status
  map [--plain]
  guide

Levels: beginner, intermediate, advanced, expert.
STEP_ID is the skill's id from skills.json (the skill name also works).
`

// Run parses args (without the program name) and runs a subcommand.
func (a *App) Run(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("whiskerpath", flag.ContinueOnError)
	fs.SetOutput(a.Err)
	fs.Usage = func() { fmt.Fprint(a.Err, usage) }
	fs.StringVar(&a.DataDir, "data", a.DataDir, "directory for profile.json, progress.json and guide.json")
	fs.StringVar(&a.SkillsPath, "skills", a.SkillsPath, "path to skills.json")
	fs.StringVar(&a.TiersPath, "tiers", a.TiersPath, "path to STACK_TIERS.md")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return fmt.Errorf("%w: %w", ErrUsage, err)
	}
	rest := fs.Args()
	if len(rest) == 0 {
		fs.Usage()
		return fmt.Errorf("%w: no command given", ErrUsage)
	}
	cmd, rest := rest[0], rest[1:]
	switch cmd {
	case "profile":
		return a.profile(rest)
	case "gap":
		return a.gap(rest)
	case "path":
		return a.path(rest)
	case "progress":
		return a.progress(rest)
	case "map":
		return a.mapView(ctx, rest)
	case "guide":
		return a.guide(ctx, rest)
	case "help", "-h", "--help":
		fmt.Fprint(a.Out, usage)
		return nil
	default:
		fs.Usage()
		return fmt.Errorf("%w: unknown command %q", ErrUsage, cmd)
	}
}

func (a *App) profilePath() string  { return filepath.Join(a.DataDir, "profile.json") }
func (a *App) progressPath() string { return filepath.Join(a.DataDir, "progress.json") }
func (a *App) guidePath() string    { return filepath.Join(a.DataDir, "guide.json") }

// World is everything a command needs, loaded from disk.
type World struct {
	Graph   *graph.Graph
	Tiers   *tiers.Table
	Profile *profile.Profile
	Gap     gap.Result
	Est     plan.Estimator
	// Base is the plain, deterministic path.
	Base  plan.Plan
	State *progress.State
	Cache *guide.Cache
	// Route is the path to follow: the cached guide order if it is still
	// valid for Base, otherwise Base.
	Route guide.Outcome
	// Replanned is set when loading changed the stored path.
	Replanned bool
	Diff      plan.Diff
	// Save persists progress (used by the map when marking steps done).
	Save func() error
	Now  func() time.Time
}

func (a *App) graph() (*graph.Graph, error) {
	g, err := graph.Load(a.SkillsPath)
	if err != nil {
		return nil, fmt.Errorf("%w (run whiskerpath from the folder with skills.json, or pass -skills)", err)
	}
	return g, nil
}

// load reads every file, rebuilds the path and re-plans if it changed.
func (a *App) load() (*World, error) {
	g, err := a.graph()
	if err != nil {
		return nil, err
	}
	w := &World{Graph: g, Now: a.Now}
	if w.Tiers, err = tiers.Load(a.TiersPath); err != nil {
		fmt.Fprintf(a.Err, "note: %v; estimates use base hours only\n", err)
		w.Tiers = nil
	}
	if w.Profile, err = profile.Load(a.profilePath()); err != nil {
		return nil, err
	}
	w.Gap = gap.Analyze(g, w.Profile)
	w.Est = plan.NewEstimator(g, w.Tiers, w.Profile)
	w.Base = plan.Build(g, w.Gap.Missing, w.Est)
	if w.State, err = progress.Load(a.progressPath()); err != nil {
		return nil, err
	}
	if w.Cache, err = guide.LoadCache(a.guidePath()); err != nil {
		return nil, err
	}
	w.Save = func() error { return progress.Save(a.progressPath(), w.State) }
	if err := a.sync(w); err != nil {
		return nil, err
	}
	return w, nil
}

// sync applies the guide cache and records a re-plan if the route changed.
func (a *App) sync(w *World) error {
	w.Route = w.Cache.Apply(w.Base)
	w.Diff, w.Replanned = w.State.Sync(w.Route.Plan.IDs(), a.Now())
	if !w.Replanned {
		return nil
	}
	return w.Save()
}

// stepName names a step, even one no longer in the path.
func (w *World) stepName(id string) string {
	if s, ok := w.Route.Plan.Step(id); ok {
		return s.Name
	}
	if s, err := w.Graph.Lookup(id); err == nil {
		return s.Name
	}
	return id
}

// knownNames lists the profile's skills.
func (w *World) knownNames() []string {
	out := make([]string, 0, len(w.Profile.Skills))
	for _, s := range w.Profile.Skills {
		out = append(out, s.Name)
	}
	return out
}

// resolveStep turns a STEP_ID or skill name into a step ID.
func (w *World) resolveStep(arg string) (string, error) {
	if _, ok := w.Route.Plan.Step(arg); ok {
		return arg, nil
	}
	s, err := w.Graph.Lookup(arg)
	if err != nil {
		return "", fmt.Errorf("%w; see `whiskerpath path` for step ids", err)
	}
	return plan.StepID(s.ID), nil
}

func (a *App) printReplan(w *World) {
	if !w.Replanned {
		return
	}
	d := w.Diff
	if len(d.Kept)+len(d.Reordered)+len(d.Dropped) == 0 {
		if len(d.Added) > 0 {
			fmt.Fprintf(a.Out, "Planned %d new steps.\n\n", len(d.Added))
		}
		return
	}
	fmt.Fprintln(a.Out, "Re-planned the path:")
	for _, part := range []struct {
		label string
		ids   []string
	}{{"kept", d.Kept}, {"dropped", d.Dropped}, {"added", d.Added}, {"reordered", d.Reordered}} {
		names := make([]string, len(part.ids))
		for i, id := range part.ids {
			names[i] = w.stepName(id)
		}
		list := "none"
		if len(names) > 0 {
			list = strings.Join(names, ", ")
		}
		fmt.Fprintf(a.Out, "  %-9s %d: %s\n", part.label, len(names), list)
	}
	fmt.Fprintln(a.Out)
}

func hoursText(h float64) string {
	weeks := h / 10
	return fmt.Sprintf("%.0f h (about %.1f weeks at 10 h/week)", h, weeks)
}

// stringList is a repeatable string flag.
type stringList []string

func (s *stringList) String() string     { return strings.Join(*s, ", ") }
func (s *stringList) Set(v string) error { *s = append(*s, v); return nil }

func newFlags(a *App, name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(a.Err)
	return fs
}

func parseFlags(fs *flag.FlagSet, args []string) error {
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return err
		}
		return fmt.Errorf("%w: %w", ErrUsage, err)
	}
	return nil
}
