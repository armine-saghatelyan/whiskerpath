package cat

import (
	"reflect"
	"testing"
	"time"
)

func TestMoodAt(t *testing.T) {
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		name    string
		last    time.Time
		hasLast bool
		want    Mood
	}{
		{"no completion yet", time.Time{}, false, Mood{}},
		{"just now", now, true, Mood{}},
		{"two days ago", now.Add(-48 * time.Hour), true, Mood{}},
		{"one minute short of three days", now.Add(-SleepAfter + time.Minute), true, Mood{}},
		{"exactly three days", now.Add(-SleepAfter), true, Mood{Sleeping: true, FadedPaws: true}},
		{"ten days ago", now.Add(-240 * time.Hour), true, Mood{Sleeping: true, FadedPaws: true}},
		{"clock skew into the future", now.Add(time.Hour), true, Mood{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := MoodAt(tt.last, tt.hasLast, now); got != tt.want {
				t.Fatalf("MoodAt = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestSprites(t *testing.T) {
	if WalkFrames() < 3 {
		t.Fatalf("need at least 3 walk frames, have %d", WalkFrames())
	}
	for i := 0; i < WalkFrames(); i++ {
		for j := i + 1; j < WalkFrames(); j++ {
			if reflect.DeepEqual(Walk(i), Walk(j)) {
				t.Errorf("walk frames %d and %d are identical", i, j)
			}
		}
	}
	if !reflect.DeepEqual(Walk(-1), Walk(WalkFrames()-1)) {
		t.Error("Walk should wrap negative frames")
	}
	all := [][]string{Stand(false), Stand(true), Curled()}
	for i := 0; i < WalkFrames(); i++ {
		all = append(all, Walk(i))
	}
	for _, s := range all {
		if len(s) < 2 {
			t.Errorf("sprite %q should be multi-line", s)
		}
		for _, line := range s {
			for _, r := range line {
				if r < 0x20 || r > 0x7e {
					t.Errorf("sprite line %q has non-ASCII rune %q", line, r)
				}
			}
		}
	}
	if Zzz(2) != "z z z" {
		t.Errorf("Zzz(2) = %q", Zzz(2))
	}
}
