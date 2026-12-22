package mygoeditor

import (
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lhjZY/asaki-editor"
)

// gripOf is the middle of a picture's grip on screen.
func gripOf(t *testing.T, v *testView, row *paragraph) ui.Point {
	t.Helper()
	g, ok := row.grip()
	if !ok {
		t.Fatal("no grip")
	}
	return ui.Point{X: v.left + g.X + g.W/2, Y: v.top + row.top + g.Y + g.H/2 - v.scroll}
}

// dragGrip drags a picture's grip by dx and lets go.
func dragGrip(t *testing.T, v *testView, tt *ui.Tester, n int, dx float32) {
	t.Helper()
	p := gripOf(t, v, imageRow(t, v, n))
	tt.Press(p, 0)
	tt.MoveTo(ui.Point{X: p.X + dx, Y: p.Y})
	tt.Frame()
	tt.Release(ui.Point{X: p.X + dx, Y: p.Y})
}

func resizePage(t *testing.T, text string, size [2]int) (*testView, *ui.Tester) {
	t.Helper()
	a := &album{sizes: map[string][2]int{"p": size, "q": {300, 200}}, data: map[string][]byte{"p": pngOf(8, 6, blue), "q": pngOf(6, 4, blue)}, free: true}
	v, tt := imagePage(t, text, a, 900, 700)
	a.arrive(t, v, tt, 0)
	settle(tt)
	return v, tt
}

func TestResizeImage(t *testing.T) {
	text := strings.Repeat("行\n", 20) + "![猫](p)\n" + strings.Repeat("下\n", 40)
	v, tt := resizePage(t, text, [2]int{400, 300})
	e := v.Engine
	below := strings.Index(text, "下") + len("下\n")
	e.Select(below, below)
	v.SetScrollOffset(imageRow(t, v, 0).top - 80)
	settle(tt)
	row := imageRow(t, v, 0)
	next := v.layout.rows[v.layout.rowAt(v.visual(e.UTF16Offset(below)))]
	scroll, top, version := v.scroll, row.top, e.Version()
	p := gripOf(t, v, row)
	v.recent = nil
	tt.Press(p, 0)
	if tt.Cursor() != style.CursorResizeEW {
		t.Fatal("cursor", tt.Cursor())
	}
	for _, dx := range []float32{-1, -40, -100, -250, 0, 60, -80} {
		tt.MoveTo(ui.Point{X: p.X + dx, Y: p.Y + dx})
		tt.Frame()
		w := 400 + dx
		if row.image.W != w || abs(row.image.H-w*0.75) > 0.01 {
			t.Fatalf("%v: %v", dx, row.image)
		}
		// The page stays under the hand; the lines below and the caret in
		// them go with it in the same frame.
		if v.scroll != scroll || row.top != top {
			t.Fatalf("%v: the page moved to %v, the picture to %v", dx, v.scroll, row.top)
		}
		if c := v.caret.Value()[1]; next.top <= row.top+row.image.H || abs(c-next.top) > 8 || v.caret.Moving() {
			t.Fatalf("%v: caret at %v, its line at %v", dx, c, next.top)
		}
		if e.Version() != version || len(v.recent) != 0 {
			t.Fatalf("%v: written before the drag ends", dx)
		}
	}
	tt.Release(ui.Point{X: p.X - 80, Y: p.Y})
	want := strings.Replace(text, "![猫](p)", "![猫|320](p)", 1)
	if e.Text() != want || row.image.W != 320 || v.scroll != scroll || row.top != top {
		t.Fatalf("%v %v %v %q", row.image, v.scroll, row.top, e.Line(20).Text)
	}
	v.recent = slices.DeleteFunc(v.recent, func(ev editor.Event) bool { return ev.Kind != editor.Changed })
	if len(v.recent) != 1 || v.recent[0].Source != "image-width" {
		t.Fatalf("changes %+v", v.recent)
	}
	if off := below + len("|320"); e.Selection() != (editor.Selection{Anchor: off, Head: off}) {
		t.Fatal(e.Selection())
	}
	settle(tt)
	if v.scroll != scroll {
		t.Fatal("the page went to the caret", v.scroll)
	}
	// The whole drag is one step.
	tt.Command("undo")
	settle(tt)
	if e.Text() != text || imageRow(t, v, 0).image.W != 400 || e.CanUndo() {
		t.Fatalf("%q", e.Line(20).Text)
	}
	tt.Command("redo")
	settle(tt)
	if e.Text() != want || imageRow(t, v, 0).image.W != 320 {
		t.Fatalf("%q", e.Line(20).Text)
	}
}

