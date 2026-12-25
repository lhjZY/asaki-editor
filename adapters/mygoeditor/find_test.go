package mygoeditor

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lhjZY/asaki-editor"
)

// inView tells whether the selection's line is wholly on the page.
func inView(v *testView) bool {
	r := v.layout.caret(v.visual(v.Selection().Caret()))
	y := r.Y + v.top - v.scroll
	return y >= 0 && y+r.H <= v.height
}

func TestFindBringsTheMatchInView(t *testing.T) {
	text := "潮水\n" + strings.Repeat("文字\n", 60) + "潮水\n" + strings.Repeat("文字\n", 60) + "潮水"
	for _, typewriter := range []bool{false, true} {
		v, tt := newTester(t, text, 800, 500)
		c := v.Settings()
		c.Writing.Typewriter = typewriter
		v.SetSettings(c)
		v.Engine.Select(0, 0)
		land(tt)
		v.Engine.Find("潮水")
		land(tt)
		for i, want := range []int{2, 3, 1} {
			tt.Key(ui.Cmd, ui.KeyG)
			land(tt)
			if got := v.Engine.Found().Current; got != want || !inView(v) {
				t.Fatalf("typewriter %v, step %d: on %d, in view %v", typewriter, i, got, inView(v))
			}
		}
		// The hand moves the page away; the only way on is back in view.
		tt.Scroll(ui.Point{X: 400, Y: 250}, 0, 1500)
		land(tt)
		if inView(v) {
			t.Fatal("not scrolled away")
		}
		tt.Key(ui.Cmd|ui.Shift, ui.KeyG)
		land(tt)
		if v.Engine.Found().Current != 3 || !inView(v) {
			t.Fatal(v.Engine.Found(), inView(v))
		}
	}
}

// One match, gone to again, comes back in view though the selection stays.
func TestFindOnlyMatchComesBack(t *testing.T) {
	v, tt := newTester(t, "潮水\n"+strings.Repeat("文字\n", 100), 800, 500)
	v.Engine.Find("潮水")
	land(tt)
	tt.Scroll(ui.Point{X: 400, Y: 250}, 0, 1500)
	land(tt)
	v.Engine.FindNext(1)
	land(tt)
	if !inView(v) {
		t.Fatal(v.scroll)
	}
}

// ambers are the runs of amber along the first line: where each starts and
// ends, and how much of it there is.
func ambers(v *testView, tt *ui.Tester) (runs [][3]int) {
	img := tt.Image()
	r := v.layout.caret(0)
	in := false
	for x := range img.Rect.Dx() {
		n := 0
		for y := int(r.Y + v.top); y < int(r.Y+v.top+r.H); y++ {
			if c, _, b, _ := img.At(x, y).RGBA(); c > b+0x2000 {
				n++
			}
		}
		if n > 0 && !in {
			runs = append(runs, [3]int{x, x, 0})
		}
		if in = n > 0; in {
			last := &runs[len(runs)-1]
			last[1], last[2] = x, last[2]+n
		}
	}
	return runs
}

func TestFindMarks(t *testing.T) {
	v, tt := newTester(t, "潮水涨落，潮水不息", 800, 300)
	v.Engine.Select(0, 0)
	land(tt)
	if got := ambers(v, tt); len(got) != 0 {
		t.Fatal("marked with nothing to find", got)
	}
	v.Engine.Find("潮水")
	tt.Frame()
	flash := ambers(v, tt)
	tt.Advance(time.Second)
	rest := ambers(v, tt)
	// The one the find is on is filled, the other underlined.
	if len(rest) != 2 || rest[0][2] <= 4*rest[1][2] || len(flash) != 2 {
		t.Fatal(flash, rest)
	}
	// What an input method composes before them moves them along.
	v.Engine.Select(0, 0)
	land(tt)
	rest = ambers(v, tt)
	tt.Compose("nihao", 5)
	land(tt)
	composed := ambers(v, tt)
	if len(composed) != 2 || composed[0][0] < rest[0][0]+20 || composed[1][0]-rest[1][0] != composed[0][0]-rest[0][0] {
		t.Fatal(rest, composed)
	}
	v.Cancel()
	v.Engine.EndFind()
	land(tt)
	if got := ambers(v, tt); len(got) != 0 {
		t.Fatal("still marked", got)
	}
}

func TestFindKeyWithNothingToFind(t *testing.T) {
	v, tt := newTester(t, "文字", 800, 300)
	was := v.Engine.Selection()
	tt.Key(ui.Cmd, ui.KeyG)
	if v.Engine.Selection() != was || v.Engine.Text() != "文字" {
		t.Fatal(v.Engine.Selection())
	}
	v.recent = nil
	v.Engine.Find("文")
	tt.Frame()
	var kinds []editor.EventKind
	for _, ev := range v.recent {
		kinds = append(kinds, ev.Kind)
	}
	if len(kinds) != 2 || kinds[1] != editor.FindChanged {
		t.Fatal(kinds)
	}
}
