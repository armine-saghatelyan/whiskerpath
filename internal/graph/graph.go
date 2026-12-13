// Package graph loads the skill graph from skills.json and answers
// questions about prerequisites, depth and layout.
//
// Each skill has at most one prerequisite, its parent_id. A skill can only
// be learned after its parent, so the graph is a forest of trees.
package graph

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
)

// Skill is one node of the skill graph as stored in skills.json.
type Skill struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	ParentID *int   `json:"parent_id"`
}

// Graph is a validated, indexed skill graph.
type Graph struct {
	skills   []Skill
	byID     map[int]Skill
	byName   map[string]int
	children map[int][]int
}

// ErrUnknownSkill is returned when a name or ID is not in the graph.
var ErrUnknownSkill = errors.New("unknown skill")

// Load reads and validates a skills.json file.
func Load(path string) (*Graph, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read skill graph: %w", err)
	}
	var skills []Skill
	if err := json.Unmarshal(data, &skills); err != nil {
		return nil, fmt.Errorf("parse skill graph %s: %w", path, err)
	}
	g, err := New(skills)
	if err != nil {
		return nil, fmt.Errorf("skill graph %s: %w", path, err)
	}
	return g, nil
}

// New builds a graph from skills, rejecting duplicate IDs or names,
// unknown parents and prerequisite cycles.
func New(skills []Skill) (*Graph, error) {
	g := &Graph{
		skills:   make([]Skill, 0, len(skills)),
		byID:     make(map[int]Skill, len(skills)),
		byName:   make(map[string]int, len(skills)),
		children: make(map[int][]int),
	}
	for _, s := range skills {
		s.Name = strings.TrimSpace(s.Name)
		if s.Name == "" {
			return nil, fmt.Errorf("skill %d has no name", s.ID)
		}
		if _, dup := g.byID[s.ID]; dup {
			return nil, fmt.Errorf("duplicate skill id %d", s.ID)
		}
		key := normalize(s.Name)
		if other, dup := g.byName[key]; dup {
			return nil, fmt.Errorf("skills %d and %d share the name %q", other, s.ID, s.Name)
		}
		g.byID[s.ID] = s
		g.byName[key] = s.ID
		g.skills = append(g.skills, s)
	}
	for _, s := range g.skills {
		if s.ParentID == nil {
			continue
		}
		if _, ok := g.byID[*s.ParentID]; !ok {
			return nil, fmt.Errorf("skill %d (%s) has unknown prerequisite %d", s.ID, s.Name, *s.ParentID)
		}
		g.children[*s.ParentID] = append(g.children[*s.ParentID], s.ID)
	}
	for _, s := range g.skills {
		seen := map[int]bool{}
		for id, ok := s.ID, true; ok; id, ok = g.Parent(id) {
			if seen[id] {
				return nil, fmt.Errorf("prerequisite cycle through skill %d (%s)", s.ID, s.Name)
			}
			seen[id] = true
		}
	}
	sort.Slice(g.skills, func(i, j int) bool { return g.skills[i].ID < g.skills[j].ID })
	for id := range g.children {
		sort.Ints(g.children[id])
	}
	return g, nil
}

// Skills returns all skills ordered by ID.
func (g *Graph) Skills() []Skill {
	out := make([]Skill, len(g.skills))
	copy(out, g.skills)
	return out
}

// Skill returns the skill with the given ID.
func (g *Graph) Skill(id int) (Skill, bool) {
	s, ok := g.byID[id]
	return s, ok
}

// Name returns the name of skill id, or its number if it is unknown.
func (g *Graph) Name(id int) string {
	if s, ok := g.byID[id]; ok {
		return s.Name
	}
	return strconv.Itoa(id)
}

// Parent returns the prerequisite of skill id, if it has one.
func (g *Graph) Parent(id int) (int, bool) {
	s, ok := g.byID[id]
	if !ok || s.ParentID == nil {
		return 0, false
	}
	return *s.ParentID, true
}

// Children returns the skills that list id as their prerequisite.
func (g *Graph) Children(id int) []int {
	return append([]int(nil), g.children[id]...)
}

// Ancestors returns the prerequisite chain of id, nearest first.
func (g *Graph) Ancestors(id int) []int {
	var out []int
	for p, ok := g.Parent(id); ok; p, ok = g.Parent(p) {
		out = append(out, p)
	}
	return out
}

// Depth is the number of prerequisites above id; roots have depth 0.
func (g *Graph) Depth(id int) int {
	return len(g.Ancestors(id))
}

// Root returns the top of id's prerequisite chain.
func (g *Graph) Root(id int) int {
	if a := g.Ancestors(id); len(a) > 0 {
		return a[len(a)-1]
	}
	return id
}

// Lookup finds a skill by case-insensitive name or by numeric ID.
func (g *Graph) Lookup(nameOrID string) (Skill, error) {
	q := strings.TrimSpace(nameOrID)
	if id, ok := g.byName[normalize(q)]; ok {
		return g.byID[id], nil
	}
	if n, err := strconv.Atoi(q); err == nil {
		if s, ok := g.byID[n]; ok {
			return s, nil
		}
	}
	return Skill{}, fmt.Errorf("%w: %q", ErrUnknownSkill, nameOrID)
}

func normalize(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}
