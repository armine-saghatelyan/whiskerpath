// Package plan orders missing skills into a learning path that respects
// prerequisites, estimates each step, and compares two paths.
package plan

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"whiskerpath/internal/graph"
	"whiskerpath/internal/profile"
	"whiskerpath/internal/tiers"
)

// Base hours for a step before the tier multiplier.
const (
	RootHours  = 40.0
	ChildHours = 20.0
)

// Step is one skill to learn. Its ID is the skill's ID from skills.json.
type Step struct {
	ID      string  `json:"id"`
	SkillID int     `json:"skill_id"`
	Name    string  `json:"name"`
	Prereq  string  `json:"prereq,omitempty"`
	Hours   float64 `json:"hours"`
	Why     string  `json:"why"`
}

// Plan is an ordered learning path.
type Plan struct {
	Steps []Step `json:"steps"`
}

// StepID returns the step ID for a skill ID.
func StepID(skillID int) string { return strconv.Itoa(skillID) }

// IDs returns the step IDs in order.
func (p Plan) IDs() []string {
	out := make([]string, len(p.Steps))
	for i, s := range p.Steps {
		out[i] = s.ID
	}
	return out
}

// Index returns the position of step id, or -1.
func (p Plan) Index(id string) int {
	for i, s := range p.Steps {
		if s.ID == id {
			return i
		}
	}
	return -1
}

// Step returns the step with the given ID.
func (p Plan) Step(id string) (Step, bool) {
	if i := p.Index(id); i >= 0 {
		return p.Steps[i], true
	}
	return Step{}, false
}

// TotalHours sums the step estimates.
func (p Plan) TotalHours() float64 {
	var t float64
	for _, s := range p.Steps {
		t += s.Hours
	}
	return t
}

// Estimator turns a skill into an hour estimate for one developer.
type Estimator struct {
	g     *graph.Graph
	tiers *tiers.Table
	// Home is the profile language used as the starting point for tiers,
	// or "" if the profile has none in the table.
	Home string
}

// NewEstimator picks the developer's home stack: the profile language in
// the tiers table with the most years, then the highest level, then name.
// t may be nil, in which case every step uses its base hours.
func NewEstimator(g *graph.Graph, t *tiers.Table, p *profile.Profile) Estimator {
	e := Estimator{g: g, tiers: t}
	if t == nil || p == nil {
		return e
	}
	var best *profile.Skill
	for i := range p.Skills {
		s := &p.Skills[i]
		if !t.IsHomeStack(s.Name) {
			continue
		}
		if best == nil || s.Years > best.Years ||
			(s.Years == best.Years && profile.LevelRank(s.Level) > profile.LevelRank(best.Level)) ||
			(s.Years == best.Years && s.Level == best.Level && s.Name < best.Name) {
			best = s
		}
	}
	if best != nil {
		e.Home = best.Name
	}
	return e
}

// Hours estimates skill id and explains the number.
func (e Estimator) Hours(id int) (float64, string) {
	base, why := RootHours, "foundation skill"
	if p, ok := e.g.Parent(id); ok {
		base, why = ChildHours, "builds on "+e.g.Name(p)
	}
	if e.tiers == nil || e.tiers.Labels(e.g.Name(id)) == nil {
		return base, why
	}
	tier := tiers.Unknown
	if e.Home != "" {
		tier = e.tiers.Tier(e.Home, e.g.Name(id))
	}
	if tier == tiers.Unknown {
		why += ", language not rated from your stack"
	} else {
		why += fmt.Sprintf(", %s from %s", tier, e.Home)
	}
	return math.Round(base * tier.Multiplier()), why
}

// Build orders the missing skills into a path. Each prerequisite chain is
// walked depth first, so a skill comes straight after the skills it builds
// on when possible; roots and siblings are taken in name order.
func Build(g *graph.Graph, missing []int, est Estimator) Plan {
	in := map[int]bool{}
	for _, id := range missing {
		if _, ok := g.Skill(id); ok {
			in[id] = true
		}
	}
	// A step's parent in the plan is its nearest ancestor that is also
	// missing; known skills between them are already satisfied.
	parentIn := func(id int) (int, bool) {
		for _, a := range g.Ancestors(id) {
			if in[a] {
				return a, true
			}
		}
		return 0, false
	}
	kids := map[int][]int{}
	var roots []int
	for id := range in {
		if p, ok := parentIn(id); ok {
			kids[p] = append(kids[p], id)
		} else {
			roots = append(roots, id)
		}
	}
	byName := func(ids []int) {
		sort.Slice(ids, func(i, j int) bool {
			a, b := strings.ToLower(g.Name(ids[i])), strings.ToLower(g.Name(ids[j]))
			if a != b {
				return a < b
			}
			return ids[i] < ids[j]
		})
	}
	byName(roots)
	var p Plan
	var walk func(id int)
	walk = func(id int) {
		hours, why := est.Hours(id)
		s := Step{ID: StepID(id), SkillID: id, Name: g.Name(id), Hours: hours, Why: why}
		if par, ok := parentIn(id); ok {
			s.Prereq = StepID(par)
		}
		p.Steps = append(p.Steps, s)
		byName(kids[id])
		for _, k := range kids[id] {
			walk(k)
		}
	}
	for _, r := range roots {
		walk(r)
	}
	return p
}

// Errors returned by Reorder.
var (
	ErrUnknownStep   = errors.New("unknown step")
	ErrDuplicateStep = errors.New("duplicate step")
	ErrMissingStep   = errors.New("missing step")
	ErrPrereqOrder   = errors.New("prerequisite out of order")
)

// Reorder returns p with its steps in the given order. The order must
// contain every step exactly once and put each step after its prerequisite.
func Reorder(p Plan, order []string) (Plan, error) {
	pos := map[string]int{}
	for i, id := range order {
		if _, ok := p.Step(id); !ok {
			return Plan{}, fmt.Errorf("%w: %q", ErrUnknownStep, id)
		}
		if _, dup := pos[id]; dup {
			return Plan{}, fmt.Errorf("%w: %q", ErrDuplicateStep, id)
		}
		pos[id] = i
	}
	out := Plan{Steps: make([]Step, len(order))}
	for _, s := range p.Steps {
		i, ok := pos[s.ID]
		if !ok {
			return Plan{}, fmt.Errorf("%w: %q (%s)", ErrMissingStep, s.ID, s.Name)
		}
		if s.Prereq != "" && pos[s.Prereq] > i {
			pre, _ := p.Step(s.Prereq)
			return Plan{}, fmt.Errorf("%w: %s comes before its prerequisite %s", ErrPrereqOrder, s.Name, pre.Name)
		}
		out.Steps[i] = s
	}
	return out, nil
}
