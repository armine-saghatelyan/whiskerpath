// Package tiers reads STACK_TIERS.md, which says how far each language is
// from a developer's home stack, and turns that distance into an effort
// multiplier for time estimates.
package tiers

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"
)

// Tier is the distance from a home stack to another language.
type Tier int

// Tiers in order of distance.
const (
	Unknown Tier = iota
	Same
	Close
	Medium
	Far
)

// String returns the tier name used in STACK_TIERS.md.
func (t Tier) String() string {
	switch t {
	case Same:
		return "same"
	case Close:
		return "close"
	case Medium:
		return "medium"
	case Far:
		return "far"
	default:
		return "unrated"
	}
}

// Multiplier scales a base time estimate for learning a language at this
// distance. Unrated languages get a small premium over close ones.
func (t Tier) Multiplier() float64 {
	switch t {
	case Same, Close:
		return 1.0
	case Medium:
		return 1.5
	case Far:
		return 2.0
	default:
		return 1.25
	}
}

// Table is a parsed stack tiers table, keyed by home stack label.
type Table struct {
	rows   map[string]map[string]Tier
	labels map[string]bool
}

// Load reads a stack tiers markdown file.
func Load(path string) (*Table, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open stack tiers: %w", err)
	}
	defer f.Close()
	t, err := Parse(f)
	if err != nil {
		return nil, fmt.Errorf("stack tiers %s: %w", path, err)
	}
	return t, nil
}

// Parse reads the first markdown table with a "Home stack | Close | Medium
// | Far" header.
func Parse(r io.Reader) (*Table, error) {
	t := &Table{rows: map[string]map[string]Tier{}, labels: map[string]bool{}}
	sc := bufio.NewScanner(r)
	inTable := false
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if !strings.HasPrefix(line, "|") {
			if inTable {
				break
			}
			continue
		}
		cells := splitRow(line)
		if !inTable {
			if len(cells) == 4 && strings.EqualFold(cells[0], "Home stack") {
				inTable = true
			}
			continue
		}
		if len(cells) != 4 || strings.HasPrefix(cells[0], "-") {
			continue
		}
		home := cells[0]
		row := map[string]Tier{home: Same}
		for i, tier := range []Tier{Close, Medium, Far} {
			for _, lang := range strings.Split(cells[i+1], ",") {
				if lang = strings.TrimSpace(lang); lang != "" {
					row[lang] = tier
					t.labels[lang] = true
				}
			}
		}
		t.rows[home] = row
		t.labels[home] = true
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("read table: %w", err)
	}
	if len(t.rows) == 0 {
		return nil, fmt.Errorf("no stack tiers table found")
	}
	return t, nil
}

func splitRow(line string) []string {
	line = strings.Trim(line, "|")
	parts := strings.Split(line, "|")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

// skillLabels maps skill graph names to the labels used in the table when
// they differ. Other names are used as they are.
var skillLabels = map[string][]string{
	"javascript": {"JavaScript (Node.js)"},
	"typescript": {"TypeScript (Node.js)"},
	"node.js":    {"TypeScript (Node.js)", "JavaScript (Node.js)"},
	"golang":     {"Go"},
	"c#":         {"C# (.NET)"},
	".net":       {"C# (.NET)"},
	".net core":  {"C# (.NET)"},
	"c++":        {"C / C++"},
}

// Labels returns the table labels that a skill name stands for, or nil if
// the skill is not a language in the table.
func (t *Table) Labels(skill string) []string {
	if t == nil {
		return nil
	}
	if ls, ok := skillLabels[strings.ToLower(skill)]; ok {
		return ls
	}
	for l := range t.labels {
		if strings.EqualFold(l, skill) {
			return []string{l}
		}
	}
	return nil
}

// IsHomeStack reports whether skill names a row of the table.
func (t *Table) IsHomeStack(skill string) bool {
	for _, l := range t.Labels(skill) {
		if _, ok := t.rows[l]; ok {
			return true
		}
	}
	return false
}

// Tier returns how far target is from the home skill. It is Unknown when
// either is not in the table or the table does not rate the pair. When a
// name maps to several labels, the closest rating wins.
func (t *Table) Tier(home, target string) Tier {
	best := Unknown
	for _, h := range t.Labels(home) {
		row, ok := t.rows[h]
		if !ok {
			continue
		}
		for _, l := range t.Labels(target) {
			if tier, ok := row[l]; ok && (best == Unknown || tier < best) {
				best = tier
			}
		}
	}
	return best
}
