package mygoeditor

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/lhjZY/asaki-editor"
)

// What was offered on one document never edits the next: a host loading
// another document while the link dialog or a menu is open closes the
// dialog, and the menu's choices do nothing.

const linkA, linkB = "[A](https://a.com)", "[B](https://b.com)"

func openLinkDialog(t *testing.T, v *testView, tt *ui.Tester) {
	t.Helper()
	v.Engine.Select(1, 1)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyK)
	if !v.linkOpen.Peek() || !tt.HasText("移除链接") {
		t.Fatal("link dialog did not open", tt.Texts())
	}
}

func TestLoadClosesLinkDialog(t *testing.T) {
	v, tt := newTester(t, linkA, 800, 400)
	openLinkDialog(t, v, tt)
	v.Engine.Load(linkB)
	v.Engine.Select(1, 1)
	tt.Frame()
	if v.linkOpen.Peek() || tt.HasText("移除链接") {
		t.Fatal("dialog stayed open over another document")
	}
	if v.Engine.Text() != linkB {
		t.Fatalf("%q", v.Engine.Text())
	}
}

// The dialog's actions check, when they run, that the text is what they
// were offered on: here they run before the dialog can close.
func TestStaleLinkActionsDoNothing(t *testing.T) {
	for _, action := range []string{"移除链接", "确定"} {
		v, tt := newTester(t, linkA, 800, 400)
		openLinkDialog(t, v, tt)
		v.linkURL.Set("https://c.com")
		tt.Frame()
		r, ok := tt.Find(action)
		if !ok {
			t.Fatal(action, tt.Texts())
		}
		v.Engine.Notify = nil // the load reaches the view only by the click
		v.Engine.Load(linkB)
		v.Engine.Select(1, 1)
		tt.ClickAt(r.Center())
		if v.Engine.Text() != linkB {
			t.Fatalf("%s edited the new document: %q", action, v.Engine.Text())
		}
	}
}

func TestStaleLanguageMenuDoesNothing(t *testing.T) {
	other := "```\nfunc main() {}\n```\n"
	for _, change := range []struct {
		name string
		do   func(e *editor.Editor)
	}{
		{"load", func(e *editor.Editor) { e.Load(other) }},
		{"edit", func(e *editor.Editor) { e.Select(0, 0); e.Type("前言\n") }},
	} {
		v, tt := newTester(t, goBlock, 800, 400)
		hoverCode(t, v, tt)
		if err := tt.Click("语言"); err != nil {
			t.Fatal(err, tt.Texts())
		}
		change.do(v.Engine)
		tt.Frame()
		want := v.Engine.Text()
		if err := tt.ChooseMenuItem("Python"); err != nil {
			t.Fatal(err, tt.Menu())
		}
		if v.Engine.Text() != want {
			t.Fatalf("%s: stale menu set a language: %q", change.name, v.Engine.Text())
		}
	}
}

func TestStaleContextMenuDoesNothing(t *testing.T) {
	v, tt := newTester(t, "今天写计划", 900, 400)
	v.Engine.Select(len("今天写"), len("今天写计划"))
	tt.Frame()
	tt.RightClickAt(at(t, v, len("今天写")))
	v.Engine.Load("另一篇文档")
	v.Engine.Select(0, len("另一篇"))
	tt.Frame()
	if err := tt.ChooseMenuItem("粗体"); err != nil {
		t.Fatal(err)
	}
	if v.Engine.Text() != "另一篇文档" || strings.Contains(v.Engine.Text(), "*") {
		t.Fatalf("%q", v.Engine.Text())
	}
}

// selectByMouse drags across s's first n bytes, which opens the toolbar.
func selectByMouse(t *testing.T, v *testView, tt *ui.Tester, n int) {
	t.Helper()
	a, b := pointAt(t, v, 0), pointAt(t, v, n)
	tt.Press(a, 0)
	tt.MoveTo(b)
	tt.Release(b)
	tt.Frame()
	if !v.toolbarOpen {
		t.Fatal("toolbar did not open")
	}
}

// A toolbar button pressed on one document and released after the host
// loaded another does nothing to it, and the toolbar closes.
func TestStaleToolbarDoesNothing(t *testing.T) {
	for _, tc := range []struct {
		button string
		more   bool
	}{{"粗体", false}, {"剪切", true}} {
		v, tt := newTester(t, "aaaa", 800, 400)
		selectByMouse(t, v, tt, 4)
		if tc.more {
			tt.Click("更多")
			tt.Frame()
		}
		r, ok := tt.Find(tc.button)
		if !ok {
			t.Fatal(tc.button, tt.Texts())
		}
		tt.Press(r.Center(), 0)
		v.Engine.Load("bbbb")
		v.Engine.Select(0, 4)
		tt.Release(r.Center())
		tt.Frame()
		if v.Engine.Text() != "bbbb" || tt.Clipboard() == "bbbb" {
			t.Fatalf("%s reached the new document: %q, clipboard %q", tc.button, v.Engine.Text(), tt.Clipboard())
		}
		if v.toolbarOpen || tt.HasText("粗体") {
			t.Fatal(tc.button, "toolbar stayed over the new document")
		}
	}
}
