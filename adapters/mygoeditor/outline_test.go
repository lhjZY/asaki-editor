package mygoeditor

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// chapters is a text of titled sections, each lines of prose long.
func chapters(lines int, headings ...string) string {
	var b strings.Builder
	for _, h := range headings {
		b.WriteString(h + "\n\n" + strings.Repeat("一行文字\n", lines) + "\n")
	}
	return b.String()
}

func outlineTester(t *testing.T, text string, w, h float32) (*testView, *ui.Tester) {
	t.Helper()
	v, tt := newTester(t, text, w, h)
	v.Engine.Select(0, 0)
	tt.Frame()
	tt.Frame()
	return v, tt
}

func land(tt *ui.Tester) {
	for range 80 {
		tt.Advance(16 * time.Millisecond)
	}
}

func ticks(tt *ui.Tester) (names []string) {
	for _, n := range tt.AccessAll() {
		if name, ok := strings.CutPrefix(n.Name, "前往 "); ok {
			names = append(names, name)
		}
	}
	return names
}

func TestOutlineGoesToHeading(t *testing.T) {
	for _, typewriter := range []bool{false, true} {
		v, tt := outlineTester(t, chapters(30, "# 开头", "## 中间 **重点**", "### 细节", "## 结尾"), 1080, 640)
		c := v.Settings()
		c.Writing.Typewriter = typewriter
		v.SetSettings(c)
		land(tt)
		if got := ticks(tt); !slices.Equal(got, []string{"开头", "中间 重点", "细节", "结尾"}) {
			t.Fatal(got)
		}
		if v.outline.current != 0 {
			t.Fatal(v.outline.current)
		}
		sel := v.Engine.Selection()
		if err := tt.Click("前往 细节"); err != nil {
			t.Fatal(err)
		}
		if v.outline.current != 2 {
			t.Error("marked only once the page is there:", v.outline.current)
		}
		tt.Advance(100 * time.Millisecond)
		if top := v.headingTop(2); v.scroll <= 0 || v.scroll >= top {
			t.Errorf("jumped to %v of %v", v.scroll, top)
		}
		land(tt)
		if top := v.headingTop(2); v.scroll != top || v.outline.current != 2 {
			t.Fatalf("at %v, not %v, on %d", v.scroll, top, v.outline.current)
		}
		if v.Engine.Selection() != sel || !v.focused {
			t.Error("the caret or the focus moved")
		}
		// The wheel over the ticks scrolls the page, which marks where it is.
		tt.Scroll(ui.Point{X: 20, Y: v.outline.place.top + 5}, 0, -v.scroll+v.headingTop(1)+30)
		land(tt)
		if v.outline.current != 1 {
			t.Errorf("on %d at %v", v.outline.current, v.scroll)
		}
		// Writing on brings the caret back in view.
		tt.Type("字")
		land(tt)
		if v.scroll != 0 && !typewriter {
			t.Errorf("at %v", v.scroll)
		}
	}
}

// A heading too near the end to reach the top is still the one gone to,
// until the page moves.
func TestOutlineAtTheEnd(t *testing.T) {
	v, tt := outlineTester(t, chapters(30, "# 一", "# 二")+"# 三\n\n# 四\n", 1080, 640)
	for i, name := range []string{"三", "四"} {
		if err := tt.Click("前往 " + name); err != nil {
			t.Fatal(err)
		}
		land(tt)
		if v.outline.current != 2+i || v.scroll >= v.headingTop(2) {
			t.Fatalf("on %d at %v", v.outline.current, v.scroll)
		}
	}
	tt.Scroll(ui.Point{X: 500, Y: 300}, 0, -40)
	land(tt)
	if v.outline.current != 1 {
		t.Fatal(v.outline.current)
	}
}

