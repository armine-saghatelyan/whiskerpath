package guide

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"time"

	"whiskerpath/internal/plan"
	"whiskerpath/internal/profile"
)

// Outcome is the route to show: the guide's when it could be trusted,
// otherwise the plain deterministic one.
type Outcome struct {
	Plan      plan.Plan
	TrailName string
	Notes     map[string]string
	Napping   bool
	Reason    string
}

// Notice is the line shown when the guide is napping, or "".
func (o Outcome) Notice() string {
	if !o.Napping {
		return ""
	}
	return fmt.Sprintf("Guide is napping: using the plain route (%s)", o.Reason)
}

// Label is the purr note for step i, or a plain label when napping.
func (o Outcome) Label(i int) string {
	s := o.Plan.Steps[i]
	if n, ok := o.Notes[s.ID]; ok && !o.Napping {
		return n
	}
	return fmt.Sprintf("Step %d of %d: %s (%s)", i+1, len(o.Plan.Steps), s.Name, s.Why)
}

// Plain is the fallback outcome for base with the given reason.
func Plain(base plan.Plan, reason string) Outcome {
	return Outcome{Plan: base, Napping: true, Reason: reason}
}

// Run asks the guide about base and returns the outcome. It never fails:
// any error becomes a napping outcome with the plain route.
func Run(ctx context.Context, c Client, req Request) Outcome {
	s, err := c.Suggest(ctx, req)
	if err != nil {
		return Plain(req.Plan, Reason(err))
	}
	p, err := plan.Reorder(req.Plan, s.Order)
	if err != nil {
		return Plain(req.Plan, Reason(fmt.Errorf("%w: %w", ErrInvalid, err)))
	}
	return Outcome{Plan: p, TrailName: s.TrailName, Notes: s.Notes}
}

// Cache is the last guide answer, stored in data/guide.json so the map and
// path views can use it without calling the API again.
type Cache struct {
	At        time.Time         `json:"at"`
	Steps     []string          `json:"steps"`
	TrailName string            `json:"trail_name,omitempty"`
	Notes     map[string]string `json:"notes,omitempty"`
	Order     []string          `json:"order,omitempty"`
	Napping   bool              `json:"napping"`
	Reason    string            `json:"reason,omitempty"`
}

// NewCache records an outcome for the plain plan it was computed from.
func NewCache(base plan.Plan, o Outcome, now time.Time) Cache {
	c := Cache{At: now.UTC(), Steps: sortedIDs(base), Napping: o.Napping, Reason: o.Reason}
	if !o.Napping {
		c.TrailName, c.Notes, c.Order = o.TrailName, o.Notes, o.Plan.IDs()
	}
	return c
}

// Apply returns the outcome for base from the cache. The cached order is
// used only if it was made for the same set of steps and still passes
// validation; otherwise the plain route is used.
func (c *Cache) Apply(base plan.Plan) Outcome {
	switch {
	case c == nil:
		return Plain(base, "no guide run yet: try `whiskerpath guide`")
	case !slices.Equal(c.Steps, sortedIDs(base)):
		return Plain(base, "the path changed since the last guide run")
	case c.Napping:
		return Plain(base, c.Reason)
	}
	p, err := plan.Reorder(base, c.Order)
	if err != nil {
		return Plain(base, Reason(fmt.Errorf("%w: %w", ErrInvalid, err)))
	}
	return Outcome{Plan: p, TrailName: c.TrailName, Notes: c.Notes}
}

func sortedIDs(p plan.Plan) []string {
	ids := p.IDs()
	slices.Sort(ids)
	return ids
}

// LoadCache reads the cache, returning nil if there is none.
func LoadCache(path string) (*Cache, error) {
	var c Cache
	if err := profile.ReadJSON(path, &c); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("load guide cache: %w", err)
	}
	return &c, nil
}

// SaveCache writes the cache.
func SaveCache(path string, c Cache) error {
	if err := profile.WriteJSON(path, c); err != nil {
		return fmt.Errorf("save guide cache: %w", err)
	}
	return nil
}
