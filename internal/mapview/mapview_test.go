package mapview

import (
	"reflect"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"whiskerpath/internal/app"
	"whiskerpath/internal/gap"
	"whiskerpath/internal/graph"
	"whiskerpath/internal/guide"
	"whiskerpath/internal/plan"
	"whiskerpath/internal/profile"
	"whiskerpath/internal/progress"
)

func ptr(i int) *int { return &i }

var now = time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)

func testWorld(t *testing.T, st *progress.State) *app.World {
	t.Helper()
	g, err := graph.New([]graph.Skill{
		{ID: 7, Name: "JavaScript"},
		{ID: 33, Name: "Node.js", ParentID: ptr(7)},
		{ID: 177, Name: "DevOps"},
		{ID: 88, Name: "Kubernetes", ParentID: ptr(177)},
		{ID: 75, Name: "Python"},
	})
	if err != nil {
		t.Fatal(err)
	}
	p := &profile.Profile{Goal: "Node.js and Kubernetes", Skills: []profile.Skill{{Name: "Python", Level: "advanced", Years: 4}}}
	gr := gap.Analyze(g, p)
	base := plan.Build(g, gr.Missing, plan.NewEstimator(g, nil, p))
	if st == nil {
		st = &progress.State{}
	}
	st.Sync(base.IDs(), now)
	return &app.World{
		Graph: g, Profile: p, Gap: gr, Base: base, State: st,
		Route: guide.Plain(base, "ANTHROPIC_API_KEY is not set"),
		Save:  func() error { return nil },
		Now:   func() time.Time { return now },
	}
}

func TestSceneIsDeterministicAndTrailIsContinuous(t *testing.T) {
	w := testWorld(t, nil)
	a := buildScene(w.Graph, w.Gap.Known, w.Route.Plan)
	b := buildScene(w.Graph, w.Gap.Known, w.Route.Plan)
	if !reflect.DeepEqual(a, b) {
		t.Fatal("scene differs between runs")
	}
	for i := 1; i < len(a.Trail); i++ {
		d := abs(a.Trail[i].X-a.Trail[i-1].X) + abs(a.Trail[i].Y-a.Trail[i-1].Y)
		if d != 1 {
			t.Fatalf("trail jumps between %v and %v", a.Trail[i-1], a.Trail[i])
		}
	}
	for _, s := range w.Route.Plan.Steps {
		if _, ok := a.Stops[s.ID]; !ok {
			t.Errorf("step %s has no stop on the trail", s.Name)
		}
	}
	if a.Trail[a.Stops["goal"]] != a.Goal {
		t.Error("trail does not end at the goal window")
	}
}

func TestViewShowsSpotsCatAndNotice(t *testing.T) {
	m := New(testWorld(t, nil), true)
	m.width, m.height = 160, 60
	v := m.View()
	for _, want := range []string{
		"Guide is napping: using the plain route (ANTHROPIC_API_KEY is not set)",
		":: Python",    // known skill: cozy spot with paw prints
		"? Kubernetes", // missing skill: faint "?" spot
		"\\ | /",       // the sunny window
		"( -.- )",      // sleepy face while the guide naps
		"[start]",
	} {
		if !strings.Contains(v, want) {
			t.Errorf("view missing %q:\n%s", want, v)
		}
	}
	if strings.ContainsRune(v, '∴') {
		t.Error("plain mode should not use non-ASCII glyphs")
	}
}

func TestMarkDoneWalksTheCat(t *testing.T) {
	w := testWorld(t, nil)
	m := New(w, true)
	m.selectStep("177") // DevOps, the first step
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	m = next.(Model)
	if !w.State.Done("177") {
		t.Fatal("DevOps should be done")
	}
	if m.pose != poseWalk {
		t.Fatalf("pose = %v, want walking", m.pose)
	}
	for i := 0; i < 1000 && m.pose == poseWalk; i++ {
		next, _ = m.Update(walkMsg{})
		m = next.(Model)
	}
	if m.pose != poseCurled || m.catAt != m.sc.Stops["177"] {
		t.Fatalf("cat at %d pose %v, want curled at %d", m.catAt, m.pose, m.sc.Stops["177"])
	}

	m.selectStep("88") // Kubernetes needs DevOps: allowed now
	m.selectStep("33") // Node.js needs JavaScript: refused
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	m = next.(Model)
	if w.State.Done("33") || !strings.Contains(m.message, "Not yet") {
		t.Fatalf("Node.js before JavaScript should be refused, message %q", m.message)
	}
}