// Escape, or the system taking the pointer, puts the picture back.
func TestResizeImageDropped(t *testing.T) {
	text := "上\n![](p)\n下"
	v, tt := resizePage(t, text, [2]int{400, 300})
	was := tops(v)
	p := gripOf(t, v, imageRow(t, v, 0))
	version := v.Engine.Version()
	for name, drop := range map[string]func(){
		"escape": func() { tt.Key(0, ui.KeyEscape) },
		"cancel": func() {
			v.pointer(ui.PointerEvent{Kind: ui.PointerCancel, X: p.X - 100, Y: p.Y})
			tt.Frame()
		},
	} {
		tt.Press(p, 0)
		tt.MoveTo(ui.Point{X: p.X - 100, Y: p.Y})
		tt.Frame()
		if imageRow(t, v, 0).image.W != 300 {
			t.Fatal(name, "not resized")
		}
		drop()
		if v.resizing != nil || !slices.Equal(tops(v), was) || imageRow(t, v, 0).image.W != 400 {
			t.Fatal(name, tops(v), was)
		}
		// Moving on with the button still down does nothing more.
		tt.MoveTo(ui.Point{X: p.X - 200, Y: p.Y})
		tt.Release(ui.Point{X: p.X - 200, Y: p.Y})
		if v.Engine.Text() != text || v.Engine.Version() != version || imageRow(t, v, 0).image.W != 400 {
			t.Fatalf("%s: %q", name, v.Engine.Text())
		}
	}
}

func TestResizeImageLimits(t *testing.T) {
	for _, c := range []struct {
		name, text string
		size       [2]int
		dx         float32
		want       string
		w          float32 // 0 for the column
	}{
		{"wider than its own", "![](p)", [2]int{400, 300}, 50, "![|450](p)", 450},
		{"past the column", "![](p)", [2]int{400, 300}, 5000, "![|COLUMN](p)", 0},
		{"narrowest", "![](p)", [2]int{400, 300}, -5000, "![|48](p)", 48},
		{"a small one stays", "![](p)", [2]int{30, 30}, -5000, "![](p)", 30},
		{"to its own width", "![|300](p)", [2]int{400, 300}, 100, "![](p)", 400},
		{"a wide one to the column", "![|300](p)", [2]int{4000, 300}, 5000, "![](p)", 0},
		{"wider than the column, not moved", "![|5000](p)", [2]int{400, 300}, 0, "![|5000](p)", 0},
		{"wider than the column", "![|5000](p)", [2]int{4000, 300}, -10, "![|LESS](p)", -10},
		{"a height goes", "![|200x9](p)", [2]int{400, 300}, 10, "![|210](p)", 210},
	} {
		v, tt := resizePage(t, c.text, c.size)
		wrap := v.width - 2*v.left
		number := func(f float32) string { return editor.Image{Address: "p", Width: int(f + 0.5)}.Markdown() }
		want := c.want
		switch {
		case strings.Contains(want, "COLUMN"):
			want = number(wrap)
		case strings.Contains(want, "LESS"):
			want = number(wrap + c.dx)
		}
		w := c.w
		if w <= 0 {
			w += wrap
		}
		dragGrip(t, v, tt, 0, c.dx)
		if got := imageRow(t, v, 0).image; v.Engine.Text() != want || abs(got.W-w) > 0.01 {
			t.Errorf("%s: %q %v, not %q %v", c.name, v.Engine.Text(), got, want, w)
		}
	}
}

