package mygoeditor

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lhjZY/asaki-editor"
)

const (
	longCode = `fmt.Println("one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten", "eleven", "twelve")`
	wideNote = "前面一段。\n\n```go\n" + longCode + "\nx := 1\n" + longCode + "\n```\n\n后面一段。"
)

// wide opens wideNote where its code does not fit, the caret at the start.
func wide(t *testing.T) (*testView, *ui.Tester, func() *pan) {
	t.Helper()
	v, tt := newTester(t, wideNote, 640, 500)
	v.Engine.Select(0, 0)
	tt.Advance(time.Second)
	return v, tt, func() *pan { return v.layout.rows[3].pan }
}

// caretNow is the caret where it stands, in the window.
func caretNow(v *testView) ui.Rect {
	r, _, _ := v.BoundsForRange(v.Selection().Range)
	return r
}

func TestCodeLinesStayWhole(t *testing.T) {
	v, tt, block := wide(t)
	rows := v.layout.rows
	if len(rows[3].lines()) != 1 || rows[3].height != rows[4].height {
		t.Fatalf("a wide line took %d lines", len(rows[3].lines()))
	}
	if rows[2].pan != nil || rows[0].pan != nil || block() == nil || block() != rows[5].pan || block().most() <= 0 {
		t.Fatal("the block's rows do not share one scroll")
	}
	// The caret takes the block with it, to the line's end and back.
	line := rows[3].line
	v.Engine.Select(line.Start, line.Start)
	press(tt, moveLineEnd, false)
	tt.Advance(time.Second)
	if v.Engine.Selection().Head != line.Start+len(line.Text) || block().x != block().most() {
		t.Fatalf("at %d, scrolled %v of %v", v.Engine.Selection().Head, block().x, block().most())
	}
	if r := caretNow(v); r.X < v.left || r.X > v.left+block().room {
		t.Fatalf("the caret is at %v, out of the panel", r.X)
	}
	if at := v.caret.Value()[0]; at < 0 || at > block().room {
		t.Fatalf("the caret is drawn at %v", at)
	}
	tt.Type("//")
	tt.Advance(time.Second)
	if block().x != block().most() {
		t.Fatalf("typing left the block at %v of %v", block().x, block().most())
	}
	// ↑ and ↓ keep their place in the text through a line that is short.
	x := v.layout.caret(v.visual(v.Selection().Caret())).X + block().x
	tt.Key(0, ui.KeyDown)
	tt.Advance(time.Second)
	if block().x != 0 || v.Engine.Selection().Head != rows[4].line.Start+len(rows[4].line.Text) {
		t.Fatalf("on the short line: scrolled %v", block().x)
	}
	tt.Key(0, ui.KeyDown)
	tt.Advance(time.Second)
	if got := v.layout.caret(v.visual(v.Selection().Caret())).X + block().x; got < x-30 {
		t.Fatalf("under the long line at %v, was at %v", got, x)
	}
	press(tt, moveLineStart, false)
	tt.Advance(time.Second)
	if block().x != 0 {
		t.Fatalf("at the line's start, scrolled %v", block().x)
	}
	// Shorter, it needs no scroll any more.
	press(tt, moveLineEnd, false)
	tt.Advance(time.Second)
	for _, i := range []int{5, 3} {
		l := v.layout.rows[i].line
		v.Engine.Select(l.Start+4, l.Start+len(l.Text))
		tt.Key(0, ui.KeyBackspace)
	}
	tt.Advance(time.Second)
	if block().x != 0 || block().most() != 0 {
		t.Fatalf("scrolled %v of %v", block().x, block().most())
	}
}

func TestWheelScrollsCodeAcross(t *testing.T) {
	v, tt, block := wide(t)
	over := func(row int) ui.Point {
		r := v.layout.rows[row]
		return ui.Point{X: 300, Y: v.top + r.top - v.scroll + r.height/2}
	}
	tt.Wheel(over(3), 60, 5, true, 0)
	if block().x != 60 || v.scroll != 0 {
		t.Fatalf("scrolled %v across and %v down", block().x, v.scroll)
	}
	tt.Advance(time.Second)
	// Off the caret, it stays where the hand left it. The fences count as
	// the block's; prose, and a wheel going down, do not.
	for _, tc := range []struct {
		name   string
		row    int
		dx, dy float32
		want   float32
	}{
		{"on the fence", 2, 20, 0, 80}, {"on the closing fence", 6, 20, 0, 100}, {"on prose", 0, 20, 0, 100},
		{"down", 3, 3, 20, 100}, {"past the start", 3, -900, 0, 0}, {"past the end", 3, 9000, 0, block().most()},
	} {
		tt.Wheel(over(tc.row), tc.dx, tc.dy, true, 0)
		tt.Advance(time.Second)
		if block().x != tc.want {
			t.Fatalf("%s: %v, want %v", tc.name, block().x, tc.want)
		}
	}
	// A wheel's notches glide.
	tt.Wheel(over(3), -120, 0, false, 0)
	tt.Frame()
	if block().x < block().most()-119 {
		t.Fatal("jumped")
	}
	tt.Advance(time.Second)
	if want := block().most() - 120; abs(block().x-want) > 0.5 {
		t.Fatalf("glided to %v, want %v", block().x, want)
	}
	// A click finds the text that shows, and moves nothing.
	x := block().x
	line := v.layout.rows[3].line
	off := line.Start + strings.Index(line.Text, "nine")
	p := at(t, v, off)
	if p.X < v.left || p.X > v.left+block().room {
		t.Fatalf("nine is at %v", p.X)
	}
	tt.PressButton(p, 0, 2)
	tt.Release(p)
	tt.Advance(time.Second)
	if v.Engine.Selected() != "nine" || abs(block().x-x) > 0.5 {
		t.Fatalf("%q, scrolled %v", v.Engine.Selected(), block().x)
	}
	// Selected text out of the panel is not drawn past it.
	v.Engine.Select(0, v.Engine.Len())
	tt.Advance(time.Second)
	for _, r := range v.layout.selectionRects(v.Selection().Range, 0, v.layout.height) {
		if r.X < -codePad || r.X+r.W > block().room+codePad {
			t.Fatalf("drawn at %+v", r)
		}
	}
}

