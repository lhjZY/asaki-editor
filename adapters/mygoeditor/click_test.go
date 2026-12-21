package mygoeditor

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/lhjZY/asaki-editor/motion"
	"github.com/lhjZY/asaki-editor/settings"
)

// clickPage opens text in a 900×700 window with the caret at caret,
// settled, typewriter mode as asked.
func clickPage(t *testing.T, text string, typewriter bool, caret int) (*testView, *ui.Tester) {
	t.Helper()
	v := newPage(text)
	c := settings.Default()
	c.Writing.Typewriter = typewriter
	v.SetSettings(c)
	tt := ui.NewTester(v.host, 900, 700)
	v.Engine.Clock = v.ctx.Now
	if !v.Engine.Select(caret, caret) {
		t.Fatal("no caret at", caret)
	}
	v.follow = true
	tt.Frame()
	settle(tt)
	return v, tt
}

// lineTop is where the line holding byte offset off stands on screen.
func lineTop(v *testView, off int) float32 {
	return v.layout.caret(v.visual(v.Engine.UTF16Offset(off))).Y + v.top - v.scroll
}

// clicked is what a click drew, frame by frame from the press: the page's
// offset and where the clicked line stood on screen.
type clicked struct {
	burst
	line []float32
}

// clickAt clicks p with clicks presses and mods held, and records the
// press, the release and the frames after it.
func clickAt(v *testView, tt *ui.Tester, p ui.Point, clicks int, mods ui.Modifiers, frames int) clicked {
	idx, _ := v.hit(p)
	off := v.Engine.ByteOffset(idx)
	var c clicked
	record := func() {
		c.scroll = append(c.scroll, v.scroll)
		c.caret = append(c.caret, v.caret.Value()[1]+v.top-v.scroll)
		c.line = append(c.line, lineTop(v, off))
	}
	// Holding the modifiers draws a frame of its own.
	tt.HoldModifiers(mods)
	record()
	tt.PressButton(p, 0, clicks)
	record()
	tt.ReleaseButton(p, 0)
	record()
	for range frames {
		tt.Frame()
		record()
	}
	tt.HoldModifiers(0)
	return c
}

// drift is the most the clicked line moved on screen from where it stood
// at the press.
func (c clicked) drift() float32 {
	var most float32
	for _, y := range c.line {
		most = max(most, abs(y-c.line[0]))
	}
	return most
}

// A click is a glance, as in Incipit: wherever it lands, near an edge,
// in typewriter mode, as a double or triple click or a Shift-click, the
// page does not move and the clicked line stays under the pointer.
func TestClickMovesNoPage(t *testing.T) {
	text := longNote(300)
	mid := strings.Index(text[len(text)/2:], "\n") + len(text)/2
	for _, c := range []struct {
		name       string
		typewriter bool
		y          float32
		clicks     int
		mods       ui.Modifiers
	}{
		{"inside", false, 300, 1, 0},
		{"bottom edge", false, 690, 1, 0},
		{"top edge", false, 12, 1, 0},
		{"typewriter", true, 150, 1, 0},
		{"typewriter bottom", true, 660, 1, 0},
		{"double", false, 640, 2, 0},
		{"triple", false, 40, 3, 0},
		{"shift", false, 680, 1, ui.Shift},
	} {
		v, tt := clickPage(t, text, c.typewriter, mid)
		got := clickAt(v, tt, ui.Point{X: 300, Y: c.y}, c.clicks, c.mods, 40)
		t.Logf("%s: step %.2f, drift %.2f", c.name, got.step(), got.drift())
		if s, d := got.step(), got.drift(); s > 0.01 || d > 0.01 {
			t.Errorf("%s: the page moved up to %.2f a frame, the clicked line %.2f", c.name, s, d)
		}
		if v.caret.Moving() {
			t.Errorf("%s: caret still gliding", c.name)
		}
	}
}

// wrapsWithMarkers is a line made by grow that wraps one row more while
// the caret, back bytes from its end, shows its markers.
func wrapsWithMarkers(t *testing.T, back int, grow func(n int) string) string {
	t.Helper()
	for n := 5; n < 200; n++ {
		line := grow(n)
		v := newPage(line + "\n尾")
		tt := ui.NewTester(v.host, 900, 700)
		tt.Frame()
		hidden := v.layout.rows[0].height
		v.Engine.Select(len(line)-back, len(line)-back)
		tt.Frame()
		settle(tt)
		if v.layout.rows[0].height > hidden {
			return line
		}
	}
	t.Fatal("no line wraps on its markers")
	return ""
}

