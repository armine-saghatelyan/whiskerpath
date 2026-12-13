// Package cat holds the cat's sprites and the rules for when it sleeps.
package cat

import "time"

// SleepAfter is how long after the last completed step the cat falls
// asleep and its paw prints fade.
const SleepAfter = 3 * 24 * time.Hour

// Mood is how the cat looks right now.
type Mood struct {
	// Sleeping cats curl up with "z z z".
	Sleeping bool
	// FadedPaws dims the paw prints behind the cat.
	FadedPaws bool
}

// MoodAt returns the cat's mood given the date of the last completed step.
// With no completion yet the cat is awake and waiting at the start. A
// completion dated in the future (clock skew) counts as just now.
func MoodAt(last time.Time, hasLast bool, now time.Time) Mood {
	if !hasLast {
		return Mood{}
	}
	asleep := now.Sub(last) >= SleepAfter
	return Mood{Sleeping: asleep, FadedPaws: asleep}
}

// Sprites are drawn bottom-centred on the cat's spot. All lines use only
// single-width ASCII so they line up in any terminal.
var (
	walkFrames = [][]string{
		{` /\_/\ `, `( o.o )`, ` /   \ `},
		{` /\_/\ `, `( o.o )`, ` |   | `},
		{` /\_/\ `, `( o.o )`, ` \   / `},
	}
	standing = []string{` /\_/\ `, `( o.o )`, ` > ^ < `}
	napping  = []string{` /\_/\ `, `( -.- )`, ` > ^ < `}
	curled   = []string{`       `, ` .-"-. `, `(_-.-_)~`}
)

// WalkFrames is the number of walking animation frames.
func WalkFrames() int { return len(walkFrames) }

// Walk returns walking frame i (wrapping around).
func Walk(i int) []string { return walkFrames[((i%len(walkFrames))+len(walkFrames))%len(walkFrames)] }

// Stand returns the standing cat. sleepyFace shows closed eyes, used while
// the guide is napping.
func Stand(sleepyFace bool) []string {
	if sleepyFace {
		return napping
	}
	return standing
}

// Curled returns the cat curled up on a finished step (also its sleeping
// pose).
func Curled() []string { return curled }

// Zzz returns the snore bubble for animation frame i.
func Zzz(i int) string {
	return []string{"z", "z z", "z z z"}[((i%3)+3)%3]
}
