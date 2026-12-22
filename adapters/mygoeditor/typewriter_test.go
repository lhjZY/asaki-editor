package mygoeditor

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lhjZY/asaki-editor/motion"
)

// turning is where the text stood on screen, frame by frame, from before
// typewriter mode turned until the page rested.
type turning []float32

func turn(v *testView, tt *ui.Tester, on bool, frames int) turning {
	place := func() float32 { return v.top - v.scroll }
	path := turning{place()}
	c := v.Settings()
	c.Writing.Typewriter = on
	v.SetSettings(c)
	for range frames {
		tt.Frame()
		path = append(path, place())
	}
	return path
}

// step is the most the text moved in a frame; back the most it moved
// against its way.
func (p turning) step() (step, back float32) {
	way := p[len(p)-1] - p[0]
	for i := 1; i < len(p); i++ {
		d := p[i] - p[i-1]
		step = max(step, abs(d))
		if d*way < 0 {
			back = max(back, abs(d))
		}
	}
	return step, back
}

const landed = int(motion.ViewportGlide * 3 / 2 / (16 * time.Millisecond))

// Turning typewriter mode on or off glides the text from where it is: it
// makes room above the first line without the page jumping by that room
// first. On, the caret's line lands in the middle, from any distance; off,
// the text stays, but for a page left past its end, which glides back.
func TestTypewriterTurnsSmoothly(t *testing.T) {
	long := longNote(300)
	mid := len(long)/2 + strings.Index(long[len(long)/2:], "\n")
	for _, c := range []struct {
		name  string
		text  string
		at    int     // the caret
		y     float32 // the page's offset first
		stays bool    // turned off, the text stays where it is
	}{
		{"top", long, 0, 0, false},
		{"middle", long, mid, -1, true},
		{"end", long, len(long), -1, false},
		{"far from the caret", long, mid, 0, true},
		{"one line", "短行", 0, 0, false},
		{"empty", "", 0, 0, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			v := newPage(c.text)
			tt := ui.NewTester(v.host, 900, 700)
			if !v.Engine.Select(c.at, c.at) && v.Engine.Selection().Head != c.at {
				t.Fatal("caret not placed")
			}
			v.follow = true
			tt.Frame()
			settle(tt)
			if c.y >= 0 {
				v.SetScrollOffset(c.y)
				tt.Frame()
			}
			caret := func() float32 {
				r := v.layout.caret(v.visual(v.Selection().Caret()))
				return r.Y + r.H/2 + v.top - v.scroll
			}
			for _, on := range []bool{true, false, true} {
				p := turn(v, tt, on, landed+5)
				way := abs(p[len(p)-1] - p[0])
				step, back := p.step()
				t.Logf("on %v: way %.1f, step %.1f, back %.2f", on, way, step, back)
				// The glide's first frame takes about an eighth of its way.
				if step > way*0.14+0.5 || back > 0.01 {
					t.Errorf("on %v: moved %.1f in a frame and %.1f back, of %.1f", on, step, back, way)
				}
				if v.scrolling || v.astray {
					t.Errorf("on %v: still moving", on)
				}
				if on && abs(caret()-v.height/2) > 1 {
					t.Errorf("the caret's line is at %v, not in the middle", caret())
				}
				if !on {
					limit := max(0, v.layout.height+2*v.top-v.height)
					if v.scroll < 0 || v.scroll > limit {
						t.Errorf("rests at %v, outside 0 to %v", v.scroll, limit)
					}
					if y := caret(); y < 0 || y > v.height {
						t.Errorf("the caret is out of view at %v", y)
					}
					if c.stays && way > 0.01 {
						t.Errorf("the text moved by %v", way)
					}
				}
			}
		})
	}
}

// Turned again on its way, the page keeps its speed; and the hand takes
// it over where it is.
func TestTypewriterTurnedOnItsWay(t *testing.T) {
	v := newPage(strings.Repeat("短行\n", 200))
	v.Engine.Select(0, 0)
	tt := ui.NewTester(v.host, 900, 700)
	tt.Frame()
	settle(tt)
	var path turning
	for i := range 6 {
		p := turn(v, tt, i%2 == 0, 5)
		path = append(path, p[min(1, len(path)):]...)
	}
	for i := 2; i < len(path)-1; i++ {
		if d := path[i] - path[i-1]; abs(d) > 45 {
			t.Fatalf("frame %d moved %v: %v", i, d, path)
		}
	}
	tt.Advance(2 * motion.ViewportGlide)
	if v.scroll != 0 || v.scrolling {
		t.Fatalf("off, rests at %v", v.scroll)
	}
	turn(v, tt, true, landed)
	turn(v, tt, false, 3)
	at := v.top - v.scroll
	if v.scroll >= 0 {
		t.Fatal("nothing to take over", v.scroll)
	}
	tt.Scroll(ui.Point{X: 300, Y: 300}, 0, 10)
	tt.Frame()
	if d := abs(v.top - v.scroll - at); d > 120 {
		t.Errorf("the hand moved the text by %v", d)
	}
	if v.ScrollOffset() < 0 {
		t.Error("the host reads an offset above the top")
	}
	tt.Advance(time.Second)
	if v.scroll < 0 || v.scrolling {
		t.Errorf("rests at %v", v.scroll)
	}
}

// With less motion, or scrolling still, the page turns at once.
func TestTypewriterTurnsAtOnceWithoutMotion(t *testing.T) {
	v := newPage(strings.Repeat("短行\n", 200))
	v.options.Scroll = false
	tt := ui.NewTester(v.host, 900, 700)
	tt.Frame()
	for _, on := range []bool{true, false} {
		p := turn(v, tt, on, 5)
		if p[1] != p[5] || p[0] == p[1] || v.scrolling {
			t.Errorf("on %v: %v", on, p)
		}
	}
}