// A column of no whole width is still filled, and a flat picture made
// narrow can be made wide again.
func TestResizeImageShapes(t *testing.T) {
	v, tt := resizePage(t, "![](p)", [2]int{100, 80})
	for _, width := range []float32{431.3, 512.5, 389.75} {
		tt.Resize(width, 700)
		settle(tt)
		dragGrip(t, v, tt, 0, 5000)
		if wrap := v.width - 2*v.left; imageRow(t, v, 0).image.W != wrap {
			t.Fatalf("%v: %v of %v", width, imageRow(t, v, 0).image.W, wrap)
		}
		tt.Command("undo")
		settle(tt)
	}
	v, tt = resizePage(t, "![](p)", [2]int{600, 20})
	dragGrip(t, v, tt, 0, -5000)
	settle(tt)
	if v.Engine.Text() != "![|48](p)" {
		t.Fatalf("%q", v.Engine.Text())
	}
	dragGrip(t, v, tt, 0, 200)
	if v.Engine.Text() != "![|248](p)" {
		t.Fatalf("%q", v.Engine.Text())
	}
}

func TestGripShows(t *testing.T) {
	v, tt := resizePage(t, "上\n![](p)\n![](q)\n![](p)\n下", [2]int{400, 150})
	shown := func() (on []int) {
		t.Helper()
		tt.Frame()
		for i := range 3 {
			if ok, _ := v.gripState(imageRow(t, v, i), i == 0 && v.imageSelected()); ok {
				on = append(on, i)
			}
		}
		return on
	}
	want := func(what string, on ...int) {
		t.Helper()
		if got := shown(); !slices.Equal(got, on) {
			t.Errorf("%s: %v, not %v", what, got, on)
		}
	}
	first, second := imageRow(t, v, 0), imageRow(t, v, 1)
	away := ui.Point{X: v.left + 5, Y: v.top + 5}
	tt.MoveTo(away)
	want("away")
	tt.MoveTo(middle(v, second))
	want("over", 1)
	if tt.Cursor() != style.CursorDefault {
		t.Error("cursor", tt.Cursor())
	}
	tt.MoveTo(gripOf(t, v, second))
	want("on the grip", 1)
	if _, lit := v.gripState(second, false); !lit || tt.Cursor() != style.CursorResizeEW {
		t.Error("the grip is not lit", tt.Cursor())
	}
	tt.ClickAt(middle(v, first))
	tt.MoveTo(away)
	want("selected", 0)
	tt.SetFocused(false)
	want("not focused")
	tt.SetFocused(true)
	want("focused again", 0)
	v.Engine.Select(0, v.Engine.Len())
	want("all selected")
	v.Engine.Select(first.line.Start, first.line.Start+len(first.line.Text))

	// Dragged, only its own shows, wherever the pointer goes; the same
	// picture elsewhere keeps its size, and the selection stays.
	sel := v.Engine.Selection()
	p := gripOf(t, v, second)
	tt.Press(p, 0)
	tt.MoveTo(ui.Point{X: middle(v, first).X, Y: middle(v, first).Y})
	want("dragged", 1)
	tt.Release(middle(v, first))
	if v.Engine.Selection() != sel || !strings.Contains(v.Engine.Text(), "\n![](p)\n![|") {
		t.Errorf("%v %q", v.Engine.Selection(), v.Engine.Text())
	}
	dragGrip(t, v, tt, 2, -100)
	if a, b := imageRow(t, v, 0), imageRow(t, v, 2); a.image.W != 400 || b.image.W != 300 {
		t.Error(a.image.W, b.image.W)
	}

	v.Engine.ReadOnly = true
	tt.MoveTo(middle(v, first))
	want("read-only")
	tt.MoveTo(gripOf(t, v, first))
	if tt.Cursor() == style.CursorResizeEW {
		t.Error("a grip while read-only")
	}
	text := v.Engine.Text()
	dragGrip(t, v, tt, 0, -100)
	if v.Engine.Text() != text || first.image.W != 400 {
		t.Error("resized while read-only")
	}
}

// A picture that is missing, or of a size not known, has no grip.
func TestNoGripWithoutPicture(t *testing.T) {
	a := &album{sizes: map[string][2]int{"gone": {400, 300}}, data: map[string][]byte{"late": pngOf(400, 300, blue)}, free: false}
	v, tt := imagePage(t, "![|200](gone)\n![|200](late)", a, 900, 900)
	for i, w := range []float32{200, 200} {
		if got := imageRow(t, v, i).image.W; got != w {
			t.Fatal(i, got)
		}
	}
	late := func() bool { ok := v.resizable(imageRow(t, v, 1)); return ok }
	if !v.resizable(imageRow(t, v, 0)) || late() {
		t.Fatal("before they are read")
	}
	a.arrive(t, v, tt, 2)
	settle(tt)
	if v.resizable(imageRow(t, v, 0)) || !late() {
		t.Fatal("once they are read")
	}
	if got := imageRow(t, v, 1).image; got.W != 200 || got.H != 150 {
		t.Fatal(got)
	}
}