func TestSleepingCatAndFadedPaws(t *testing.T) {
	st := &progress.State{Completions: []progress.Completion{{StepID: "177", Name: "DevOps", Date: now.Add(-4 * 24 * time.Hour)}}}
	m := New(testWorld(t, st), true)
	m.width, m.height = 160, 60
	v := m.View()
	if !strings.Contains(v, "z") || !strings.Contains(v, "(_-.-_)~") {
		t.Errorf("cat should be curled up asleep:\n%s", v)
	}
	c := m.draw()
	for i := 0; i <= m.catAt; i += 2 {
		p := m.sc.Trail[i]
		if cl := c.cells[p.Y][p.X]; cl.r == 'o' {
			t.Fatalf("fresh paw print at %v behind a sleeping cat", p)
		}
	}
}

func TestMovedSpotsAreFlagged(t *testing.T) {
	st := &progress.State{}
	st.Sync([]string{"177", "88"}, now) // old plan without the JavaScript chain
	w := testWorld(t, st)
	m := New(w, true)
	if !m.flagged["7"] || !m.flagged["33"] {
		t.Fatalf("added steps should be flagged, got %v", m.flagged)
	}
	if !w.State.LastReplan.ShownOnMap {
		t.Error("flags should only show once")
	}
	next, _ := m.Update(clearFlagsMsg{})
	if len(next.(Model).flagged) != 0 {
		t.Error("flags should clear after the timer")
	}
}

func TestViewFitsTheWindow(t *testing.T) {
	tests := []struct {
		name          string
		width, height int
		details       bool
	}{
		{"narrow", 44, 20, false},
		{"narrow with details", 44, 20, true},
		{"short with details", 60, 13, true},
		{"wide", 160, 50, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := New(testWorld(t, nil), false)
			next, _ := m.Update(tea.WindowSizeMsg{Width: tt.width, Height: tt.height})
			m = next.(Model)
			m.showDetails = tt.details
			lines := strings.Split(m.View(), "\n")
			if len(lines) != tt.height {
				t.Fatalf("view has %d lines, want exactly %d", len(lines), tt.height)
			}
			for i, l := range lines {
				if w := ansi.StringWidth(l); w > tt.width {
					t.Errorf("line %d is %d cells wide, window is %d: %q", i, w, tt.width, ansi.Strip(l))
				}
			}
			notice := ansi.Strip(lines[1])
			if !strings.HasPrefix(notice, "( -.- ) Guide is napping") {
				t.Errorf("status line = %q", notice)
			}
			if last := ansi.Strip(lines[len(lines)-1]); !strings.HasPrefix(last, "arrows") || !strings.HasSuffix(last, "q quit") {
				t.Errorf("footer should be the last line, got %q", last)
			}
		})
	}
}

func TestTooSmallWindow(t *testing.T) {
	m := New(testWorld(t, nil), true)
	if m.View() != "" {
		t.Error("nothing should render before the window size is known")
	}
	for _, size := range [][2]int{{30, 20}, {80, 8}, {10, 2}} {
		next, _ := m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		v := next.(Model).View()
		if !strings.HasPrefix(v, "Please enlarge") && size[0] >= 14 {
			t.Errorf("%dx%d: view = %q", size[0], size[1], v)
		}
		lines := strings.Split(v, "\n")
		if len(lines) > size[1] {
			t.Errorf("%dx%d: %d lines", size[0], size[1], len(lines))
		}
		for _, l := range lines {
			if ansi.StringWidth(l) > size[0] {
				t.Errorf("%dx%d: line too wide: %q", size[0], size[1], l)
			}
		}
	}
}