func TestOutlineShows(t *testing.T) {
	text := chapters(3, "# 一", "## 二")
	v, tt := outlineTester(t, text, 1080, 640)
	shows := func(want bool, when string) {
		t.Helper()
		tt.Frame()
		tt.Frame()
		if got := len(ticks(tt)) > 0; got != want || v.outline.place.on != want {
			t.Errorf("%s: shown %v", when, got)
		}
	}
	shows(true, "two headings")
	v.Engine.Load("# 一\n\n文字")
	shows(false, "one heading")
	v.Engine.Load(text)
	shows(true, "two again")
	c := v.Settings()
	c.Writing.Outline = false
	v.SetSettings(c)
	shows(false, "turned off")
	if v.Settings().Writing.Outline {
		t.Error("the setting is lost")
	}
	c.Writing.Outline = true
	v.SetSettings(c)
	shows(true, "turned on")
	tt.Resize(720, 640)
	shows(false, "no margin")
	tt.Resize(1080, 640)
	shows(true, "the margin back")
	tt.Resize(1080, 110)
	shows(false, "no height")
	if w := tt.OwnedWrites(); len(w) > 0 {
		t.Error(w)
	}
}

func TestOutlineCard(t *testing.T) {
	v, tt := outlineTester(t, chapters(30, "# 卷", "## 章", "### 节", "## 尾"), 1080, 640)
	o := &v.outline
	at := func(i int) ui.Point {
		return ui.Point{X: 30, Y: o.place.top + (float32(i)+0.5)*outlineStep}
	}
	if o.near.Value() != 0 {
		t.Fatal("open at rest")
	}
	tt.MoveTo(at(2))
	land(tt)
	if o.near.Value() != 1 || o.card.title != "节" || o.card.parent != "章" {
		t.Fatalf("%v %+v", o.near.Value(), o.card)
	}
	tt.MoveTo(at(3))
	land(tt)
	if o.card.title != "尾" || o.card.parent != "卷" {
		t.Fatalf("%+v", o.card)
	}
	tt.MoveTo(at(0))
	land(tt)
	if o.card.title != "卷" || o.card.parent != "" {
		t.Fatalf("%+v", o.card)
	}
	tt.MoveTo(ui.Point{X: 500, Y: 300})
	land(tt)
	if o.near.Value() != 0 || o.near.Moving() {
		t.Fatal("still open")
	}
}

// More headings than there is room for: the ticks follow the page, and
// scroll under the pointer.
func TestManyHeadings(t *testing.T) {
	var names []string
	for i := range 120 {
		names = append(names, fmt.Sprintf("## 第%d节", i))
	}
	v, tt := outlineTester(t, chapters(4, names...), 1080, 640)
	o := &v.outline
	if o.place.scroll != 0 || o.place.height != 640-2*54 {
		t.Fatalf("%+v", o.place)
	}
	v.SetScrollOffset(v.headingTop(100))
	tt.Frame()
	tt.Frame()
	y := float32(o.current)*outlineStep - o.place.scroll
	if o.current != 100 || y < 0 || y+outlineStep > o.place.height {
		t.Fatalf("on %d at %v of %+v", o.current, y, o.place)
	}
	if err := tt.Click("前往 第98节"); err != nil {
		t.Fatal(err)
	}
	land(tt)
	if o.current != 98 || v.scroll != v.headingTop(98) {
		t.Fatal(o.current, v.scroll)
	}
	was, page := o.place.scroll, v.scroll
	p := ui.Point{X: 20, Y: 300}
	tt.MoveTo(p)
	tt.Scroll(p, 0, -200)
	tt.Frame()
	if o.place.scroll != was-200 || v.scroll != page {
		t.Fatal(o.place.scroll, was, v.scroll, page)
	}
	tt.Scroll(p, 0, -5000)
	tt.Frame()
	tt.ClickAt(p)
	land(tt)
	if want := int((300 - o.place.top) / outlineStep); o.place.scroll != 0 || o.current != want {
		t.Fatal(o.place.scroll, o.current, want)
	}
}

// What an input method composes adds no heading, and moves none's place
// but by the room it takes.
func TestOutlineWhileComposing(t *testing.T) {
	v, tt := outlineTester(t, chapters(30, "# 一", "# 二", "# 三"), 1080, 640)
	v.Engine.Select(4, 4)
	tt.Compose("pinyin", 6)
	tt.Frame()
	for i, h := range v.outline.list {
		if at := v.layout.rows[h.Row].top; v.headingTop(i) != at {
			t.Errorf("%d: %v, not %v", i, v.headingTop(i), at)
		}
	}
}
