package mygoeditor

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/lhjZY/asaki-editor/motion"
)

// followPage is a page of short lines, the caret at the end and at rest.
func followPage(t *testing.T, lines int) (*testView, *ui.Tester) {
	t.Helper()
	v, tt := newTester(t, strings.Repeat("一行文字\n", lines)+"末", 900, 400)
	settle(tt)
	return v, tt
}

// Composing right after Enter on the last line in view, the page goes on
// gliding as it does after typing, and the input method's candidates stay
// with the caret's line on every frame.
func TestComposingGlidesThePage(t *testing.T) {
	for _, typewriter := range []bool{false, true} {
		run := func(write func(*ui.Tester)) (*testView, burst) {
			v, tt := followPage(t, 60)
			c := v.Settings()
			c.Writing.Typewriter = typewriter
			v.SetSettings(c)
			tt.Frame()
			settle(tt)
			b := burst{scroll: []float32{v.scroll}}
			note := func() {
				b.scroll = append(b.scroll, v.scroll)
				box, _, ok := v.BoundsForRange(v.Selection().Range)
				line := v.layout.caret(v.visual(v.Selection().Caret()))
				if want := line.Y + v.top - v.scroll; !ok || abs(box.Y-want) > 0.01 {
					t.Fatalf("typewriter %v: candidates at %v, the caret's line at %v", typewriter, box.Y, want)
				}
			}
			tt.Key(0, ui.KeyEnter)
			note()
			tt.Frame()
			note()
			write(tt)
			note()
			for range 90 {
				tt.Frame()
				note()
			}
			return v, b
		}
		typed, a := run(func(tt *ui.Tester) { tt.Type("s") })
		composed, b := run(func(tt *ui.Tester) { tt.Compose("s", 1) })
		t.Logf("typewriter %v: typing step %.2f, composing step %.2f", typewriter, a.step(), b.step())
		if b.step() > a.step()+0.5 {
			t.Errorf("typewriter %v: composing moved the page %.1f in a frame, typing %.1f", typewriter, b.step(), a.step())
		}
		if composed.scroll != typed.scroll || composed.scrolling {
			t.Errorf("typewriter %v: composing rests at %v, typing at %v", typewriter, composed.scroll, typed.scroll)
		}
	}
}

// Composing with the caret scrolled out of view after a pause, the page
// glides back to it, and the candidates stay inside the view on the way.
func TestComposingOutOfViewKeepsItsCandidates(t *testing.T) {
	for _, dy := range []float32{-900, 900} {
		v, tt := followPage(t, 200)
		if dy > 0 {
			v.Engine.Select(0, 0)
			tt.Frame()
			settle(tt)
		}
		v.scrollBy(ui.ScrollEvent{DY: dy, Precise: true})
		tt.Frame()
		from := v.scroll
		v.now = v.now.Add(-5 * time.Second) // no frame since
		v.SetMarkedText(nil, "ni", ui.TextInputRange{Start: 2, End: 2})
		v.BoundsForRange(v.Selection().Range)
		tt.Frame()
		if d := abs(v.scroll - from); d == 0 || d > 200 {
			t.Fatalf("the page moved %v in its first frame", d)
		}
		for range 90 {
			box, _, ok := v.BoundsForRange(v.Selection().Range)
			if !ok || box.Y < 0 || box.Y+box.H > v.height {
				t.Fatalf("candidates at %v, shown %v", box, ok)
			}
			tt.Frame()
		}
		box, _, _ := v.BoundsForRange(v.Selection().Range)
		line := v.layout.caret(v.visual(v.Selection().Caret()))
		if v.scrolling || abs(box.Y-(line.Y+v.top-v.scroll)) > 0.01 {
			t.Fatalf("candidates at %v, the caret's line at %v", box.Y, line.Y+v.top-v.scroll)
		}
	}
	// Scrolled away by hand, text out of view has no box.
	v, tt := followPage(t, 200)
	v.scrollBy(ui.ScrollEvent{DY: -900, Precise: true})
	tt.Frame()
	if _, _, ok := v.BoundsForRange(v.Selection().Range); ok {
		t.Fatal("a box for text out of view")
	}
}

