package mygoeditor

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/lhjZY/asaki-editor"
)

func TestEditAndCopy(t *testing.T) {
	v := newPage("")
	tt := ui.NewTester(v.host, 800, 500)
	tt.Frame()
	tt.Type("今天写计划")
	tt.Key(ui.Shift, ui.KeyLeft)
	tt.Key(ui.Shift, ui.KeyLeft)
	tt.Key(ui.Cmd, ui.KeyB)
	expected := editor.New("今天写计划")
	expected.Select(expected.Len(), len("今天写"))
	expected.Toggle(editor.Strong)
	if v.Engine.Text() != expected.Text() || v.Engine.Selection() != expected.Selection() {
		t.Fatal(v.Engine.Text(), v.Engine.Selection(), v.focused)
	}
	tt.Command("copy")
	if tt.Clipboard() != "计划" {
		t.Fatal(tt.Clipboard())
	}
	tt.Command("undo")
	if v.Engine.Text() != "今天写计划" || v.Engine.Selected() != "计划" {
		t.Fatal(v.Engine.Text(), v.Engine.Selected())
	}
	tt.Key(0, ui.KeyRight)
	tt.Key(0, ui.KeyEnter)
	tt.Command("paste")
	if v.Engine.Text() != "今天写计划\n计划" {
		t.Fatal(v.Engine.Text())
	}
}

func TestMarkedTextAndHitTesting(t *testing.T) {
	v := newPage("正文😀")
	tt := ui.NewTester(v.host, 800, 500)
	tt.Frame()
	if !v.focused {
		t.Fatal("missing startup focus")
	}
	tt.Compose("shu", 3)
	tt.Frame()
	if v.Engine.Text() != "正文😀" || v.Display() != "正文😀shu" {
		t.Fatal(v.Display())
	}
	r, _, ok := v.BoundsForRange(ui.TextInputRange{Start: 7, End: 7})
	if !ok || r.H <= 0 || r.X <= v.left {
		t.Fatal(r)
	}
	tt.Type("书")
	tt.Frame()
	if v.Engine.Text() != "正文😀书" || v.Engine.Version() != 1 {
		t.Fatal(v.Engine.Text(), v.Engine.Version())
	}
	r, _, ok = v.BoundsForRange(ui.TextInputRange{Start: 1, End: 1})
	if !ok {
		t.Fatal(r)
	}
	tt.ClickAt(ui.Point{X: r.X, Y: r.Y + r.H/2})
	tt.Type("好")
	if v.Engine.Text() != "正好文😀书" {
		t.Fatal(v.Engine.Text())
	}
}

func TestHiddenMarkers(t *testing.T) {
	const s = "**计划** 和 *回顾* 😀"
	v := newPage(s)
	tt := ui.NewTester(v.host, 800, 500)
	tt.Frame()
	if len(v.gaps) != 4 || v.visual(3) != 1 || v.logical(1) != 3 {
		t.Fatal(v.gaps)
	}
	caret, _, ok := v.bounds(ui.TextInputRange{Start: 3, End: 3})
	if !ok {
		t.Fatal(caret)
	}
	tt.ClickAt(ui.Point{X: caret.X, Y: caret.Y + caret.H/2})
	tt.Frame()
	if v.Engine.Selection().Head != len("**计") || len(v.gaps) != 2 || v.Engine.Version() != 0 {
		t.Fatal(v.Engine.Selection(), v.gaps)
	}
	tt.Key(ui.Shift, ui.KeyRight)
	tt.Command("copy")
	if tt.Clipboard() != "划" {
		t.Fatal(tt.Clipboard())
	}
	tt.Compose("shu", 3)
	tt.Frame()
	if v.Engine.Text() != s || v.Display() != "**计shu** 和 *回顾* 😀" {
		t.Fatal(v.Display())
	}
	tt.Type("书")
	tt.Frame()
	if v.Engine.Text() != "**计书** 和 *回顾* 😀" {
		t.Fatal(v.Engine.Text())
	}
	tt.Command("undo")
	if v.Engine.Text() != s || v.Engine.Selected() != "划" {
		t.Fatal(v.Engine.Text())
	}
}

func TestViewMatchesEngine(t *testing.T) {
	v := newPage("今天写计划")
	tt := ui.NewTester(v.host, 900, 600)
	tt.Frame()
	tt.Key(ui.Cmd|ui.Shift, ui.KeyM)
	tt.Key(ui.Shift, ui.KeyLeft)
	tt.Key(ui.Shift, ui.KeyLeft)
	tt.Key(ui.Cmd, ui.KeyB)
	tt.Frame()
	expected := editor.New("今天写计划")
	expected.Select(expected.Len(), len("今天写"))
	expected.Toggle(editor.Strong)
	if !v.reduce || v.Engine.Text() != expected.Text() || v.Engine.Selection() != expected.Selection() || v.Engine.Version() != expected.Version() {
		t.Fatal(v.reduce, v.Engine.Text())
	}
	var changes []editor.Event
	for _, ev := range v.recent {
		if ev.Kind == editor.Changed {
			changes = append(changes, ev)
		}
	}
	for _, ev := range expected.Drain() {
		if ev.Kind == editor.Changed {
			ev.Insert = ""
			if len(changes) != 1 || changes[0] != ev {
				t.Fatal(changes, ev)
			}
		}
	}
	tt.Command("undo")
	if v.Engine.Text() != "今天写计划" || v.Engine.Selected() != "计划" {
		t.Fatal(v.Engine.Text())
	}
}
