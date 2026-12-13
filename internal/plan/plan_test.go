package plan

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"whiskerpath/internal/graph"
	"whiskerpath/internal/profile"
	"whiskerpath/internal/tiers"
)

func ptr(i int) *int { return &i }

func testGraph(t *testing.T) *graph.Graph {
	t.Helper()
	g, err := graph.New([]graph.Skill{
		{ID: 7, Name: "JavaScript"},
		{ID: 33, Name: "Node.js", ParentID: ptr(7)},
		{ID: 113, Name: "Next.js", ParentID: ptr(33)},
		{ID: 49, Name: "Express.js", ParentID: ptr(33)},
		{ID: 177, Name: "DevOps"},
		{ID: 88, Name: "Kubernetes", ParentID: ptr(177)},
		{ID: 52, Name: "Golang"},
		{ID: 75, Name: "Python"},
	})
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func testTiers(t *testing.T) *tiers.Table {
	t.Helper()
	tb, err := tiers.Parse(strings.NewReader(`| Home stack | Close | Medium | Far |
|---|---|---|---|
| Python | TypeScript (Node.js), PHP | Go, Kotlin, Java | Rust, Elixir |
`))
	if err != nil {
		t.Fatal(err)
	}
	return tb
}

func TestBuildRespectsPrerequisites(t *testing.T) {
	g := testGraph(t)
	tests := []struct {
		name    string
		missing []int
		want    []string
	}{
		{"chains walked depth first", []int{113, 88, 7, 33, 177, 49}, []string{"177", "88", "7", "33", "49", "113"}},
		{"known middle skill skipped", []int{7, 113}, []string{"7", "113"}},
		{"single root", []int{52}, []string{"52"}},
		{"empty", nil, []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := Build(g, tt.missing, NewEstimator(g, nil, nil))
			got := p.IDs()
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("order = %v, want %v", got, tt.want)
			}
			for i, s := range p.Steps {
				if s.Prereq != "" && p.Index(s.Prereq) > i {
					t.Errorf("%s before its prerequisite %s", s.Name, s.Prereq)
				}
			}
		})
	}
}

func TestBuildIsDeterministic(t *testing.T) {
	g := testGraph(t)
	est := NewEstimator(g, nil, nil)
	a := Build(g, []int{113, 88, 7, 33, 177, 49}, est)
	b := Build(g, []int{49, 177, 33, 7, 88, 113}, est)
	if !reflect.DeepEqual(a, b) {
		t.Fatalf("plans differ:\n%v\n%v", a, b)
	}
}

func TestEstimates(t *testing.T) {
	g := testGraph(t)
	p := &profile.Profile{Skills: []profile.Skill{
		{Name: "Python", Level: "advanced", Years: 5},
		{Name: "Docker", Level: "expert", Years: 9}, // not a language
	}}
	est := NewEstimator(g, testTiers(t), p)
	if est.Home != "Python" {
		t.Fatalf("Home = %q, want Python", est.Home)
	}
	tests := []struct {
		id   int
		want float64
	}{
		{52, 60},  // Go: root 40h, medium x1.5
		{7, 50},   // JavaScript: not rated from Python, x1.25
		{33, 20},  // Node.js: child 20h, close x1
		{177, 40}, // DevOps: not a language
		{88, 20},  // Kubernetes: child
	}
	for _, tt := range tests {
		if got, why := est.Hours(tt.id); got != tt.want {
			t.Errorf("Hours(%s) = %v (%s), want %v", g.Name(tt.id), got, why, tt.want)
		}
	}
	plan := Build(g, []int{52, 177, 88}, est)
	if got := plan.TotalHours(); got != 120 {
		t.Errorf("TotalHours = %v, want 120", got)
	}
}

func TestReorder(t *testing.T) {
	g := testGraph(t)
	p := Build(g, []int{7, 33, 177, 88}, NewEstimator(g, nil, nil)) // 177 88 7 33
	tests := []struct {
		name  string
		order []string
		err   error
	}{
		{"valid", []string{"7", "177", "33", "88"}, nil},
		{"prerequisite after child", []string{"33", "7", "177", "88"}, ErrPrereqOrder},
		{"unknown step", []string{"7", "33", "177", "88", "999"}, ErrUnknownStep},
		{"duplicate step", []string{"7", "7", "33", "177", "88"}, ErrDuplicateStep},
		{"missing step", []string{"7", "33", "177"}, ErrMissingStep},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Reorder(p, tt.order)
			if !errors.Is(err, tt.err) {
				t.Fatalf("err = %v, want %v", err, tt.err)
			}
			if err == nil && !reflect.DeepEqual(got.IDs(), tt.order) {
				t.Fatalf("order = %v, want %v", got.IDs(), tt.order)
			}
		})
	}
}

func TestCompare(t *testing.T) {
	tests := []struct {
		name     string
		old, cur []string
		want     Diff
		changed  bool
	}{
		{
			name: "unchanged",
			old:  []string{"a", "b", "c"}, cur: []string{"a", "b", "c"},
			want: Diff{Kept: []string{"a", "b", "c"}},
		},
		{
			name: "added and dropped",
			old:  []string{"a", "b", "c"}, cur: []string{"a", "c", "d"},
			want:    Diff{Kept: []string{"a", "c"}, Dropped: []string{"b"}, Added: []string{"d"}},
			changed: true,
		},
		{
			name: "one step moved",
			old:  []string{"a", "b", "c", "d"}, cur: []string{"a", "c", "d", "b"},
			want:    Diff{Kept: []string{"a", "c", "d"}, Reordered: []string{"b"}},
			changed: true,
		},
		{
			name: "everything at once",
			old:  []string{"a", "b", "c", "x"}, cur: []string{"c", "a", "y", "b"},
			want:    Diff{Kept: []string{"a", "b"}, Dropped: []string{"x"}, Added: []string{"y"}, Reordered: []string{"c"}},
			changed: true,
		},
		{
			name: "from nothing",
			old:  nil, cur: []string{"a"},
			want:    Diff{Added: []string{"a"}},
			changed: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Compare(tt.old, tt.cur)
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("Compare = %+v, want %+v", got, tt.want)
			}
			if got.Changed() != tt.changed {
				t.Fatalf("Changed = %v, want %v", got.Changed(), tt.changed)
			}
		})
	}
}
