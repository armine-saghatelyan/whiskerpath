package mapview

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"whiskerpath/internal/app"
	"whiskerpath/internal/cat"
	"whiskerpath/internal/plan"
)

// Timings for the animation.
const (
	walkTick     = 50 * time.Millisecond
	walkPerTick  = 2 // trail cells per walk tick
	idleTick     = 600 * time.Millisecond
	movedFlagFor = 4 * time.Second
	// Below this size the map can't be drawn usefully.
	minWidth  = 40
	minHeight = 12
)

type walkMsg struct{}
type idleMsg struct{}
type clearFlagsMsg struct{}

// pose is what the cat is doing.
type pose int

const (
	poseStand pose = iota
	poseWalk
	poseCurled
)

// Model is the Bubble Tea model for the map.
type Model struct {
	w     *app.World
	sc    scene
	th    theme
	known map[int]bool

	sel         int
	showDetails bool
	message     string

	catAt   int // index into sc.Trail
	target  int
	pose    pose
	frame   int
	flagged map[string]bool

	width, height int
}

// New builds the map model for a loaded world.
func New(w *app.World, plain bool) Model {
	m := Model{
		w:       w,
		sc:      buildScene(w.Graph, w.Gap.Known, w.Route.Plan),
		th:      newTheme(plain),
		known:   map[int]bool{},
		flagged: map[string]bool{},
	}
	for _, id := range w.Gap.Known {
		m.known[id] = true
	}
	if last, ok := w.State.Last(w.Route.Plan); ok {
		m.catAt = m.sc.Stops[last.StepID]
	}
	m.target = m.catAt
	if m.mood().Sleeping {
		m.pose = poseCurled
	}
	if r := w.State.LastReplan; r != nil && !r.ShownOnMap {
		// The very first plan moves nothing, so it flags nothing.
		if len(r.Diff.Kept)+len(r.Diff.Reordered)+len(r.Diff.Dropped) > 0 {
			for _, id := range append(append([]string{}, r.Diff.Added...), r.Diff.Reordered...) {
				m.flagged[id] = true
			}
		}
		r.ShownOnMap = true
		if err := w.Save(); err != nil {
			m.message = err.Error()
		}
	}
	if next, ok := w.State.Next(w.Route.Plan); ok {
		m.selectStep(next.ID)
	}
	return m
}

// Run starts the interactive map in the alternate screen.
func Run(ctx context.Context, w *app.World, plain bool) error {
	plain = plain || detectPlain()
	p := tea.NewProgram(New(w, plain), tea.WithAltScreen(), tea.WithContext(ctx))
	if _, err := p.Run(); err != nil {
		return fmt.Errorf("map view: %w", err)
	}
	return nil
}

// Init starts the idle animation and the timer that clears "!" flags.
func (m Model) Init() tea.Cmd {
	cmds := []tea.Cmd{tea.Tick(idleTick, func(time.Time) tea.Msg { return idleMsg{} })}
	if len(m.flagged) > 0 {
		cmds = append(cmds, tea.Tick(movedFlagFor, func(time.Time) tea.Msg { return clearFlagsMsg{} }))
	}
	return tea.Batch(cmds...)
}

func (m Model) mood() cat.Mood {
	last, ok := m.w.State.LastDate()
	return cat.MoodAt(last, ok, m.w.Now())
}

func (m *Model) selectStep(id string) {
	for i, s := range m.sc.Spots {
		if s.StepID == id {
			m.sel = i
		}
	}
}

// Update handles keys, window size and animation ticks.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case idleMsg:
		m.frame++
		return m, tea.Tick(idleTick, func(time.Time) tea.Msg { return idleMsg{} })
	case clearFlagsMsg:
		m.flagged = map[string]bool{}
	case walkMsg:
		return m.walk()
	case tea.KeyMsg:
		return m.key(msg)
	}
	return m, nil
}

