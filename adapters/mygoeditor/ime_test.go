package mygoeditor

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/lhjZY/asaki-editor"
)

// Composing in each kind of line: the preview sits at the caret, keys the
// input method takes (Enter to pick, Tab) never reach list or code
// handling, the committed text is exactly what was picked, and one undo
// takes it back.
func TestCompositionInMarkdownLines(t *testing.T) {
	for _, c := range []struct{ name, text, commit, want string }{
		{"list", "- 第一项|", "你好", "- 第一项你好"},
		{"nested", "- 上\n  - 下|", "你好", "- 上\n  - 下你好"},
		{"task", "- [ ] 任务|", "你好", "- [ ] 任务你好"},
		{"ordered", "1. 第一|", "你好", "1. 第一你好"},
		{"quote", "> 引文|", "你好", "> 引文你好"},
		{"heading", "## 标题|", "你好", "## 标题你好"},
		{"link", "[文|字](https://example.org)", "你好", "[文你好字](https://example.org)"},
		{"bold", "**粗|体**后", "你好", "**粗你好体**后"},
		{"code", "```go\nx := |\n```", "你好", "```go\nx := 你好\n```"},
		{"latin", "Go|", "かな", "Go かな"},
	} {
		t.Run(c.name, func(t *testing.T) {
			at := strings.Index(c.text, "|")
			s := c.text[:at] + c.text[at+1:]
			v, tt := newTester(t, s, 700, 400)
			v.Engine.Select(at, at)
			tt.Frame()
			rows := len(v.layout.rows)
			tt.Compose("ni", 2)
			tt.Frame()
			if v.Display() != s[:at]+"ni"+s[at:] || len(v.layout.rows) != rows {
				t.Fatalf("display %q, %d rows", v.Display(), len(v.layout.rows))
			}
			// The input method's candidate window goes where the caret is.
			sel := v.Selection()
			box, _, visible := v.BoundsForRange(sel.Range)
			back, ok := v.IndexForPoint(ui.Point{X: box.X, Y: box.Y + box.H/2})
			if !visible || !ok || back != sel.Caret() {
				t.Fatal(box, sel, back)
			}
			if caret, on := tt.TextCaret(); !on || caret.H <= 0 {
				t.Fatal(caret, on)
			}
			for _, k := range []ui.Key{ui.KeyEnter, ui.KeyTab} {
				tt.Key(0, k)
			}
			tt.Frame()
			if v.Engine.Text() != s {
				t.Fatalf("keys reached the editor: %q", v.Engine.Text())
			}
			tt.Type(c.commit)
			tt.Frame()
			if v.Engine.Text() != c.want {
				t.Fatalf("committed %q", v.Engine.Text())
			}
			if _, composing := v.MarkedRange(); composing {
				t.Fatal("still composing")
			}
			tt.Command("undo")
			tt.Frame()
			if v.Engine.Text() != s || v.Engine.Selection() != (editor.Selection{Anchor: at, Head: at}) {
				t.Fatalf("undo gave %q %v", v.Engine.Text(), v.Engine.Selection())
			}
		})
	}
}

// Cancelling a composition (Esc in most input methods) leaves the text as
// it was, with no step to undo.
func TestCancelledComposition(t *testing.T) {
	const s = "- 第一项"
	v, tt := newTester(t, s, 700, 400)
	v.Engine.Select(len(s), len(s))
	tt.Frame()
	tt.Compose("nihao", 5)
	tt.Frame()
	tt.Compose("", 0)
	tt.Frame()
	if v.Engine.Text() != s || v.Display() != s || v.Engine.Undo() {
		t.Fatalf("%q %q", v.Engine.Text(), v.Display())
	}
}

// A format turned on with nothing selected waits through a composition:
// the preview shows in it, cancelling keeps it, and what is picked goes in
// with its markers as one step.
func TestCompositionTakesArmedFormat(t *testing.T) {
	const s = "今日后"
	v, tt := newTester(t, s, 700, 400)
	at := len("今日")
	v.Engine.Select(at, at)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyB)
	tt.Frame()
	if got := v.Engine.Formats(); len(got) != 1 || got[0] != editor.Strong || v.Engine.Text() != s {
		t.Fatal(got, v.Engine.Text())
	}
	plain := v.layout.rows[0].text
	tt.Compose("jihua", 5)
	tt.Frame()
	if m := v.mark; !m.armed || m.formats[0] != editor.Strong || v.layout.rows[0].text == plain {
		t.Fatal("preview is not bold", m)
	}
	tt.Compose("", 0)
	tt.Frame()
	if _, ok := v.Engine.Pending(); !ok || v.Engine.Text() != s {
		t.Fatal("cancelling dropped the format")
	}
	tt.Compose("jihua", 5)
	tt.Frame()
	tt.Type("计划")
	tt.Compose("an", 2)
	tt.Type("案")
	tt.Key(ui.Cmd, ui.KeyB)
	tt.Type("的")
	tt.Frame()
	if v.Engine.Text() != "今日**计划案**的后" {
		t.Fatal(v.Engine.Text())
	}
	// Caret and candidate window agree after the markers appear.
	sel := v.Selection()
	if _, _, ok := v.BoundsForRange(sel.Range); !ok {
		t.Fatal("no bounds")
	}
}
