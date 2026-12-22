package motion

import (
	"testing"
	"time"
)

// A glide retargeted every 32 ms, as key repeat deleting line after line
// moves the page's destination, keeps its speed from frame to frame, never
// passes a destination it is closing on, and lands.
func TestGlideHandsItsSpeedOver(t *testing.T) {
	now := time.Unix(10, 0)
	var g Glide
	pos, target := float32(1000), float32(1000)
	var step float32
	frame := 16 * time.Millisecond
	for i := range 40 {
		if i%2 == 0 && i < 24 {
			target -= 31
			g.To(pos, target, now)
		}
		now = now.Add(frame)
		next, moving := g.Step(pos, now, true)
		if !moving {
			t.Fatalf("frame %d: stopped at %v short of %v", i, next, target)
		}
		d := next - pos
		if i > 0 && abs(d-step) > 4 {
			t.Fatalf("frame %d: speed jumped from %v to %v a frame", i, step, d)
		}
		if next < target-0.01 {
			t.Fatalf("frame %d: overshot %v to %v", i, target, next)
		}
		pos, step = next, d
	}
	for range 100 {
		now = now.Add(frame)
		var moving bool
		if pos, moving = g.Step(pos, now, true); !moving {
			break
		}
	}
	if g.Moving() || pos != target {
		t.Fatal("did not land", pos, target)
	}
}

// Without motion a glide lands at once, and a cancelled one stays put.
func TestGlideLandsAtOnceWithoutMotion(t *testing.T) {
	now := time.Unix(10, 0)
	var g Glide
	g.To(0, 300, now)
	if p, moving := g.Step(0, now.Add(16*time.Millisecond), false); p != 300 || moving || g.Moving() {
		t.Fatal(p, moving)
	}
	g.To(300, 0, now)
	p, _ := g.Step(300, now.Add(50*time.Millisecond), true)
	g.Cancel()
	if q, moving := g.Step(p, now.Add(100*time.Millisecond), true); q != p || moving {
		t.Fatal(q, p, moving)
	}
}

// Shifting a spring or a glide moves it with the text under it: it goes on
// at the same speed toward the target moved as far.
func TestShiftKeepsTheMotion(t *testing.T) {
	now := time.Unix(10, 0)
	a, b := NewSpring(0, now), NewSpring(0, now)
	a.Step(100, now, Frequency(CaretDuration))
	b.Step(100, now, Frequency(CaretDuration))
	now = now.Add(32 * time.Millisecond)
	a.Step(100, now, Frequency(CaretDuration))
	b.Step(100, now, Frequency(CaretDuration))
	b.Shift(-30)
	now = now.Add(16 * time.Millisecond)
	if x, y := a.Step(100, now, Frequency(CaretDuration)), b.Step(70, now, Frequency(CaretDuration)); abs(x-30-y) > 0.001 {
		t.Fatal(x, y)
	}
	var g Glide
	g.To(0, 300, now)
	g.Shift(-30)
	if g.Target() != 270 {
		t.Fatal(g.Target())
	}
}

// Settling at rest moves only what is outside the range; on its way, a
// glide coasts ahead at its speed instead of finishing or stopping short.
func TestGlideSettles(t *testing.T) {
	now := time.Unix(10, 0)
	var g Glide
	if g.Settle(50, 0, 100, now); g.Moving() {
		t.Fatal("moved within its range")
	}
	if g.Settle(-80, 0, 100, now); !g.Moving() || g.Target() != 0 {
		t.Fatal("did not go back in", g.Target())
	}
	g = Glide{}
	g.To(0, 1000, now)
	now = now.Add(48 * time.Millisecond)
	before, _ := g.Step(0, now, true)
	_, speed, _ := g.at(now)
	g.Settle(before, 0, 600, now)
	if p, v, _ := g.at(now); abs(p-before) > 0.01 || abs(v-speed) > 1 {
		t.Fatalf("at %v and %v a second, from %v and %v", p, v, before, speed)
	}
	if g.Target() <= before || g.Target() > 600 {
		t.Fatal("coasts to", g.Target())
	}
}
