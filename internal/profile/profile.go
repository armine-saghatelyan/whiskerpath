// Package profile stores the developer's name, goal, known skills and gap
// adjustments in data/profile.json.
package profile

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Levels a skill can be at, from least to most experienced.
var Levels = []string{"beginner", "intermediate", "advanced", "expert"}

// Skill is something the developer already knows.
type Skill struct {
	Name  string  `json:"name"`
	Level string  `json:"level"`
	Years float64 `json:"years"`
}

// Adjustments are manual changes to the gap list, kept by skill name.
type Adjustments struct {
	Added   []string `json:"added,omitempty"`
	Removed []string `json:"removed,omitempty"`
}

// Profile is the stored developer profile.
type Profile struct {
	Name   string      `json:"name"`
	Goal   string      `json:"goal"`
	Skills []Skill     `json:"skills"`
	Gap    Adjustments `json:"gap_adjustments"`
}

// ErrNoProfile is returned by Load when no profile has been saved yet.
var ErrNoProfile = errors.New("no profile yet: run `whiskerpath profile set`")

// LevelRank returns the position of level in Levels, or -1.
func LevelRank(level string) int {
	for i, l := range Levels {
		if l == level {
			return i
		}
	}
	return -1
}

// ParseSkill parses a "Name:level:years" flag value.
func ParseSkill(v string) (Skill, error) {
	parts := strings.Split(v, ":")
	if len(parts) < 3 {
		return Skill{}, fmt.Errorf("skill %q: want Name:level:years", v)
	}
	n := len(parts)
	name := strings.TrimSpace(strings.Join(parts[:n-2], ":"))
	level := strings.ToLower(strings.TrimSpace(parts[n-2]))
	if name == "" {
		return Skill{}, fmt.Errorf("skill %q: name is empty", v)
	}
	if LevelRank(level) < 0 {
		return Skill{}, fmt.Errorf("skill %q: level must be one of %s", v, strings.Join(Levels, ", "))
	}
	years, err := strconv.ParseFloat(strings.TrimSpace(parts[n-1]), 64)
	if err != nil || years < 0 || years > 60 {
		return Skill{}, fmt.Errorf("skill %q: years must be a number from 0 to 60", v)
	}
	return Skill{Name: name, Level: level, Years: years}, nil
}

// Upsert adds s, replacing any skill with the same name (ignoring case).
func (p *Profile) Upsert(s Skill) {
	for i := range p.Skills {
		if strings.EqualFold(p.Skills[i].Name, s.Name) {
			p.Skills[i] = s
			return
		}
	}
	p.Skills = append(p.Skills, s)
}

// Knows reports whether the profile lists a skill with this name.
func (p *Profile) Knows(name string) bool {
	for _, s := range p.Skills {
		if strings.EqualFold(s.Name, name) {
			return true
		}
	}
	return false
}

// AddGap records that name should be on the gap list.
func (p *Profile) AddGap(name string) {
	p.Gap.Removed = without(p.Gap.Removed, name)
	if !contains(p.Gap.Added, name) {
		p.Gap.Added = append(p.Gap.Added, name)
	}
}

// RemoveGap records that name should be left off the gap list.
func (p *Profile) RemoveGap(name string) {
	p.Gap.Added = without(p.Gap.Added, name)
	if !contains(p.Gap.Removed, name) {
		p.Gap.Removed = append(p.Gap.Removed, name)
	}
}

func contains(list []string, name string) bool {
	for _, s := range list {
		if strings.EqualFold(s, name) {
			return true
		}
	}
	return false
}

func without(list []string, name string) []string {
	out := list[:0:0]
	for _, s := range list {
		if !strings.EqualFold(s, name) {
			out = append(out, s)
		}
	}
	return out
}

// Load reads the profile at path.
func Load(path string) (*Profile, error) {
	var p Profile
	if err := ReadJSON(path, &p); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, ErrNoProfile
		}
		return nil, fmt.Errorf("load profile: %w", err)
	}
	return &p, nil
}

// Save writes the profile to path, creating its directory.
func Save(path string, p *Profile) error {
	if err := WriteJSON(path, p); err != nil {
		return fmt.Errorf("save profile: %w", err)
	}
	return nil
}

// ReadJSON decodes the JSON file at path into v.
func ReadJSON(path string, v any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("parse %s: %w", path, err)
	}
	return nil
}

// WriteJSON writes v as indented JSON to path via a temporary file, so a
// crash never leaves a half-written file behind.
func WriteJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("encode %s: %w", path, err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create data dir: %w", err)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o644); err != nil {
		return fmt.Errorf("write %s: %w", tmp, err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("replace %s: %w", path, err)
	}
	return nil
}