func (m Model) walk() (tea.Model, tea.Cmd) {
	if m.pose != poseWalk {
		return m, nil
	}
	for i := 0; i < walkPerTick && m.catAt != m.target; i++ {
		m.catAt += sign(m.target - m.catAt)
	}
	m.frame++
	if m.catAt == m.target {
		m.pose = poseCurled
		return m, nil
	}
	return m, tea.Tick(walkTick, func(time.Time) tea.Msg { return walkMsg{} })
}

func (m Model) key(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch k.String() {
	case "q", "ctrl+c", "esc":
		if k.String() == "esc" && m.showDetails {
			m.showDetails = false
			return m, nil
		}
		return m, tea.Quit
	case "left", "h":
		m.moveSel(-1)
	case "right", "l":
		m.moveSel(1)
	case "up", "k":
		m.moveRow(-1)
	case "down", "j":
		m.moveRow(1)
	case "enter":
		m.showDetails = !m.showDetails
	case "d":
		return m.markDone()
	}
	return m, nil
}

func (m *Model) moveSel(d int) {
	if n := len(m.sc.Spots); n > 0 {
		m.sel = (m.sel + d + n) % n
		m.message = ""
	}
}

// moveRow selects the nearest spot in the row above or below.
func (m *Model) moveRow(d int) {
	if len(m.sc.Spots) == 0 {
		return
	}
	cur := m.sc.Spots[m.sel].At
	best, bestDY, bestDX := -1, 0, 0
	for i, s := range m.sc.Spots {
		dy := (s.At.Y - cur.Y) * d
		if dy <= 0 {
			continue
		}
		dx := abs(s.At.X - cur.X)
		if best < 0 || dy < bestDY || (dy == bestDY && dx < bestDX) {
			best, bestDY, bestDX = i, dy, dx
		}
	}
	if best >= 0 {
		m.sel = best
		m.message = ""
	}
}

func (m Model) markDone() (tea.Model, tea.Cmd) {
	if len(m.sc.Spots) == 0 {
		return m, nil
	}
	s := m.sc.Spots[m.sel]
	if s.StepID == "" {
		m.message = fmt.Sprintf("You already know %s. The cat naps there sometimes.", s.Name)
		return m, nil
	}
	st, err := m.w.MarkDone(s.StepID)
	if err != nil {
		m.message = "Not yet: " + err.Error()
		return m, nil
	}
	m.message = fmt.Sprintf("%s done! The cat trots over and curls up.", st.Name)
	m.target = m.sc.Stops[s.StepID]
	if m.target == m.catAt {
		m.pose = poseCurled
		return m, nil
	}
	m.pose = poseWalk
	return m, tea.Tick(walkTick, func(time.Time) tea.Msg { return walkMsg{} })
}

func (m Model) spotKind(s spot) spotKind {
	switch {
	case s.StepID != "" && m.w.State.Done(s.StepID):
		return spotDone
	case s.StepID != "":
		return spotMissing
	default:
		return spotKnown
	}
}