// Clicking below a line whose markers then hide, and which wraps one row
// shorter for it, leaves the clicked line where it was under the pointer;
// the room the line above leaves closes over a few frames, never a row in
// one. With less motion it closes at once, the clicked line still in place.
func TestClickHoldsTheLineAsTheLineAboveRewraps(t *testing.T) {
	filler := strings.Repeat("一行普通的正文。\n", 40)
	for _, c := range []struct {
		name string
		line string
		back int
	}{
		{"heading", wrapsWithMarkers(t, 0, func(n int) string { return "## " + strings.Repeat("标", n) }), 0},
		{"bold", wrapsWithMarkers(t, 2, func(n int) string { return strings.Repeat("正", n) + "**粗体**" }), 2},
	} {
		for _, reduce := range []bool{false, true} {
			text := filler + c.line + "\n" + filler
			at := len(filler) + len(c.line) - c.back
			v, tt := clickPage(t, text, false, at)
			tt.SetPreferences(ui.Preferences{ReduceMotion: reduce, TextScale: 1})
			tt.Frame()
			row := v.layout.rows[40]
			tall := row.height
			// A line a few below, under the pointer.
			below := len(filler) + len(c.line) + 1 + 3*len("一行普通的正文。\n")
			got := clickAt(v, tt, ui.Point{X: 300, Y: lineTop(v, below) + 10}, 1, 0, 40)
			if row.height >= tall {
				t.Fatalf("%s: the line did not wrap shorter", c.name)
			}
			step := got.step()
			t.Logf("%s, less motion %v: step %.2f, drift %.2f", c.name, reduce, step, got.drift())
			if d := got.drift(); d > 0.01 || !reduce && step > tall/4 {
				t.Errorf("%s, less motion %v: the clicked line drifted %.2f, the page moved up to %.2f a frame (row %.1f)", c.name, reduce, d, step, tall)
			}
			if v.moving || v.caret.Moving() {
				t.Errorf("%s: still moving", c.name)
			}
		}
	}
}

// A click while the page still glides after typing lets the glide land as
// it was going: it neither stops it nor jumps to its end.
func TestClickDuringAGlide(t *testing.T) {
	text := longNote(300)
	v, tt := clickPage(t, text, false, len(text))
	for range 3 {
		tt.Key(0, ui.KeyEnter)
	}
	if !v.glide.Moving() {
		t.Fatal("no glide")
	}
	got := clickAt(v, tt, ui.Point{X: 300, Y: 300}, 1, 0, 60)
	t.Logf("step %.2f, jerk %.2f", got.step(), got.jerk())
	if s, j := got.step(), got.jerk(); s > 12 || j > 2 {
		t.Errorf("the page moved up to %.2f a frame, its speed changed by %.2f", s, j)
	}
	if v.glide.Moving() || v.scrolling {
		t.Error("still gliding")
	}
}

// After a click, the next key brings the caret's line back to the middle
// in typewriter mode, gliding; an input method composing first leaves the
// page as it is until it commits.
func TestKeyAfterClickRecentres(t *testing.T) {
	text := longNote(300)
	mid := strings.Index(text[len(text)/2:], "\n") + len(text)/2
	v, tt := clickPage(t, text, true, mid)
	clickAt(v, tt, ui.Point{X: 300, Y: 150}, 1, 0, 10)
	before := v.scroll
	tt.Compose("ni", 2)
	tt.Frame()
	if v.scroll != before {
		t.Fatal("composing moved the page", before, v.scroll)
	}
	b := burst{scroll: []float32{v.scroll}}
	tt.Type("你")
	b.scroll = append(b.scroll, v.scroll)
	for range 50 {
		tt.Frame()
		b.scroll = append(b.scroll, v.scroll)
	}
	t.Logf("recentre step %.2f", b.step())
	if s := b.step(); s > 60 {
		t.Errorf("the page jumped %.1f in a frame", s)
	}
	tt.Advance(motion.ViewportGlide)
	caret := v.layout.caret(v.visual(v.Selection().Caret()))
	if y := caret.Y + v.top - v.scroll; abs(y-v.top) > 1 {
		t.Errorf("the caret's line stands at %v, not centred at %v", y, v.top)
	}
}
