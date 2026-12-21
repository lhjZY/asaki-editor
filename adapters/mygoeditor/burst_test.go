package mygoeditor

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lhjZY/asaki-editor/motion"
	"github.com/lhjZY/asaki-editor/settings"
)

// burst is what a run of Backspaces drew, frame by frame: how far the page
// moved and where the caret stood on screen.
type burst struct {
	scroll, caret []float32
}

// backspaceBurst presses Backspace keys times, every frames frames: 2 is
// key repeat (32 ms apart), 5 a quick hand (80 ms). It records each frame.
func backspaceBurst(v *testView, tt *ui.Tester, keys, frames int) burst {
	var b burst
	record := func() {
		b.scroll = append(b.scroll, v.scroll)
		b.caret = append(b.caret, v.caret.Value()[1]+v.top-v.scroll)
	}
	record()
	for range keys {
		tt.Key(0, ui.KeyBackspace)
		record()
		for range frames - 1 {
			tt.Frame()
			record()
		}
	}
	return b
}

// step is the most the page moved in one frame.
func (b burst) step() float32 {
	var most float32
	for i := 1; i < len(b.scroll); i++ {
		most = max(most, abs(b.scroll[i]-b.scroll[i-1]))
	}
	return most
}

// jerk is the most the page's speed changed from one frame to the next,
// in DIPs a frame.
func (b burst) jerk() float32 {
	var most float32
	for i := 2; i < len(b.scroll); i++ {
		most = max(most, abs(b.scroll[i]-2*b.scroll[i-1]+b.scroll[i-2]))
	}
	return most
}

// recoil is the most the caret moved down the screen in one frame while
// Backspace took it up the text.
func (b burst) recoil() float32 {
	var most float32
	for i := 1; i < len(b.caret); i++ {
		most = max(most, b.caret[i]-b.caret[i-1])
	}
	return most
}

// endNote is a long note that ends in short lines, the caret at its end
// and the page scrolled to it, as a writer deleting what they just wrote.
func endNote(t *testing.T, c settings.Settings) (*testView, *ui.Tester, float32) {
	t.Helper()
	text := longNote(300) + strings.Repeat("短行\n", 20)
	v := newPage(text)
	v.SetSettings(c)
	tt := ui.NewTester(v.host, 900, 700)
	v.Engine.Clock = v.ctx.Now
	v.Engine.Select(len(text), len(text))
	v.follow = true
	tt.Frame()
	settle(tt)
	rows := v.layout.rows
	line := rows[len(rows)-1].top - rows[len(rows)-2].top
	if line < 20 {
		t.Fatal("line step", line)
	}
	return v, tt, line
}

// Deleting line after line at the end of a note, the page follows the
// text as it shortens by gliding, as Incipit's does, never by a whole line
// in one frame; and the caret, which glides in the text, is not thrown
// down the screen against its travel each time a line goes.
func TestBackspaceBurstGlidesThePage(t *testing.T) {
	for _, frames := range []int{2, 5} {
		for _, typewriter := range []bool{false, true} {
			c := settings.Default()
			c.Writing.Typewriter = typewriter
			v, tt, line := endNote(t, c)
			b := backspaceBurst(v, tt, 18, frames)
			t.Logf("every %d frames, typewriter %v: step %.2f, jerk %.2f, recoil %.2f", frames, typewriter, b.step(), b.jerk(), b.recoil())
			if s, j, r := b.step(), b.jerk(), b.recoil(); s > line/3 || j > line/6 || r > line/6 {
				t.Errorf("every %d frames, typewriter %v: the page moved up to %.1f a frame, its speed changed by %.1f, the caret recoiled %.1f (line %.1f)",
					frames, typewriter, s, j, r, line)
			}
			// It lands where the caret needs it, inside the text.
			tt.Advance(motion.ViewportGlide * 3 / 2)
			limit := max(0, v.layout.height+2*v.top-v.height)
			if v.scrolling || v.scroll > limit+0.01 || v.caret.Moving() {
				t.Errorf("typewriter %v: still moving or past the end: %v > %v", typewriter, v.scroll, limit)
			}
			if p := v.caret.Value()[1] + v.top - v.scroll; p < 0 || p > v.height {
				t.Errorf("typewriter %v: caret off screen at %v", typewriter, p)
			}
		}
	}
}

// In typewriter mode, key repeat deleting across lines in the middle of a
// note hands the page's speed from one line to the next instead of
// restarting an ease from each line.
func TestTypewriterBackspaceKeepsItsSpeed(t *testing.T) {
	text := strings.Repeat("短行\n", 300)
	v := newPage(text)
	c := settings.Default()
	c.Writing.Typewriter = true
	v.SetSettings(c)
	tt := ui.NewTester(v.host, 900, 700)
	v.Engine.Clock = v.ctx.Now
	at := len(text) / 2
	v.Engine.Select(at, at)
	v.follow = true
	tt.Frame()
	settle(tt)
	line := v.layout.rows[1].top - v.layout.rows[0].top
	b := backspaceBurst(v, tt, 18, 2)
	t.Logf("step %.2f, jerk %.2f, recoil %.2f", b.step(), b.jerk(), b.recoil())
	if j := b.jerk(); j > line/6 {
		t.Errorf("the page's speed changed by %.1f in a frame (line %.1f)", j, line)
	}
	tt.Advance(motion.ViewportGlide * 3 / 2)
	caret := v.layout.caret(v.visual(v.Selection().Caret()))
	if p := caret.Y + v.top - v.scroll; abs(p-v.top) > 1 {
		t.Errorf("the caret's line stands at %v, not centered at %v", p, v.top)
	}
}

// With less motion asked for, the page lands at once with each key, and
// the text and caret end as they do with motion.
func TestBackspaceBurstWithoutMotion(t *testing.T) {
	ends := map[bool][2]float32{}
	for _, reduce := range []bool{false, true} {
		v, tt, _ := endNote(t, settings.Default())
		tt.SetPreferences(ui.Preferences{ReduceMotion: reduce, TextScale: 1})
		tt.Frame()
		for range 9 {
			tt.Key(0, ui.KeyBackspace)
			if reduce && (v.scrolling || v.caret.Moving() || v.glide.Moving()) {
				t.Fatal("moving with less motion")
			}
		}
		tt.Advance(time.Second)
		ends[reduce] = [2]float32{v.scroll, v.caret.Value()[1]}
	}
	if ends[false] != ends[true] {
		t.Fatal("ends apart", ends)
	}
}

// A Backspace lays out again only the lines it changed, however long the
// note: the line it shortens, or the two it joins.
func TestBackspaceReshapesOnlyItsLines(t *testing.T) {
	v, tt, _ := endNote(t, settings.Default())
	v.Engine.Select(v.Engine.Len()/2, v.Engine.Len()/2)
	tt.Frame()
	settle(tt)
	for range 40 {
		before := make(map[*paragraph]*ui.TextLayout, len(v.layout.rows))
		for _, row := range v.layout.rows {
			before[row] = row.text
		}
		tt.Key(0, ui.KeyBackspace)
		reshaped := 0
		for _, row := range v.layout.rows {
			if text, ok := before[row]; !ok || text != row.text {
				reshaped++
			}
		}
		// Markers the caret enters or leaves fade over a few frames, each
		// shaping their own line again; nothing else is touched.
		if reshaped > 2 {
			t.Fatalf("one Backspace shaped %d of %d lines", reshaped, len(v.layout.rows))
		}
		tt.Frame()
	}
}
