// Package gap works out which skills a developer is missing for their goal.
//
// Target skills are the skills named in the goal text plus any added by
// hand. Every target the developer does not know is missing, along with
// each unknown prerequisite above it. Skills removed by hand are left out
// unless a remaining missing skill still needs them.
package gap

import (
	"fmt"
	"sort"
	"strings"
	"unicode"

	"whiskerpath/internal/graph"
	"whiskerpath/internal/profile"
)

// aliases are common short names that may appear in a goal.
var aliases = map[string]string{
	"go":         "Golang",
	"k8s":        "Kubernetes",
	"postgres":   "PostgreSQL",
	"node":       "Node.js",
	"react":      "React.js",
	"vue":        "Vue.js",
	"next":       "Next.js",
	"typescript": "TypeScript",
	"gcp":        "Google Cloud",
}

// Result is the outcome of a gap analysis.
type Result struct {
	// Targets are the skills the goal asks for, by ID.
	Targets []int
	// Missing are the skills to learn, by ID in ascending order.
	Missing []int
	// Known are profile skills found in the graph, by ID.
	Known []int
	// Notes explain adjustments that could not be applied as asked.
	Notes []string
}

// Analyze compares the profile with the goal and returns the missing skills.
func Analyze(g *graph.Graph, p *profile.Profile) Result {
	var r Result
	known := map[int]bool{}
	for _, s := range p.Skills {
		if sk, err := g.Lookup(s.Name); err == nil {
			known[sk.ID] = true
		}
	}
	r.Known = sortedKeys(known)

	targets := map[int]bool{}
	for _, id := range GoalSkills(g, p.Goal) {
		targets[id] = true
	}
	for _, name := range p.Gap.Added {
		sk, err := g.Lookup(name)
		if err != nil {
			r.Notes = append(r.Notes, fmt.Sprintf("%q is not in skills.json; ignored", name))
			continue
		}
		targets[sk.ID] = true
	}
	removed := map[int]bool{}
	for _, name := range p.Gap.Removed {
		if sk, err := g.Lookup(name); err == nil {
			removed[sk.ID] = true
		}
	}
	r.Targets = sortedKeys(targets)

	missing := map[int]bool{}
	for id := range targets {
		if known[id] || removed[id] {
			continue
		}
		missing[id] = true
		for _, a := range g.Ancestors(id) {
			if known[a] {
				break
			}
			if removed[a] {
				r.Notes = append(r.Notes, fmt.Sprintf("%s is still needed before %s, so it stays on the list", g.Name(a), g.Name(id)))
			}
			missing[a] = true
		}
	}
	r.Missing = sortedKeys(missing)
	sort.Strings(r.Notes)
	r.Notes = dedupe(r.Notes)
	return r
}

// GoalSkills finds the skills named in a goal. Matching ignores case and
// needs a word boundary on both sides; longer names win, so "Azure DevOps"
// is one match rather than "Azure" and "DevOps".
func GoalSkills(g *graph.Graph, goal string) []int {
	type cand struct {
		phrase string
		id     int
	}
	var cands []cand
	for _, s := range g.Skills() {
		cands = append(cands, cand{strings.ToLower(s.Name), s.ID})
	}
	for a, name := range aliases {
		if sk, err := g.Lookup(name); err == nil {
			cands = append(cands, cand{a, sk.ID})
		}
	}
	sort.Slice(cands, func(i, j int) bool {
		if len(cands[i].phrase) != len(cands[j].phrase) {
			return len(cands[i].phrase) > len(cands[j].phrase)
		}
		return cands[i].phrase < cands[j].phrase
	})

	text := []rune(strings.ToLower(goal))
	used := make([]bool, len(text))
	found := map[int]bool{}
	for _, c := range cands {
		p := []rune(c.phrase)
		for i := 0; i+len(p) <= len(text); i++ {
			if !matchAt(text, used, p, i) {
				continue
			}
			for k := i; k < i+len(p); k++ {
				used[k] = true
			}
			found[c.id] = true
		}
	}
	return sortedKeys(found)
}

func matchAt(text []rune, used []bool, p []rune, i int) bool {
	for k := range p {
		if used[i+k] || text[i+k] != p[k] {
			return false
		}
	}
	if i > 0 && isWord(text[i-1]) {
		return false
	}
	end := i + len(p)
	return end == len(text) || !isWord(text[end])
}

func isWord(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}

func sortedKeys(m map[int]bool) []int {
	out := make([]int, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Ints(out)
	return out
}

func dedupe(s []string) []string {
	out := s[:0]
	for i, v := range s {
		if i == 0 || v != s[i-1] {
			out = append(out, v)
		}
	}
	return out
}
