package motion

import "time"

// Settings belong to the host. Effective never mutates the user's choices.
type Settings struct {
	Enabled                                                       bool
	CaretSlide, CaretBreath, Selection, Markers, Headings, Scroll bool
	// CaretFast has a sliding caret keep up with fast typing.
	CaretFast bool
}

func DefaultSettings() Settings {
	return Settings{Enabled: true, CaretSlide: true, CaretBreath: true, Selection: true, Markers: true, Headings: true, Scroll: true}
}

func (s Settings) Effective(reduced bool) Settings {
	if reduced || !s.Enabled {
		return Settings{}
	}
	return s
}

// CaretPace is about how long a sliding caret takes to where it goes.
func (s Settings) CaretPace() time.Duration {
	if s.CaretFast {
		return CaretFastDuration
	}
	return CaretDuration
}

const (
	MarkerDuration  = 120 * time.Millisecond
	HeadingDuration = 180 * time.Millisecond
	ScrollDuration  = 145 * time.Millisecond
	CaretDuration   = 105 * time.Millisecond
	// CaretFastDuration is Incipit's for its fast caret.
	CaretFastDuration = 45 * time.Millisecond
	// SelectionDuration is about how long a selection's edges take to where
	// they go: Incipit's, close behind the caret at its head.
	SelectionDuration = 120 * time.Millisecond
	GuideDuration     = 200 * time.Millisecond
	// OutlineDuration is how long the outline's ticks take to grow under
	// the pointer, and its card to show and follow: Incipit's MotionQuick.
	OutlineDuration = 90 * time.Millisecond
	// ReflowDuration is about how long a line that loses a row of wrapping,
	// as its markers hide, takes to close the room it leaves: Incipit's
	// layout settle (components.MotionPanel).
	ReflowDuration = 280 * time.Millisecond
)

// Transition interpolates a single value with cubic ease-out. The zero
// value takes its first target immediately, including on a restored view.
type Transition struct {
	start        time.Time
	from, target float32
	duration     time.Duration
	ready        bool
}

// Shift moves the transition's start and target by d, as the value it
// eases is measured from something that moved.
func (t *Transition) Shift(d float32) { t.from, t.target = t.from+d, t.target+d }

func (t *Transition) Step(target float32, now time.Time, duration time.Duration, animate bool) (float32, bool) {
	if !t.ready || !animate || duration <= 0 {
		*t = Transition{ready: true, from: target, target: target}
		return target, false
	}
	value := t.target
	if t.duration > 0 {
		remaining := 1 - float32(now.Sub(t.start))/float32(t.duration)
		if remaining <= 0 {
			t.duration = 0
		} else {
			remaining = min(1, remaining)
			value = t.target + (t.from-t.target)*remaining*remaining*remaining
		}
	}
	if target != t.target {
		t.from, t.target, t.start, t.duration = value, target, now, duration
		if value == target {
			t.duration = 0
		}
	}
	return value, t.duration > 0
}
