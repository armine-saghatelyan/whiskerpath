package app

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"strings"
	"text/tabwriter"
	"time"

	"whiskerpath/internal/cat"
	"whiskerpath/internal/guide"
	"whiskerpath/internal/plan"
	"whiskerpath/internal/profile"
)

func (a *App) profile(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("%w: profile needs set or show", ErrUsage)
	}
	switch args[0] {
	case "set":
		return a.profileSet(args[1:])
	case "show":
		return a.profileShow()
	default:
		return fmt.Errorf("%w: unknown profile command %q", ErrUsage, args[0])
	}
}

func (a *App) profileSet(args []string) error {
	fs := newFlags(a, "profile set")
	name := fs.String("name", "", "your name or nickname")
	goal := fs.String("goal", "", "what you want to be able to do")
	var skills stringList
	fs.Var(&skills, "skill", `a known skill as "Name:level:years" (repeatable)`)
	if err := parseFlags(fs, args); err != nil {
		return ignoreHelp(err)
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("%w: unexpected argument %q", ErrUsage, fs.Arg(0))
	}
	p, err := profile.Load(a.profilePath())
	if errors.Is(err, profile.ErrNoProfile) {
		p, err = &profile.Profile{}, nil
	}
	if err != nil {
		return err
	}
	if *name != "" {
		p.Name = strings.TrimSpace(*name)
	}
	if *goal != "" {
		p.Goal = strings.TrimSpace(*goal)
	}
	g, err := a.graph()
	if err != nil {
		return err
	}
	for _, v := range skills {
		s, err := profile.ParseSkill(v)
		if err != nil {
			return fmt.Errorf("%w: %w", ErrUsage, err)
		}
		if gs, err := g.Lookup(s.Name); err == nil {
			s.Name = gs.Name // use the graph's spelling
		} else {
			fmt.Fprintf(a.Err, "note: %q is not in skills.json; kept, but it won't affect the gap\n", s.Name)
		}
		p.Upsert(s)
	}
	if err := profile.Save(a.profilePath(), p); err != nil {
		return err
	}
	fmt.Fprintf(a.Out, "Saved profile to %s.\n", a.profilePath())
	return a.profileShow()
}

func (a *App) profileShow() error {
	p, err := profile.Load(a.profilePath())
	if err != nil {
		return err
	}
	fmt.Fprintf(a.Out, "Name: %s\nGoal: %s\n", orDash(p.Name), orDash(p.Goal))
	if len(p.Skills) == 0 {
		fmt.Fprintln(a.Out, "Skills: none yet")
	} else {
		fmt.Fprintln(a.Out, "Skills:")
		tw := tabwriter.NewWriter(a.Out, 0, 0, 2, ' ', 0)
		for _, s := range p.Skills {
			fmt.Fprintf(tw, "  %s\t%s\t%g years\n", s.Name, s.Level, s.Years)
		}
		tw.Flush()
	}
	if len(p.Gap.Added)+len(p.Gap.Removed) > 0 {
		fmt.Fprintf(a.Out, "Gap adjustments: added [%s], removed [%s]\n",
			strings.Join(p.Gap.Added, ", "), strings.Join(p.Gap.Removed, ", "))
	}
	return nil
}

func (a *App) gap(args []string) error {
	fs := newFlags(a, "gap")
	var add, remove stringList
	fs.Var(&add, "add", "add a skill to the gap list (repeatable)")
	fs.Var(&remove, "remove", "remove a skill from the gap list (repeatable)")
	if err := parseFlags(fs, args); err != nil {
		return ignoreHelp(err)
	}
	if len(add)+len(remove) > 0 {
		if err := a.adjustGap(add, remove); err != nil {
			return err
		}
	}
	w, err := a.load()
	if err != nil {
		return err
	}
	g := w.Graph
	fmt.Fprintf(a.Out, "Goal: %s\n", orDash(w.Profile.Goal))
	names := make([]string, len(w.Gap.Targets))
	for i, id := range w.Gap.Targets {
		names[i] = g.Name(id)
	}
	if len(names) == 0 {
		fmt.Fprintln(a.Out, "No skills from skills.json found in the goal. Name some in --goal, or use gap --add SKILL.")
	} else {
		fmt.Fprintf(a.Out, "Target skills: %s\n", strings.Join(names, ", "))
	}
	if len(w.Gap.Missing) == 0 {
		fmt.Fprintln(a.Out, "Nothing missing. The cat approves.")
	} else {
		fmt.Fprintf(a.Out, "Missing skills (%d):\n", len(w.Gap.Missing))
		for _, s := range w.Base.Steps {
			line := fmt.Sprintf("  - %s (id %s)", s.Name, s.ID)
			if p, ok := g.Parent(s.SkillID); ok {
				line += ", needs " + g.Name(p)
			}
			fmt.Fprintln(a.Out, line)
		}
	}
	for _, n := range w.Gap.Notes {
		fmt.Fprintf(a.Out, "note: %s\n", n)
	}
	if w.Replanned {
		fmt.Fprintln(a.Out)
		a.printReplan(w)
	}
	return nil
}