// What becomes of the text during a drag is not undone or written over by
// its end.
func TestResizeImageWhileTextChanges(t *testing.T) {
	const text = "上\n![](p)\n下"
	for _, c := range []struct {
		name string
		do   func(e *editor.Editor)
		want string
	}{
		{"a line above", func(e *editor.Editor) { e.Select(0, 0); e.Type("前"); e.Enter() }, "前\n上\n![|300](p)\n下"},
		{"the picture goes", func(e *editor.Editor) { e.Select(4, 10); e.Replace("") }, "上\n\n下"},
		{"another in its place", func(e *editor.Editor) { e.Select(4, 10); e.Replace("![](q)") }, "上\n![](q)\n下"},
		{"another document", func(e *editor.Editor) { e.Load("甲\n![](q)\n乙") }, "甲\n![](q)\n乙"},
		{"read-only", func(e *editor.Editor) { e.ReadOnly = true }, text},
	} {
		v, tt := resizePage(t, text, [2]int{400, 300})
		p := gripOf(t, v, imageRow(t, v, 0))
		tt.Press(p, 0)
		tt.MoveTo(ui.Point{X: p.X - 50, Y: p.Y})
		c.do(v.Engine)
		tt.Frame()
		tt.MoveTo(ui.Point{X: p.X - 100, Y: p.Y})
		tt.Release(ui.Point{X: p.X - 100, Y: p.Y})
		settle(tt)
		if v.Engine.Text() != c.want || v.resizing != nil {
			t.Errorf("%s: %q", c.name, v.Engine.Text())
		}
	}
}

// A selection below a picture goes with its lines as the picture is
// resized, and a caret out of view does not call the page to it.
func TestResizeImageKeepsPage(t *testing.T) {
	text := "![](p)\n一段文字\n又一段\n" + strings.Repeat("下\n", 60)
	v, tt := resizePage(t, text, [2]int{400, 200})
	e := v.Engine
	at := strings.Index(text, "文字")
	e.Select(at, strings.Index(text, "\n下"))
	settle(tt)
	p := gripOf(t, v, imageRow(t, v, 0))
	tt.Press(p, 0)
	for _, dx := range []float32{-60, -150, 90} {
		tt.MoveTo(ui.Point{X: p.X + dx, Y: p.Y})
		tt.Frame()
		if row := v.layout.rows[1]; len(v.highlight.Rows()) == 0 || abs(v.highlight.Rows()[0][1]-row.top) > 12 || v.highlight.Moving() {
			t.Fatalf("%v: selection at %v, its line at %v", dx, v.highlight.Rows(), row.top)
		}
	}
	tt.Release(ui.Point{X: p.X - 100, Y: p.Y})
	e.Select(e.Len(), e.Len())
	v.SetScrollOffset(0)
	settle(tt)
	dragGrip(t, v, tt, 0, 50)
	settle(tt)
	if v.scroll != 0 || !strings.HasPrefix(e.Text(), "![|350](p)") {
		t.Fatalf("scrolled to %v, %q", v.scroll, e.Line(0).Text)
	}
}

// A picture just resized keeps its grip under the pointer, and a click
// selects it.
func TestClickAfterResize(t *testing.T) {
	v, tt := resizePage(t, "上\n![](p)\n一段 文字", [2]int{400, 300})
	dragGrip(t, v, tt, 0, -100)
	row := imageRow(t, v, 0)
	if ok, _ := v.gripState(row, false); !ok {
		t.Error("no grip under the pointer once let go")
	}
	tt.ClickAt(middle(v, row))
	if !v.imageSelected() {
		t.Fatal(v.Engine.Selection())
	}
	tt.Type("字")
	if v.Engine.Text() != "上\n字\n一段 文字" {
		t.Fatalf("%q", v.Engine.Text())
	}
}
