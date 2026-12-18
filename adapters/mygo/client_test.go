package mygo

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/lhjZY/asaki-editor"
)

func TestComposition(t *testing.T) {
	e := editor.New("文😀\r\n原文")
	c := &Client{Engine: e}
	a := len("文😀\r\n")
	e.Select(e.Len(), a)
	e.Drain()
	original := e.Selection()
	if sel := c.Selection(); !sel.Reversed || sel.Range.Start != 5 || sel.Range.End != 7 {
		t.Fatal(sel)
	}
	for _, s := range []string{"p", "pin", "pin yin"} {
		c.SetMarkedText(nil, s, ui.TextInputRange{Start: len(s), End: len(s)})
		r, ok := c.MarkedRange()
		if !ok || r.Start != 5 || r.End != 5+len(s) || c.Selection().Range.Start != r.End || c.Display() != "文😀\r\n"+s {
			t.Fatal(r, c.Display())
		}
	}
	c.Cancel()
	if e.Selection() != original || e.Text() != "文😀\r\n原文" || e.Version() != 0 || len(e.Drain()) != 0 || e.Undo() {
		t.Fatal("preview leaked")
	}
	c.SetMarkedText(nil, "pin", ui.TextInputRange{})
	c.ReplaceText(nil, "拼音Go")
	events := e.Drain()
	if e.Text() != "文😀\r\n拼音 Go" || len(events) != 3 || events[0].Kind != editor.Changed || events[1].Kind != editor.SelectionChanged || events[2].Kind != editor.ModifiedChanged {
		t.Fatal(e.Text(), events)
	}
	if !e.Undo() || e.Text() != "文😀\r\n原文" || e.Selection() != original || e.Undo() {
		t.Fatal("invalid composition history")
	}
}

func TestExplicitRanges(t *testing.T) {
	e := editor.New("a😀行")
	c := &Client{Engine: e}
	if s, r := c.TextForRange(ui.TextInputRange{Start: 2, End: 100}); s != "😀行" || r.Start != 1 || r.End != 4 {
		t.Fatal(s, r)
	}
	c.SetMarkedText(&ui.TextInputRange{Start: 1, End: 3}, "abc", ui.TextInputRange{Start: 1, End: 2})
	c.ReplaceText(&ui.TextInputRange{Start: 2, End: 3}, "!")
	if e.Text() != "aa!c 行" || !e.Undo() || e.Selection() != (editor.Selection{}) {
		t.Fatal(e.Text(), e.Selection())
	}
	c.SetMarkedText(nil, "你", ui.TextInputRange{})
	c.UnmarkText()
	if e.Text() != "你 a😀行" || !e.Undo() {
		t.Fatal(e.Text())
	}
	c.SetMarkedText(nil, "ni", ui.TextInputRange{})
	e.Replace("外部")
	if _, ok := c.MarkedRange(); ok {
		t.Fatal("stale mark")
	}
	c.ReplaceText(nil, "你")
	if e.Text() != "外部a😀行" {
		t.Fatal(e.Text())
	}
}

func TestCompositionCancelsPendingDeletion(t *testing.T) {
	e := editor.New("")
	e.Rules.ProtectEmptyPair = true
	e.Type("(")
	e.Backspace()
	if _, ok := e.PendingDeletion(); !ok {
		t.Fatal("no pending deletion")
	}
	c := &Client{Engine: e}
	c.SetMarkedText(nil, "s", ui.TextInputRange{Start: 1, End: 1})
	if _, ok := e.PendingDeletion(); ok {
		t.Fatal("composition kept the pending deletion")
	}
}