func (a *App) adjustGap(add, remove []string) error {
	g, err := a.graph()
	if err != nil {
		return err
	}
	p, err := profile.Load(a.profilePath())
	if err != nil {
		return err
	}
	for _, n := range add {
		s, err := g.Lookup(n)
		if err != nil {
			return fmt.Errorf("gap --add: %w", err)
		}
		p.AddGap(s.Name)
		fmt.Fprintf(a.Out, "Added %s to the gap list.\n", s.Name)
	}
	for _, n := range remove {
		s, err := g.Lookup(n)
		if err != nil {
			return fmt.Errorf("gap --remove: %w", err)
		}
		p.RemoveGap(s.Name)
		fmt.Fprintf(a.Out, "Removed %s from the gap list.\n", s.Name)
	}
	return profile.Save(a.profilePath(), p)
}

func (a *App) path(args []string) error {
	fs := newFlags(a, "path")
	if err := parseFlags(fs, args); err != nil {
		return ignoreHelp(err)
	}
	w, err := a.load()
	if err != nil {
		return err
	}
	a.printReplan(w)
	a.printRoute(w, false)
	return nil
}

func (a *App) printRoute(w *World, withNotes bool) {
	r := w.Route
	if r.TrailName != "" {
		fmt.Fprintf(a.Out, "Trail: %s\n", r.TrailName)
	}
	if n := r.Notice(); n != "" && withNotes {
		fmt.Fprintf(a.Out, "%s\n", n)
	}
	if len(r.Plan.Steps) == 0 {
		fmt.Fprintln(a.Out, "The path is empty: nothing is missing for this goal.")
		return
	}
	tw := tabwriter.NewWriter(a.Out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "  #\tID\tStep\tEstimate\tDone\tWhy")
	for i, s := range r.Plan.Steps {
		done := ""
		if d, ok := w.State.CompletedAt(s.ID); ok {
			done = d.Local().Format("2006-01-02")
		}
		why := s.Why
		if withNotes {
			why = r.Label(i)
		}
		fmt.Fprintf(tw, "  %d\t%s\t%s\t%.0f h\t%s\t%s\n", i+1, s.ID, s.Name, s.Hours, done, why)
	}
	tw.Flush()
	fmt.Fprintf(a.Out, "Total: %s\n", hoursText(r.Plan.TotalHours()))
	if !withNotes && r.Napping {
		fmt.Fprintln(a.Out, "Order: plain route (run `whiskerpath guide` for purr notes).")
	}
}

func (a *App) progress(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("%w: progress needs done STEP_ID or status", ErrUsage)
	}
	switch args[0] {
	case "done":
		if len(args) != 2 {
			return fmt.Errorf("%w: progress done needs one STEP_ID", ErrUsage)
		}
		return a.progressDone(args[1])
	case "status":
		return a.progressStatus()
	default:
		return fmt.Errorf("%w: unknown progress command %q", ErrUsage, args[0])
	}
}