// draw paints the whole map onto a canvas.
func (m Model) draw() *canvas {
	sc, g := m.sc, m.th.g
	c := newCanvas(sc.Width, sc.Height)
	mood := m.mood()

	// Trail: paw prints behind the cat, dashes ahead of it.
	for i, p := range sc.Trail {
		if !c.blank(p.X, p.Y) {
			continue
		}
		if i <= m.catAt {
			if i%2 == 0 {
				if mood.FadedPaws {
					c.put(p.X, p.Y, g.PawFaded, inkPawFaded, false)
				} else {
					c.put(p.X, p.Y, g.Paw, inkPaw, false)
				}
			}
			continue
		}
		glyph := g.TrailH
		if vertical(sc.Trail, i) {
			glyph = g.TrailV
		}
		c.put(p.X, p.Y, glyph, inkTrail, false)
	}

	// The goal: a sunny window.
	gx, gy := sc.Goal.X-goalW/2, sc.Goal.Y
	c.put(gx, gy, ".-------.", inkWindow, false)
	c.put(gx, gy+1, "|", inkWindow, false)
	c.put(gx+2, gy+1, `\ | /`, inkSun, false)
	c.put(gx+8, gy+1, "|", inkWindow, false)
	c.put(gx, gy+2, "|", inkWindow, false)
	c.put(gx+2, gy+2, "- O -", inkSun, false)
	c.put(gx+8, gy+2, "|", inkWindow, false)
	c.put(gx, gy+3, "'-------'", inkWindow, false)
	c.put(gx+goalW+2, gy+1, "Goal:", inkLabel, false)
	c.put(gx+goalW+2, gy+2, truncate(m.w.Profile.Goal, 40), inkLabel, false)

	c.put(sc.Start.X-4, sc.Start.Y, "[start]", inkWindow, false)

	// Spots.
	for i, s := range sc.Spots {
		kind := m.spotKind(s)
		name := truncate(s.Name, labelW)
		var label string
		k := inkMissing
		switch kind {
		case spotKnown:
			label, k = g.Cozy+" "+name, inkKnown
		case spotDone:
			label, k = g.Cozy+" "+name, inkDone
		default:
			label = g.Unknown + " " + name
		}
		if i == m.sel {
			k = inkSelected
			if m.th.plain {
				label = ">" + label + "<"
			}
		}
		x := s.At.X - len([]rune(label))/2
		c.put(x, s.At.Y, label, k, false)
		if m.flagged[s.StepID] {
			c.put(x+len([]rune(label))+1, s.At.Y, "!", inkMoved, false)
		}
	}

	// The cat, drawn last so it sits on top.
	at := sc.Trail[m.catAt]
	sprite := m.sprite(mood)
	for j, line := range sprite {
		x := at.X - len(line)/2
		c.put(x, at.Y-len(sprite)+j, line, inkCat, true)
	}
	if mood.Sleeping && m.pose != poseWalk {
		c.put(at.X+4, at.Y-len(sprite)-1, cat.Zzz(m.frame), inkZzz, false)
	}
	return c
}

func (m Model) sprite(mood cat.Mood) []string {
	switch {
	case m.pose == poseWalk:
		return cat.Walk(m.frame)
	case m.pose == poseCurled || mood.Sleeping:
		return cat.Curled()
	default:
		return cat.Stand(m.w.Route.Napping)
	}
}

// vertical reports whether trail cell i is part of an up/down run.
func vertical(t []point, i int) bool {
	if i > 0 && t[i-1].X == t[i].X {
		return true
	}
	return i+1 < len(t) && t[i+1].X == t[i].X
}

// View renders the visible window of the map plus the header and footer.
// It always returns exactly m.height lines, none wider than m.width:
// a wrapped or scrolled line would leave stale frames on screen.
func (m Model) View() string {
	if m.width <= 0 || m.height <= 0 {
		return "" // wait for the first WindowSizeMsg
	}
	if m.width < minWidth || m.height < minHeight {
		return m.tooSmall()
	}
	header := m.header()
	footer := strings.Split(m.footer(), "\n")
	mapH := m.height - len(header) - len(footer) - 1
	if mapH < 3 && m.showDetails {
		// Too short for the details panel: show only the help line.
		footer = footer[len(footer)-1:]
		mapH = m.height - len(header) - len(footer) - 1
	}
	lines := append([]string{}, header...)
	if mapH > 0 {
		c := m.draw()
		ox, oy := m.viewport(mapH)
		rows := strings.Split(c.render(m.th, ox, oy, m.width, mapH), "\n")
		for len(rows) < mapH {
			rows = append(rows, "")
		}
		lines = append(lines, rows...)
	}
	lines = append(lines, "")
	lines = append(lines, footer...)
	if len(lines) > m.height {
		lines = lines[:m.height]
	}
	for i, l := range lines {
		lines[i] = ansi.Truncate(l, m.width, "")
	}
	return strings.Join(lines, "\n")
}

