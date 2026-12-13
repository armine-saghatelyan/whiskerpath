package graph

import (
	"sort"
	"strings"
)

// Pos is the place of a skill on the map. Row is the prerequisite depth.
// Col is a column in [0, Layout.Cols-1]; rows with fewer skills than the
// widest row are spread evenly, so Col can be fractional.
type Pos struct {
	Row int
	Col float64
}

// Layout holds deterministic map positions for a set of skills.
type Layout struct {
	Rows int
	Cols int
	Pos  map[int]Pos
}

// Layout places the given skills: one row per prerequisite depth, and
// within a row skills are grouped by prerequisite chain (root ID first, then
// names down the chain) and spread across the width of the widest row.
// The result depends only on the graph and the set of IDs, never on the
// order of ids or on time.
func (g *Graph) Layout(ids []int) Layout {
	rows := map[int][]int{}
	maxRow := -1
	seen := map[int]bool{}
	for _, id := range ids {
		if _, ok := g.byID[id]; !ok || seen[id] {
			continue
		}
		seen[id] = true
		d := g.Depth(id)
		rows[d] = append(rows[d], id)
		if d > maxRow {
			maxRow = d
		}
	}
	l := Layout{Rows: maxRow + 1, Pos: map[int]Pos{}}
	for _, r := range rows {
		if len(r) > l.Cols {
			l.Cols = len(r)
		}
	}
	for d, r := range rows {
		sort.Slice(r, func(i, j int) bool { return g.chainLess(r[i], r[j]) })
		n := len(r)
		for i, id := range r {
			col := (float64(i)+0.5)*float64(l.Cols)/float64(n) - 0.5
			l.Pos[id] = Pos{Row: d, Col: col}
		}
	}
	return l
}

// chainLess orders two skills of the same depth by root ID, then by the
// names along their prerequisite chains from the top down.
func (g *Graph) chainLess(a, b int) bool {
	ra, rb := g.Root(a), g.Root(b)
	if ra != rb {
		return ra < rb
	}
	ca, cb := g.chain(a), g.chain(b)
	for i := 0; i < len(ca) && i < len(cb); i++ {
		if ca[i] != cb[i] {
			return ca[i] < cb[i]
		}
	}
	return a < b
}

// chain returns the lowercase names from the root down to id.
func (g *Graph) chain(id int) []string {
	anc := g.Ancestors(id)
	out := make([]string, 0, len(anc)+1)
	for i := len(anc) - 1; i >= 0; i-- {
		out = append(out, strings.ToLower(g.byID[anc[i]].Name))
	}
	return append(out, strings.ToLower(g.byID[id].Name))
}
