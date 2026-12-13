package gap

import (
	"reflect"
	"testing"

	"whiskerpath/internal/graph"
	"whiskerpath/internal/profile"
)

func ptr(i int) *int { return &i }

func testGraph(t *testing.T) *graph.Graph {
	t.Helper()
	g, err := graph.New([]graph.Skill{
		{ID: 7, Name: "JavaScript"},
		{ID: 33, Name: "Node.js", ParentID: ptr(7)},
		{ID: 113, Name: "Next.js", ParentID: ptr(33)},
		{ID: 177, Name: "DevOps"},
		{ID: 88, Name: "Kubernetes", ParentID: ptr(177)},
		{ID: 103, Name: "Azure", ParentID: ptr(177)},
		{ID: 1491, Name: "Azure DevOps", ParentID: ptr(103)},
		{ID: 52, Name: "Golang"},
		{ID: 56, Name: "Java"},
		{ID: 13, Name: "Docker"},
	})
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func TestGoalSkills(t *testing.T) {
	g := testGraph(t)
	tests := []struct {
		goal string
		want []int
	}{
		{"Backend dev with Go and k8s", []int{52, 88}},
		{"Ship Next.js apps", []int{113}},
		{"Learn JavaScript", []int{7}},              // not "Java"
		{"Run Azure DevOps pipelines", []int{1491}}, // longest match only
		{"Let's go!", []int{52}},
		{"Google things", []int{}},
	}
	for _, tt := range tests {
		got := GoalSkills(g, tt.goal)
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("GoalSkills(%q) = %v, want %v", tt.goal, got, tt.want)
		}
	}
}

func TestAnalyze(t *testing.T) {
	g := testGraph(t)
	tests := []struct {
		name        string
		p           profile.Profile
		wantMissing []int
		wantNotes   int
	}{
		{
			name:        "goal pulls in unknown prerequisites",
			p:           profile.Profile{Goal: "Next.js and Kubernetes"},
			wantMissing: []int{7, 33, 88, 113, 177},
		},
		{
			name: "known prerequisites stop the chain",
			p: profile.Profile{Goal: "Next.js", Skills: []profile.Skill{
				{Name: "node.js", Level: "advanced", Years: 3},
			}},
			wantMissing: []int{113},
		},
		{
			name:        "known target is not missing",
			p:           profile.Profile{Goal: "Golang", Skills: []profile.Skill{{Name: "Golang", Level: "expert", Years: 5}}},
			wantMissing: []int{},
		},
		{
			name:        "added skill joins the gap",
			p:           profile.Profile{Goal: "Golang", Gap: profile.Adjustments{Added: []string{"docker"}}},
			wantMissing: []int{13, 52},
		},
		{
			name:        "removed target leaves the gap",
			p:           profile.Profile{Goal: "Golang and Kubernetes", Gap: profile.Adjustments{Removed: []string{"Kubernetes"}}},
			wantMissing: []int{52},
		},
		{
			name:        "removed prerequisite stays with a note",
			p:           profile.Profile{Goal: "Kubernetes", Gap: profile.Adjustments{Removed: []string{"DevOps"}}},
			wantMissing: []int{88, 177},
			wantNotes:   1,
		},
		{
			name:        "unknown added skill is noted",
			p:           profile.Profile{Goal: "Golang", Gap: profile.Adjustments{Added: []string{"Rust"}}},
			wantMissing: []int{52},
			wantNotes:   1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := Analyze(g, &tt.p)
			if !reflect.DeepEqual(r.Missing, tt.wantMissing) {
				t.Errorf("Missing = %v, want %v", r.Missing, tt.wantMissing)
			}
			if len(r.Notes) != tt.wantNotes {
				t.Errorf("Notes = %q, want %d notes", r.Notes, tt.wantNotes)
			}
		})
	}
}