// tooSmall is shown instead of the map when the window is below the
// minimum size.
func (m Model) tooSmall() string {
	lines := []string{
		"Please enlarge the window",
		fmt.Sprintf("(need %dx%d, have %dx%d)", minWidth, minHeight, m.width, m.height),
		"q quits",
	}
	if len(lines) > m.height {
		lines = lines[:m.height]
	}
	for i, l := range lines {
		lines[i] = truncate(l, m.width)
	}
	return strings.Join(lines, "\n")
}

func (m Model) header() []string {
	title := "Whiskerpath"
	if m.w.Route.TrailName != "" {
		title += ": " + m.w.Route.TrailName
	}
	done := 0
	for _, s := range m.w.Route.Plan.Steps {
		if m.w.State.Done(s.ID) {
			done++
		}
	}
	top := m.th.title.Render(title) + m.th.dim.Render(fmt.Sprintf("   %d/%d steps done", done, len(m.w.Route.Plan.Steps)))
	notice := ""
	if n := m.w.Route.Notice(); n != "" {
		notice = m.th.notice.Render(truncate("( -.- ) "+n, m.width))
	}
	return []string{top, notice}
}

// viewport keeps the cat (while walking) or the selection in view.
func (m Model) viewport(h int) (int, int) {
	focus := m.sc.Trail[m.catAt]
	if m.pose != poseWalk && len(m.sc.Spots) > 0 {
		focus = m.sc.Spots[m.sel].At
	}
	ox := clamp(focus.X-m.width/2, 0, max(m.sc.Width-m.width, 0))
	oy := clamp(focus.Y-h/2, 0, max(m.sc.Height-h, 0))
	return ox, oy
}

func (m Model) footer() string {
	var b strings.Builder
	if m.showDetails && len(m.sc.Spots) > 0 {
		b.WriteString(m.details(m.sc.Spots[m.sel]))
	}
	if m.message != "" {
		b.WriteString(m.message + "\n")
	}
	sep := " · "
	if m.th.plain {
		sep = " | "
	}
	help := strings.Join([]string{"arrows select", "enter details", "d mark done", "q quit"}, sep)
	if len([]rune(help)) > m.width {
		help = strings.Join([]string{"arrows", "enter info", "d done", "q quit"}, sep)
	}
	b.WriteString(m.th.dim.Render(help))
	return b.String()
}

func (m Model) details(s spot) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s (id %d)", s.Name, s.SkillID)
	if s.StepID == "" {
		for _, ps := range m.w.Profile.Skills {
			if strings.EqualFold(ps.Name, s.Name) {
				fmt.Fprintf(&b, ": you know this (%s, %g years)", ps.Level, ps.Years)
			}
		}
		b.WriteString("\n")
		return b.String()
	}
	i := m.w.Route.Plan.Index(s.StepID)
	st := m.w.Route.Plan.Steps[i]
	status := "not done"
	if d, ok := m.w.State.CompletedAt(s.StepID); ok {
		status = "done " + d.Local().Format("2006-01-02")
	}
	fmt.Fprintf(&b, ": step %d of %d, %s, estimate %.0f h\n", i+1, len(m.w.Route.Plan.Steps), status, st.Hours)
	b.WriteString("Prerequisites: " + m.prereqText(st) + "\n")
	b.WriteString("Purr note: " + m.w.Route.Label(i) + "\n")
	return b.String()
}

func (m Model) prereqText(st plan.Step) string {
	g := m.w.Graph
	anc := g.Ancestors(st.SkillID)
	if len(anc) == 0 {
		return "none"
	}
	parts := make([]string, len(anc))
	for i, id := range anc {
		state := "to learn"
		switch {
		case m.known[id]:
			state = "known"
		case m.w.State.Done(plan.StepID(id)):
			state = "done"
		}
		parts[i] = fmt.Sprintf("%s (%s)", g.Name(id), state)
	}
	return strings.Join(parts, " <- ")
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	if n <= 0 {
		return ""
	}
	return string(r[:n-1]) + "~"
}

func clamp(v, lo, hi int) int {
	return max(lo, min(v, hi))
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
