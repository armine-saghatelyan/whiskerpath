// Package progress records completed steps and the last planned path in
// data/progress.json, and re-plans when the path changes.
package progress

import (
	"errors"
	"fmt"
	"os"
	"time"

	"whiskerpath/internal/plan"
	"whiskerpath/internal/profile"
)

// Completion is one finished step.
type Completion struct {
	StepID string    `json:"step_id"`
	Name   string    `json:"name"`
	Date   time.Time `json:"date"`
}

// Replan records the most recent change to the path.
type Replan struct {
	At   time.Time `json:"at"`
	Diff plan.Diff `json:"diff"`
	// ShownOnMap is set once the map has flagged the moved spots.
	ShownOnMap bool `json:"shown_on_map"`
}

// State is the stored progress.
type State struct {
	Plan        []string     `json:"plan"`
	Completions []Completion `json:"completions"`
	LastReplan  *Replan      `json:"last_replan,omitempty"`
}

// Errors returned by MarkDone.
var (
	ErrNotInPath   = errors.New("not a step in the current path")
	ErrAlreadyDone = errors.New("already done")
	ErrPrereqFirst = errors.New("prerequisite not done yet")
)

// Load reads progress from path. A missing file is an empty state.
func Load(path string) (*State, error) {
	var s State
	if err := profile.ReadJSON(path, &s); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &State{}, nil
		}
		return nil, fmt.Errorf("load progress: %w", err)
	}
	return &s, nil
}

// Save writes progress to path.
func Save(path string, s *State) error {
	if err := profile.WriteJSON(path, s); err != nil {
		return fmt.Errorf("save progress: %w", err)
	}
	return nil
}

// Sync compares the current path with the stored one. If they differ it
// stores the new path and the diff, and returns the diff with true.
// Completions are kept even for dropped steps, so a step that comes back
// is still done.
func (s *State) Sync(cur []string, now time.Time) (plan.Diff, bool) {
	d := plan.Compare(s.Plan, cur)
	if !d.Changed() && len(s.Plan) == len(cur) {
		return d, false
	}
	s.Plan = append([]string(nil), cur...)
	s.LastReplan = &Replan{At: now, Diff: d}
	return d, true
}

// Done reports whether step id has been completed.
func (s *State) Done(id string) bool {
	_, ok := s.completion(id)
	return ok
}

// CompletedAt returns when step id was completed.
func (s *State) CompletedAt(id string) (time.Time, bool) {
	c, ok := s.completion(id)
	return c.Date, ok
}

func (s *State) completion(id string) (Completion, bool) {
	for _, c := range s.Completions {
		if c.StepID == id {
			return c, true
		}
	}
	return Completion{}, false
}

// MarkDone records step id as completed at now. The step must be in p,
// not done yet, and its prerequisite step (if any) must be done.
func (s *State) MarkDone(p plan.Plan, id string, now time.Time) (plan.Step, error) {
	st, ok := p.Step(id)
	if !ok {
		return plan.Step{}, fmt.Errorf("step %q: %w", id, ErrNotInPath)
	}
	if s.Done(id) {
		return st, fmt.Errorf("%s: %w", st.Name, ErrAlreadyDone)
	}
	if st.Prereq != "" && !s.Done(st.Prereq) {
		pre, _ := p.Step(st.Prereq)
		return st, fmt.Errorf("%s needs %s (step %s) first: %w", st.Name, pre.Name, pre.ID, ErrPrereqFirst)
	}
	s.Completions = append(s.Completions, Completion{StepID: id, Name: st.Name, Date: now.UTC()})
	return st, nil
}

// Next returns the first step in p that is not done.
func (s *State) Next(p plan.Plan) (plan.Step, bool) {
	for _, st := range p.Steps {
		if !s.Done(st.ID) {
			return st, true
		}
	}
	return plan.Step{}, false
}

// Last returns the most recently completed step that is in p. Ties on
// date go to the step later in the path.
func (s *State) Last(p plan.Plan) (Completion, bool) {
	var best Completion
	found := false
	for _, c := range s.Completions {
		i := p.Index(c.StepID)
		if i < 0 {
			continue
		}
		if !found || c.Date.After(best.Date) || (c.Date.Equal(best.Date) && i > p.Index(best.StepID)) {
			best, found = c, true
		}
	}
	return best, found
}

// LastDate returns the date of the latest completion of any step, which
// is what decides whether the cat is asleep.
func (s *State) LastDate() (time.Time, bool) {
	var last time.Time
	for _, c := range s.Completions {
		if c.Date.After(last) {
			last = c.Date
		}
	}
	return last, !last.IsZero()
}