func (a *App) progressDone(arg string) error {
	w, err := a.load()
	if err != nil {
		return err
	}
	a.printReplan(w)
	id, err := w.resolveStep(arg)
	if err != nil {
		return err
	}
	now := a.Now()
	st, err := w.State.MarkDone(w.Route.Plan, id, now)
	if err != nil {
		return err
	}
	if err := w.Save(); err != nil {
		return err
	}
	fmt.Fprintf(a.Out, "Marked %s (step %s) done on %s. The cat curls up on it.\n", st.Name, st.ID, now.Format("2006-01-02"))
	a.printNext(w)
	return nil
}

func (a *App) printNext(w *World) {
	next, ok := w.State.Next(w.Route.Plan)
	if !ok {
		fmt.Fprintln(a.Out, "Every step is done. The sunny window is yours.")
		return
	}
	i := w.Route.Plan.Index(next.ID)
	fmt.Fprintf(a.Out, "Next: %s (step %s, %.0f h). %s\n", next.Name, next.ID, next.Hours, w.Route.Label(i))
}

func (a *App) progressStatus() error {
	w, err := a.load()
	if err != nil {
		return err
	}
	a.printReplan(w)
	p := w.Route.Plan
	var doneHours, leftHours float64
	done := 0
	for _, s := range p.Steps {
		if w.State.Done(s.ID) {
			done++
			doneHours += s.Hours
		} else {
			leftHours += s.Hours
		}
	}
	fmt.Fprintf(a.Out, "Progress: %d of %d steps done (%.0f h done, %.0f h left).\n", done, len(p.Steps), doneHours, leftHours)
	for _, s := range p.Steps {
		if d, ok := w.State.CompletedAt(s.ID); ok {
			fmt.Fprintf(a.Out, "  [x] %s (step %s) on %s\n", s.Name, s.ID, d.Local().Format("2006-01-02"))
		}
	}
	a.printNext(w)
	last, has := w.State.LastDate()
	mood := cat.MoodAt(last, has, a.Now())
	switch {
	case !has:
		fmt.Fprintln(a.Out, "The cat is waiting at the start of the trail.")
	case mood.Sleeping:
		days := int(a.Now().Sub(last) / (24 * time.Hour))
		fmt.Fprintf(a.Out, "The cat fell asleep: z z z (last step %d days ago). Its paw prints are fading.\n", days)
	default:
		fmt.Fprintln(a.Out, "The cat is awake and purring.")
	}
	return nil
}

func (a *App) guide(ctx context.Context, args []string) error {
	fs := newFlags(a, "guide")
	if err := parseFlags(fs, args); err != nil {
		return ignoreHelp(err)
	}
	w, err := a.load()
	if err != nil {
		return err
	}
	if len(w.Base.Steps) == 0 {
		fmt.Fprintln(a.Out, "The path is empty, so there is nothing for the guide to do.")
		return nil
	}
	out := guide.Run(ctx, a.NewGuide(), guide.Request{Goal: w.Profile.Goal, Known: w.knownNames(), Plan: w.Base})
	cache := guide.NewCache(w.Base, out, a.Now())
	if err := guide.SaveCache(a.guidePath(), cache); err != nil {
		return err
	}
	w.Cache = &cache
	if err := a.sync(w); err != nil {
		return err
	}
	if out.Napping {
		fmt.Fprintf(a.Out, "\n  ( -.- )  %s\n\n", out.Notice())
	} else {
		fmt.Fprintln(a.Out, "The guide stretched, yawned and drew you a trail.")
	}
	a.printReplan(w)
	a.printRoute(w, true)
	return nil
}

func (a *App) mapView(ctx context.Context, args []string) error {
	fs := newFlags(a, "map")
	plain := fs.Bool("plain", false, "plain ASCII, no colour")
	if err := parseFlags(fs, args); err != nil {
		return ignoreHelp(err)
	}
	w, err := a.load()
	if err != nil {
		return err
	}
	if a.RunMap == nil {
		return errors.New("map view is not available")
	}
	return a.RunMap(ctx, w, *plain)
}

// MarkDone marks step id done and saves, for the map view.
func (w *World) MarkDone(id string) (plan.Step, error) {
	st, err := w.State.MarkDone(w.Route.Plan, id, w.Now())
	if err != nil {
		return st, err
	}
	return st, w.Save()
}

func ignoreHelp(err error) error {
	if errors.Is(err, flag.ErrHelp) {
		return nil
	}
	return err
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
