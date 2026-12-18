package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestTwoEditorsInAPage(t *testing.T) {
	p := newPage("# 参考\n\n只读", "# 笔记\n\n")
	tt := ui.NewTester(p.view, 900, 500)
	tt.Frame()
	tt.Type("今天")
	if p.note.Engine.Text() != "# 笔记\n\n今天" || !tt.HasText("8 字   未保存") {
		t.Fatal(p.note.Engine.Text(), tt.Texts())
	}
	tt.Key(ui.Cmd, ui.KeyS)
	if p.saved != "# 笔记\n\n今天" || !tt.HasText("8 字   已保存") {
		t.Fatal(p.saved, tt.Texts())
	}
	// The reference takes the pointer and the keys, never an edit.
	tt.ClickAt(ui.Point{X: 120, Y: 80})
	tt.Type("改")
	tt.Command("selectAll")
	tt.Command("copy")
	if p.reference.Engine.Text() != "# 参考\n\n只读" || tt.Clipboard() != "# 参考\n\n只读" {
		t.Fatal(p.reference.Engine.Text(), tt.Clipboard())
	}
	if u, w, e := tt.Untracked(), tt.OwnedWrites(), tt.StaticEffects(); len(u)+len(w)+len(e) > 0 {
		t.Fatal(u, w, e)
	}
}

// A save the page gets to after the note changed document writes what was
// asked for, not what the note holds now.
func TestDelayedSaveWritesItsOwnText(t *testing.T) {
	p := newPage("参考", "")
	tt := ui.NewTester(p.view, 900, 500)
	tt.Frame()
	tt.Type("A1")
	p.note.Engine.RequestSave()
	p.note.Engine.Load("B")
	tt.Frame()
	if p.saved != "A1" || p.note.Engine.Modified() {
		t.Fatalf("saved %q", p.saved)
	}
}
