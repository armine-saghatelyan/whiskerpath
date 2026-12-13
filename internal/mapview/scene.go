// Package mapview is the interactive Bubble Tea trail map.
package mapview

import (
	"math"
	"sort"

	"whiskerpath/internal/graph"
	"whiskerpath/internal/plan"
)

// Map geometry, in terminal cells.
const (
	cellW   = 16 // horizontal space per layout column
	rowH    = 6  // label line, lane, then room for the cat above the next row
	leftPad = 12 // room for the start mat
	topY    = 5  // first label line; the cat needs three lines above it
	labelW  = cellW - 4
	goalW   = 9 // width of the window box
)

// spotKind says how a spot is drawn.
type spotKind int

const (
	spotKnown   spotKind = iota // a skill from the profile: cozy, with paw prints
	spotMissing                 // a path step not done yet: faint "?"
	spotDone                    // a path step marked done: cozy, with paw prints
)

type point struct{ X, Y int }

// spot is one skill on the map. Its anchor is the middle of its label.
type spot struct {
	SkillID int
	StepID  string // "" for known skills that are not on the path
	Name    string
	At      point
}

// scene is the static part of the map: spots, the trail and the goal.
type scene struct {
	Spots []spot
	// Trail is every cell the cat walks through, one step apart, from the
	// start mat through each path step to the goal window.
	Trail []point
	// Stops maps a step ID to its index in Trail. "start" and "goal" are
	// the two ends.
	Stops  map[string]int
	Start  point
	Goal   point // middle of the window's top edge
	Width  int
	Height int
}

// buildScene lays out the known skills and the path. Positions come only
// from the graph layout, so the same data always gives the same map.
func buildScene(g *graph.Graph, known []int, route plan.Plan) scene {
	ids := append([]int(nil), known...)
	for _, s := range route.Steps {
		ids = append(ids, s.SkillID)
	}
	l := g.Layout(ids)
	sc := scene{Stops: map[string]int{}}
	cols := max(l.Cols, 1)
	sc.Width = leftPad + cols*cellW + 2
	onPath := map[int]string{}
	for _, s := range route.Steps {
		onPath[s.SkillID] = s.ID
	}
	for id, p := range l.Pos {
		x := leftPad + int(math.Round(p.Col*cellW)) + cellW/2
		y := topY + p.Row*rowH
		sc.Spots = append(sc.Spots, spot{SkillID: id, StepID: onPath[id], Name: g.Name(id), At: point{x, y}})
	}
	sort.Slice(sc.Spots, func(i, j int) bool {
		a, b := sc.Spots[i].At, sc.Spots[j].At
		if a.Y != b.Y {
			return a.Y < b.Y
		}
		return a.X < b.X
	})
	rows := max(l.Rows, 1)
	sc.Start = point{X: 5, Y: topY}
	sc.Goal = point{X: leftPad + cols*cellW/2, Y: topY + rows*rowH}
	sc.Height = sc.Goal.Y + 5
	sc.Width = max(sc.Width, sc.Goal.X+goalW+44)

	at := map[string]point{}
	for _, s := range sc.Spots {
		if s.StepID != "" {
			at[s.StepID] = s.At
		}
	}
	sc.Trail = []point{sc.Start}
	sc.Stops["start"] = 0
	prev := sc.Start
	for i, s := range route.Steps {
		next := at[s.ID]
		sc.Trail = append(sc.Trail, segment(prev, next, i%lanes)...)
		sc.Stops[s.ID] = len(sc.Trail) - 1
		prev = next
	}
	sc.Trail = append(sc.Trail, segment(prev, sc.Goal, len(route.Steps)%lanes)...)
	sc.Stops["goal"] = len(sc.Trail) - 1
	return sc
}

// lanes is how many horizontal lanes run below each row of labels.
// Consecutive segments use different lanes so they overlap less.
const lanes = 3

// segment returns the cells from a (exclusive) to b (inclusive): down to
// lane number lane below a's label, across to b's column, then up or down
// to b.
func segment(a, b point, lane int) []point {
	var out []point
	cur := a
	step := func(dx, dy int) {
		cur = point{cur.X + dx, cur.Y + dy}
		out = append(out, cur)
	}
	laneY := a.Y + 1 + lane
	for cur.Y < laneY {
		step(0, 1)
	}
	for cur.X != b.X {
		step(sign(b.X-cur.X), 0)
	}
	for cur.Y != b.Y {
		step(0, sign(b.Y-cur.Y))
	}
	return out
}

func sign(n int) int {
	switch {
	case n > 0:
		return 1
	case n < 0:
		return -1
	}
	return 0
}
