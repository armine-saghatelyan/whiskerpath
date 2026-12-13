package graph

import (
	"errors"
	"path/filepath"
	"reflect"
	"testing"
)

func ptr(i int) *int { return &i }

// sample is a small graph: JavaScript -> Node.js -> Next.js, plus SQL.
func sample(t *testing.T) *Graph {
	t.Helper()
	g, err := New([]Skill{
		{ID: 7, Name: "JavaScript"},
		{ID: 33, Name: "Node.js", ParentID: ptr(7)},
		{ID: 113, Name: "Next.js", ParentID: ptr(33)},
		{ID: 49, Name: "Express.js", ParentID: ptr(33)},
		{ID: 92, Name: "SQL"},
		{ID: 14, Name: "PostgreSQL", ParentID: ptr(92)},
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return g
}

func TestNewRejectsBadGraphs(t *testing.T) {
	tests := []struct {
		name   string
		skills []Skill
	}{
		{"duplicate id", []Skill{{ID: 1, Name: "A"}, {ID: 1, Name: "B"}}},
		{"duplicate name", []Skill{{ID: 1, Name: "Go"}, {ID: 2, Name: "go"}}},
		{"unknown parent", []Skill{{ID: 1, Name: "A", ParentID: ptr(9)}}},
		{"cycle", []Skill{{ID: 1, Name: "A", ParentID: ptr(2)}, {ID: 2, Name: "B", ParentID: ptr(1)}}},
		{"empty name", []Skill{{ID: 1, Name: " "}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := New(tt.skills); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}

func TestAncestorsAndDepth(t *testing.T) {
	g := sample(t)
	tests := []struct {
		id        int
		ancestors []int
		root      int
	}{
		{7, nil, 7},
		{33, []int{7}, 7},
		{113, []int{33, 7}, 7},
		{14, []int{92}, 92},
	}
	for _, tt := range tests {
		if got := g.Ancestors(tt.id); !reflect.DeepEqual(got, tt.ancestors) {
			t.Errorf("Ancestors(%d) = %v, want %v", tt.id, got, tt.ancestors)
		}
		if got := g.Depth(tt.id); got != len(tt.ancestors) {
			t.Errorf("Depth(%d) = %d, want %d", tt.id, got, len(tt.ancestors))
		}
		if got := g.Root(tt.id); got != tt.root {
			t.Errorf("Root(%d) = %d, want %d", tt.id, got, tt.root)
		}
	}
}

func TestLookup(t *testing.T) {
	g := sample(t)
	tests := []struct {
		query  string
		wantID int
		err    error
	}{
		{"node.js", 33, nil},
		{"  PostgreSQL ", 14, nil},
		{"113", 113, nil},
		{"Rust", 0, ErrUnknownSkill},
	}
	for _, tt := range tests {
		s, err := g.Lookup(tt.query)
		if !errors.Is(err, tt.err) {
			t.Errorf("Lookup(%q) error = %v, want %v", tt.query, err, tt.err)
			continue
		}
		if err == nil && s.ID != tt.wantID {
			t.Errorf("Lookup(%q) = %d, want %d", tt.query, s.ID, tt.wantID)
		}
	}
}

func TestLayoutIsDeterministicAndByDepth(t *testing.T) {
	g := sample(t)
	a := g.Layout([]int{113, 14, 7, 33, 92, 49})
	b := g.Layout([]int{49, 92, 33, 7, 14, 113})
	if !reflect.DeepEqual(a, b) {
		t.Fatalf("layout depends on input order:\n%v\n%v", a, b)
	}
	if a.Rows != 3 || a.Cols != 2 {
		t.Fatalf("Rows, Cols = %d, %d; want 3, 2", a.Rows, a.Cols)
	}
	for id, p := range a.Pos {
		if p.Row != g.Depth(id) {
			t.Errorf("skill %d on row %d, want depth %d", id, p.Row, g.Depth(id))
		}
	}
	// Express.js sorts before Next.js under Node.js, and the lone depth-2
	// row is spread across both columns.
	if a.Pos[49].Col >= a.Pos[113].Col {
		t.Errorf("Express.js col %v should be left of Next.js col %v", a.Pos[49].Col, a.Pos[113].Col)
	}
}

func TestLoadRealSkillsFile(t *testing.T) {
	g, err := Load(filepath.Join("..", "..", "skills.json"))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(g.Skills()) == 0 {
		t.Fatal("no skills loaded")
	}
	if _, err := g.Lookup("Kubernetes"); err != nil {
		t.Fatalf("Kubernetes missing: %v", err)
	}
}
