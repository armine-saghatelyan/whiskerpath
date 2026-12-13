package progress

import (
	"errors"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"whiskerpath/internal/plan"
)

var day0 = time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)

func testPlan() plan.Plan {
	return plan.Plan{Steps: []plan.Step{
		{ID: "7", Name: "JavaScript"},
		{ID: "33", Name: "Node.js", Prereq: "7"},
		{ID: "177", Name: "DevOps"},
	}}
}

func TestMarkDone(t *testing.T) {
	p := testPlan()
	tests := []struct {
		name  string
		done  []string
		id    string
		err   error
		after []string
	}{
		{"first step", nil, "7", nil, []string{"7"}},
		{"prerequisite missing", nil, "33", ErrPrereqFirst, nil},
		{"prerequisite done", []string{"7"}, "33", nil, []string{"7", "33"}},
		{"already done", []string{"7"}, "7", ErrAlreadyDone, []string{"7"}},
		{"not in path", nil, "999", ErrNotInPath, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := &State{}
			for _, id := range tt.done {
				if _, err := s.MarkDone(p, id, day0); err != nil {
					t.Fatal(err)
				}
			}
			_, err := s.MarkDone(p, tt.id, day0.Add(time.Hour))
			if !errors.Is(err, tt.err) {
				t.Fatalf("err = %v, want %v", err, tt.err)
			}
			var got []string
			for _, c := range s.Completions {
				got = append(got, c.StepID)
			}
			if !reflect.DeepEqual(got, tt.after) {
				t.Fatalf("completions = %v, want %v", got, tt.after)
			}
		})
	}
}

func TestNextAndLast(t *testing.T) {
	p := testPlan()
	s := &State{}
	if n, _ := s.Next(p); n.ID != "7" {
		t.Fatalf("Next = %s, want 7", n.ID)
	}
	if _, ok := s.Last(p); ok {
		t.Fatal("Last should be empty")
	}
	mustDone(t, s, p, "7", day0)
	mustDone(t, s, p, "177", day0) // same time, later in path
	if n, _ := s.Next(p); n.ID != "33" {
		t.Fatalf("Next = %s, want 33", n.ID)
	}
	if l, _ := s.Last(p); l.StepID != "177" {
		t.Fatalf("Last = %s, want 177", l.StepID)
	}
	mustDone(t, s, p, "33", day0.Add(48*time.Hour))
	if l, _ := s.Last(p); l.StepID != "33" {
		t.Fatalf("Last = %s, want 33", l.StepID)
	}
	if _, ok := s.Next(p); ok {
		t.Fatal("all steps done, Next should be empty")
	}
}

func mustDone(t *testing.T, s *State, p plan.Plan, id string, at time.Time) {
	t.Helper()
	if _, err := s.MarkDone(p, id, at); err != nil {
		t.Fatal(err)
	}
}

func TestSyncReplans(t *testing.T) {
	s := &State{}
	if _, changed := s.Sync([]string{"7", "33"}, day0); !changed {
		t.Fatal("first sync should store the plan")
	}
	if _, changed := s.Sync([]string{"7", "33"}, day0); changed {
		t.Fatal("same plan should not re-plan")
	}
	d, changed := s.Sync([]string{"33", "7", "88"}, day0)
	if !changed {
		t.Fatal("changed plan should re-plan")
	}
	// Either of a swapped pair could count as moved; the diff always picks
	// the same one.
	want := plan.Diff{Kept: []string{"33"}, Added: []string{"88"}, Reordered: []string{"7"}}
	if !reflect.DeepEqual(d, want) || !reflect.DeepEqual(s.LastReplan.Diff, want) {
		t.Fatalf("diff = %+v, want %+v", d, want)
	}
	if _, changed := s.Sync(nil, day0); !changed || len(s.Plan) != 0 {
		t.Fatal("emptying the plan should re-plan")
	}
}

func TestSaveLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "progress.json")
	s, err := Load(path)
	if err != nil || len(s.Plan) != 0 {
		t.Fatalf("Load missing = %+v, %v", s, err)
	}
	s.Sync([]string{"7"}, day0)
	mustDone(t, s, testPlan(), "7", day0)
	if err := Save(path, s); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, s) {
		t.Fatalf("round trip = %+v, want %+v", got, s)
	}
}