func TestDragScrollsCodeAcross(t *testing.T) {
	v, tt, block := wide(t)
	line := v.layout.rows[3].line
	from := at(t, v, line.Start+4)
	tt.Press(from, 0)
	past := ui.Point{X: v.left + block().room + 40, Y: from.Y}
	tt.MoveTo(past)
	for range 60 {
		tt.Advance(50 * time.Millisecond)
	}
	if block().x != block().most() || v.Engine.Selected() != line.Text[4:] {
		t.Fatalf("scrolled %v of %v with %q", block().x, block().most(), v.Engine.Selected())
	}
	back := ui.Point{X: v.left - 40, Y: from.Y}
	tt.MoveTo(back)
	for range 60 {
		tt.Advance(50 * time.Millisecond)
	}
	if block().x != 0 || v.Engine.Selected() != line.Text[:4] {
		t.Fatalf("back at %v with %q", block().x, v.Engine.Selected())
	}
	tt.Release(back)
	// Let go on a line whose end is out of view, the caret comes into it.
	tt.Wheel(from, 9000, 0, true, 0)
	short := ui.Point{X: 300, Y: from.Y + v.layout.rows[3].height}
	tt.Press(ui.Point{X: 300, Y: from.Y}, 0)
	tt.MoveTo(short)
	tt.Release(short)
	tt.Advance(time.Second)
	if block().x != 0 {
		t.Fatalf("the caret is out of view, scrolled %v", block().x)
	}
}

// Composing at the end of a wide line, the text shows and the input
// method's window stands by it.
func TestComposingInWideCode(t *testing.T) {
	v, tt, block := wide(t)
	line := v.layout.rows[3].line
	v.Engine.Select(line.Start+len(line.Text), line.Start+len(line.Text))
	tt.Compose("zhushi", 6)
	tt.Advance(time.Second)
	if r := caretNow(v); r.X < v.left || r.X > v.left+block().room || block().x == 0 {
		t.Fatalf("composing at %v, scrolled %v", r.X, block().x)
	}
}

// A double click takes the language's name whole.
func TestDoubleClickLanguage(t *testing.T) {
	const s = "```objective-c\nx\n```"
	v, tt := newTester(t, s, 900, 400)
	p := at(t, v, strings.Index(s, "tive"))
	tt.PressButton(p, 0, 2)
	tt.Release(p)
	if v.Engine.Selected() != "objective-c" {
		t.Fatalf("%q", v.Engine.Selected())
	}
}

// Tokens Incipit tells apart look apart, but for those it sets alike.
func TestSyntaxLooks(t *testing.T) {
	v, _ := newTester(t, "", 400, 300)
	seen := map[look]string{}
	for _, kind := range []string{"plain", "kwd", "section", "func", "prop", "num", "const", "str", "cmnt", "punct", "err"} {
		k := syntaxLook(look{}, kind, &v.th)
		if other, ok := seen[k]; ok {
			t.Errorf("%s looks as %s", kind, other)
		}
		seen[k] = kind
	}
	// Every category the highlighter gives but plain has a look.
	for language, code := range map[string]string{
		"go":       "type A struct{ B int }\nfunc (a A) Get() string { return \"\\n\" + f(1) } // c\nconst P = true",
		"diff":     "+ new\n- old",
		"markdown": "# T",
		"json":     `{"a": null}`,
	} {
		_, tokens := editor.Highlight(code, language, false)
		if len(tokens) == 0 {
			t.Errorf("%s: no tokens", language)
		}
		for _, tok := range tokens {
			if syntaxLook(look{}, tok.Category, &v.th) == (look{}) {
				t.Errorf("%s: %q, %s, looks plain", language, code[tok.From:tok.To], tok.Category)
			}
		}
	}
}
