package profile

import (
	"errors"
	"path/filepath"
	"reflect"
	"testing"
)

func TestParseSkill(t *testing.T) {
	tests := []struct {
		in      string
		want    Skill
		wantErr bool
	}{
		{"Golang:advanced:3", Skill{"Golang", "advanced", 3}, false},
		{" Node.js : Beginner : 0.5 ", Skill{"Node.js", "beginner", 0.5}, false},
		{"C#:expert:10", Skill{"C#", "expert", 10}, false},
		{"Golang:advanced", Skill{}, true},
		{"Golang:wizard:3", Skill{}, true},
		{"Golang:advanced:-1", Skill{}, true},
		{":advanced:1", Skill{}, true},
	}
	for _, tt := range tests {
		got, err := ParseSkill(tt.in)
		if (err != nil) != tt.wantErr {
			t.Errorf("ParseSkill(%q) error = %v, wantErr %v", tt.in, err, tt.wantErr)
			continue
		}
		if got != tt.want {
			t.Errorf("ParseSkill(%q) = %+v, want %+v", tt.in, got, tt.want)
		}
	}
}

func TestGapAdjustmentsAreExclusive(t *testing.T) {
	var p Profile
	p.AddGap("Docker")
	p.RemoveGap("docker")
	p.AddGap("Redis")
	want := Adjustments{Added: []string{"Redis"}, Removed: []string{"docker"}}
	if !reflect.DeepEqual(p.Gap, want) {
		t.Fatalf("Gap = %+v, want %+v", p.Gap, want)
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data", "profile.json")
	if _, err := Load(path); !errors.Is(err, ErrNoProfile) {
		t.Fatalf("Load missing = %v, want ErrNoProfile", err)
	}
	p := &Profile{Name: "Test Cat", Goal: "Learn Golang"}
	p.Upsert(Skill{"Python", "advanced", 4})
	p.Upsert(Skill{"python", "expert", 5})
	if err := Save(path, p); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !reflect.DeepEqual(got, p) || len(got.Skills) != 1 {
		t.Fatalf("round trip = %+v, want %+v", got, p)
	}
}