// A jump of many screens glides like any other: the caret goes ahead and
// the page after it, so what is on screen moves one way and never lands
// at once.
func TestFarJumpGlides(t *testing.T) {
	v, tt := followPage(t, 300)
	far := v.scroll
	if far < 4*v.height {
		t.Fatal("not many screens", far)
	}
	press(tt, moveDocStart, false)
	if v.scroll < far-v.height*2 || !v.glide.Moving() {
		t.Fatalf("the page went from %v to %v at once", far, v.scroll)
	}
	last := v.scroll
	for range 90 {
		tt.Frame()
		if v.scroll > last+0.01 {
			t.Fatalf("the page turned back from %v to %v", last, v.scroll)
		}
		last = v.scroll
	}
	if v.scroll != 0 || v.scrolling {
		t.Fatal("not at the top", v.scroll)
	}
}

// Another document is no jump in this one: it stands where its caret is
// from its first frame.
func TestLoadedDocumentStandsAtOnce(t *testing.T) {
	v, tt := followPage(t, 300)
	v.Engine.Load("短\n文")
	tt.Frame()
	if v.scroll != 0 || v.scrolling {
		t.Fatal("gliding into another document", v.scroll)
	}
	// And the next jump glides again.
	v.Engine.Load(strings.Repeat("一行文字\n", 300))
	v.Engine.Select(0, 0)
	tt.Frame()
	settle(tt)
	press(tt, moveDocEnd, false)
	if !v.glide.Moving() {
		t.Fatal("the jump after a load did not glide")
	}
}

// Extending a selection, its edge stays close behind the caret at its
// head.
func TestSelectionKeepsUpWithTheCaret(t *testing.T) {
	text := strings.Repeat("字", 30)
	v, tt := newTester(t, text, 900, 400)
	v.Engine.Select(0, 0)
	tt.Frame()
	settle(tt)
	v.Engine.Select(0, len("字"))
	tt.Frame()
	settle(tt)
	start := v.caret.Value()[0]
	v.Engine.Select(0, len(text)/2)
	var lead float32
	for range 40 {
		tt.Frame()
		boxes := v.highlight.Rows()
		if len(boxes) != 1 {
			t.Fatal(boxes)
		}
		lead = max(lead, v.caret.Value()[0]-boxes[0][0]-boxes[0][2])
	}
	travel := v.caret.Value()[0] - start
	t.Logf("the caret leads by %.1f of %.1f", lead, travel)
	if travel < 100 || lead > travel/8 {
		t.Errorf("the caret ran %.1f ahead of the selection over %.1f", lead, travel)
	}
}

// What the writer does shows the caret solid again even when nothing
// changes; the pointer moving over the text does not.
func TestActionsShowTheCaretSolid(t *testing.T) {
	v, tt := followPage(t, 2)
	faint := func() {
		t.Helper()
		for range 200 {
			tt.Frame()
			if motion.CaretOpacity(v.activity, v.now) < 0.5 {
				return
			}
		}
		t.Fatal("never faint")
	}
	solid := func() bool { return motion.CaretOpacity(v.activity, v.now) == 1 }
	end := at(t, v, v.Engine.Len())
	for _, c := range []struct {
		name string
		do   func()
		want bool
	}{
		{"right at the end", func() { press(tt, moveRight, false) }, true},
		{"redo with nothing to redo", func() { tt.Command("redo") }, true},
		{"a click where the caret is", func() { tt.Press(end, 0); tt.Release(end); tt.Frame() }, true},
		{"the pointer moving", func() { tt.MoveTo(ui.Point{X: 300, Y: 300}); tt.Frame() }, false},
		{"time passing", func() { tt.Advance(16 * time.Millisecond) }, false},
	} {
		faint()
		c.do()
		if solid() != c.want {
			t.Errorf("%s: solid %v, want %v", c.name, solid(), c.want)
		}
	}
}
