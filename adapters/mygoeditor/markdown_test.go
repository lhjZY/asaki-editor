package mygoeditor

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// caretBox is the caret's box at a byte offset, in page coordinates.
func caretBox(v *testView, off int) ui.Rect {
	return v.layout.caret(v.visual(v.Engine.UTF16Offset(off)))
}

const longItem = "- 第一项比较长，用来检查换行之后的文字是否与第一行的正文对齐，而不是回到项目符号下面，这样读起来更像排好的列表"

func TestListTextHangs(t *testing.T) {
	v, tt := newTester(t, longItem+"\n\n正文", 600, 400)
	v.Engine.Select(len(longItem)+2, len(longItem)+2)
	tt.Frame()
	first := caretBox(v, len("- "))
	row := v.layout.rows[0]
	lines := row.lines()
	if len(lines) < 2 {
		t.Fatal("the item did not wrap")
	}
	second := v.layout.caret(row.start + row.unit(lines[1].start))
	if second.Y <= first.Y || abs(second.X-first.X) > 0.5 {
		t.Fatalf("second line at %v, text at %v", second, first)
	}
	// A click on the second line lands on the text under it.
	idx := v.layout.indexAt(ui.Point{X: second.X + 1, Y: second.Y + second.H/2})
	if idx != row.start+row.unit(lines[1].start) {
		t.Fatalf("click at %d, want %d", idx, row.start+row.unit(lines[1].start))
	}
}

func TestQuoteMarkerKeepsText(t *testing.T) {
	const q = "> 引用段落阅读时整体缩进，文字使用次要颜色。光标进入这一行时，引用符号出现在左侧留白里，正文位置保持不动。"
	v, tt := newTester(t, q+"\n\n正文", 600, 400)
	v.Engine.Select(len(q)+2, len(q)+2)
	tt.Advance(time.Second)
	tt.Frame()
	reading := caretBox(v, len("> "))
	height := v.layout.rows[0].height
	v.Engine.Select(len("> 引"), len("> 引"))
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	editing := caretBox(v, len("> "))
	if abs(editing.X-reading.X) > 0.5 || v.layout.rows[0].height != height {
		t.Fatalf("text moved: %v → %v, height %v → %v", reading, editing, height, v.layout.rows[0].height)
	}
	if reading.X < quoteIndent-0.5 {
		t.Fatalf("quote not indented: %v", reading)
	}
}

func TestTabNestsListItems(t *testing.T) {
	v, tt := newTester(t, "- a\n- b", 600, 400)
	e := v.Engine
	e.Select(len("- a\n- b"), len("- a\n- b"))
	tt.Key(0, ui.KeyTab)
	if e.Text() != "- a\n  - b" {
		t.Fatalf("%q", e.Text())
	}
	tt.Key(ui.Shift, ui.KeyTab)
	if e.Text() != "- a\n- b" {
		t.Fatalf("%q", e.Text())
	}
	// The first item cannot go in; Tab still stays in the text.
	e.Select(1, 1)
	tab := ui.KeyEvent{Key: ui.KeyTab}
	if !v.key(tab) || e.Text() != "- a\n- b" {
		t.Fatal("Tab left the list")
	}
}

// Tab with nothing to do leaves the text as it is and the focus in it: on
// a button, the next Space would press it. Text only read lets it go on.
func TestTabStaysInTheText(t *testing.T) {
	const text = "# 标题\n段落\n\n> 引用\n\n- 一项"
	v := newPage(text)
	tt := ui.NewTester(func() {
		ui.Column().Children(func() {
			ui.Button("前")
			v.host()
			ui.Button("后")
		})
	}, 600, 400)
	e := v.Engine
	for _, s := range []string{"标题", "段落", "引用", "一项"} {
		for _, mods := range []ui.Modifiers{0, ui.Shift} {
			at := strings.Index(text, s) + len(s)
			e.Select(at, at)
			v.Focus()
			tt.Frame()
			tt.Key(mods, ui.KeyTab)
			if !v.focused || e.Text() != text || e.Selection().Head != at {
				t.Errorf("%v+Tab at %s: focused %v, %q, caret %d of %d", mods, s, v.focused, e.Text(), e.Selection().Head, at)
			}
		}
	}
	if v.key(ui.KeyEvent{Key: ui.KeyTab, Mods: ui.Ctrl}) {
		t.Error("⌃Tab is the window's")
	}
	e.ReadOnly = true
	tt.Key(0, ui.KeyTab)
	if v.focused {
		t.Error("Tab stays in text that is only read")
	}
}

func TestEscapeHidesBackslash(t *testing.T) {
	const s = `这是 \*普通星号\* 文字`
	v, tt := newTester(t, s+"\n", 600, 400)
	v.Engine.Select(len(s)+1, len(s)+1)
	tt.Frame()
	if got := v.layout.rows[0].length; got != ui.UTF16Len(strings.ReplaceAll(s, `\`, "")) {
		t.Fatalf("visible length %d", got)
	}
}

// As the caret leaves a format, its markers narrow while they fade: the
// text after them slides over the transition instead of jumping at its end.
func TestMarkersNarrowAsTheyFade(t *testing.T) {
	const s = "**粗体**后文"
	v, tt := newTester(t, s, 600, 300)
	after := strings.Index(s, "后")
	v.Engine.Select(len("**粗"), len("**粗"))
	tt.Advance(time.Second)
	tt.Frame()
	revealed := caretBox(v, after).X
	v.Engine.Select(len(s), len(s))
	tt.Frame()
	tt.Advance(motionMid)
	tt.Frame()
	middle := caretBox(v, after).X
	tt.Advance(time.Second)
	tt.Frame()
	hidden := caretBox(v, after).X
	if !(hidden < middle && middle < revealed) {
		t.Fatalf("revealed %v, middle %v, hidden %v", revealed, middle, hidden)
	}
}

const motionMid = 60 * time.Millisecond
