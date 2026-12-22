package motion

import (
	"math"
	"time"
)

// ViewportGlide is about how long the page takes to glide to a new
// offset when it follows the caret.
const ViewportGlide = 650 * time.Millisecond

// glideSharpness sets how front-loaded a glide is: the larger, the harder
// the start and the longer the soft landing.
const glideSharpness = 7

// glideRate is the exponential's rate over ViewportGlide.
var glideRate = float32(glideSharpness * math.Ln2 / ViewportGlide.Seconds())

const (
	// A glide ends this close to rest, in DIPs and DIPs a second, or past
	// its deadline.
	glideSettle   = float32(0.25)
	glideStill    = float32(8)
	glideDeadline = 3 * ViewportGlide / 2
)

// Glide moves the page's offset toward a new one, the way Incipit's
// viewport follows its caret (internal/ui/motion/viewport.go). From rest
// it starts at once and lands softly. A new destination while it moves
// hands over the position and the speed of that instant, so a run of
// retargets, as key repeat deleting line after line, never restarts from
// zero speed or lurches:
//
//	x(t) = to + (lead + carry·t)·e^(-k·t)
//
// is the critically damped path through the start and the velocity
// handed over; it lands without overshoot. Time comes from the caller.
type Glide struct {
	moving          bool
	to, lead, carry float32
	started         time.Time
}

func (g *Glide) at(now time.Time) (float32, float32, bool) {
	// Asked before it started, it stands where it starts.
	elapsed := max(now.Sub(g.started), 0)
	t := float32(elapsed.Seconds())
	decay := float32(math.Exp(float64(-glideRate * t)))
	offset := (g.lead + g.carry*t) * decay
	velocity := (g.carry - glideRate*(g.lead+g.carry*t)) * decay
	if elapsed >= glideDeadline || abs(offset) < glideSettle && abs(velocity) < glideStill && elapsed > 0 {
		return g.to, 0, false
	}
	return g.to + offset, velocity, true
}

// To glides from current to target. A glide in flight hands over from
// where it is at now and at the speed it is going.
func (g *Glide) To(current, target float32, now time.Time) {
	if g.moving && g.to == target {
		return
	}
	lead, carry := current-target, float32(0)
	if g.moving {
		position, velocity, moving := g.at(now)
		lead = position - target
		if moving {
			carry = velocity + glideRate*lead
		}
	}
	*g = Glide{moving: true, to: target, lead: lead, carry: carry, started: now}
}

// Settle glides to where the page's speed would carry it, kept within low
// and high, as its destination stops applying: from rest it moves only
// into them.
func (g *Glide) Settle(current, low, high float32, now time.Time) {
	position, velocity := current, float32(0)
	if g.moving {
		position, velocity, _ = g.at(now)
	}
	target := max(low, min(position+velocity/glideRate, high))
	if g.moving || target != current {
		g.To(position, target, now)
	}
}

// Step is the glide's position at now and whether it still moves; with
// animate false it lands at once. A glide at rest returns current.
func (g *Glide) Step(current float32, now time.Time, animate bool) (float32, bool) {
	if !g.moving {
		return current, false
	}
	position, _, moving := g.at(now)
	if !animate {
		position, moving = g.to, false
	}
	g.moving = moving
	return position, moving
}

// Shift moves the glide's way by d, as the page under it moves, so it
// lands as far from what it was going to.
func (g *Glide) Shift(d float32) { g.to += d }

// Target is where the glide lands.
func (g *Glide) Target() float32 { return g.to }

// Moving reports a glide in flight.
func (g *Glide) Moving() bool { return g.moving }

// Cancel stops the glide where it is.
func (g *Glide) Cancel() { g.moving = false }
