package editor

import (
	"slices"
	"testing"
	"time"
)

func TestModifiedFollowsUndoAndSaves(t *testing.T) {
	e := New("草稿")
	now := time.Unix(0, 0)
	e.Clock = func() time.Time { return now }
	if e.Modified() {
		t.Fatal("new text is saved")
	}
	e.Select(e.Len(), e.Len())
	e.Type("一")
	if !e.Modified() {
		t.Fatal("typed")
	}
	e.Undo()
	if e.Modified() {
		t.Fatal("undone to the saved text")
	}
	e.Redo()
	v := e.Version()
	now = now.Add(time.Minute)
	e.Type("二") // typed while the save of v runs
	if !e.Saved(v) || !e.Modified() {
		t.Fatal("a save confirms only what it wrote")
	}
	e.Undo()
	if e.Modified() {
		t.Fatal("back to the saved version")
	}
	e.Undo()
	if !e.Modified() {
		t.Fatal("before the saved version")
	}
	if e.Saved(9999) {
		t.Fatal("unknown version")
	}
}

func TestModifiedAcrossMergedTypingAndCorrection(t *testing.T) {
	e := New("")
	e.Clock = func() time.Time { return time.Unix(0, 0) }
	e.Type("中")
	e.Type("文")
	e.Saved(e.Version())
	e.Type("Go") // corrected to " Go"
	if e.Text() != "中文 Go" || !e.CanUndoCorrection() {
		t.Fatal(e.Text())
	}
	e.UndoCorrection()
	if e.Text() != "中文Go" || !e.Modified() {
		t.Fatal(e.Text())
	}
	e.Undo()
	if e.Text() != "中文" || e.Modified() {
		t.Fatal(e.Text(), e.Modified())
	}
	e.Redo()
	e.Redo()
	if e.Text() != "中文 Go" || !e.Modified() {
		t.Fatal(e.Text())
	}
}

func TestReadOnly(t *testing.T) {
	e := New("原文")
	e.Select(0, len("原文"))
	e.Type("x")
	e.ReadOnly = true
	for name, f := range map[string]func() bool{
		"type":      func() bool { return e.Type("改") },
		"replace":   func() bool { return e.Replace("改") },
		"paste":     func() bool { return e.Paste("改") },
		"backspace": func() bool { return e.Backspace() },
		"enter":     func() bool { return e.Enter() },
		"undo":      func() bool { return e.Undo() },
		"bold":      func() bool { e.Select(0, 1); return e.Toggle(Strong) },
	} {
		if f() || e.Text() != "x" {
			t.Fatal(name, e.Text())
		}
	}
	if !e.Select(0, 1) || e.Selected() != "x" {
		t.Fatal("selection stays available")
	}
	if _, ok := e.LinkDraft(); ok || e.CanToggle(Strong) {
		t.Fatal("offers an edit")
	}
	e.Load("新")
	if e.Text() != "新" {
		t.Fatal("load works read-only")
	}
}

func TestLoad(t *testing.T) {
	e := New("旧的文字")
	e.Document = "note-1"
	e.Select(e.Len(), e.Len())
	e.Type("！")
	e.Drain()
	v := e.Version()
	e.Load("新")
	ev := e.Drain()
	if e.Text() != "新" || e.Modified() || e.CanUndo() || e.Version() != v+1 || e.Selection() != (Selection{3, 3}) {
		t.Fatal(e.Text(), e.Selection())
	}
	// The text loaded counts as saved: Modified turns back, and says so.
	if len(ev) != 3 || ev[0].Kind != Changed || ev[0].Source != "load" || ev[0].Insert != "新" || ev[0].End != len("旧的文字！") || ev[1].Kind != SelectionChanged || ev[0].Document != "note-1" ||
		ev[2].Kind != ModifiedChanged || ev[2].Modified {
		t.Fatal(ev)
	}
	// An offset inside a character moves to its start.
	e.Select(3, 3)
	e.Load("ab")
	if e.Selection() != (Selection{2, 2}) {
		t.Fatal(e.Selection())
	}
	e.Load("你")
	if e.Selection() != (Selection{0, 0}) {
		t.Fatal(e.Selection())
	}
}

func TestFocusEvents(t *testing.T) {
	e := New("()")
	e.Document = "today"
	e.Rules.ProtectEmptyPair = true
	e.Select(1, 1)
	e.SetFocused(true)
	e.Backspace() // the empty pair waits for a second Backspace
	if _, ok := e.PendingDeletion(); !ok {
		t.Fatal("no pending deletion")
	}
	e.Drain()
	e.Type("a")
	e.SetFocused(false)
	e.SetFocused(false)
	ev := e.Drain()
	kinds := []EventKind{}
	for _, x := range ev {
		kinds = append(kinds, x.Kind)
	}
	if !slices.Equal(kinds, []EventKind{Changed, SelectionChanged, ModifiedChanged, FocusChanged}) || !ev[2].Modified || ev[3].Focused || ev[3].Document != "today" || e.Focused() {
		t.Fatal(ev)
	}
	e.Select(0, 0)
	e.SetFocused(true)
	e.Backspace()
	e.SetFocused(false)
	if _, ok := e.PendingDeletion(); ok {
		t.Fatal("pending deletion outlived focus")
	}
}

func TestFormats(t *testing.T) {
	for _, c := range []struct {
		text string
		a, b int
		want []Kind
	}{
		{"**粗*斜*体**", 6, 6, []Kind{Strong, Emphasis}},
		{"**粗*斜*体**", 2, 5, []Kind{Strong}},
		{"**粗体** 后", 12, 12, nil},
		{"[链接 `x`](u)", 9, 9, []Kind{Link, InlineCode}},
		{"**一**\n**二**", 2, 12, nil},
	} {
		e := New(c.text)
		e.Select(c.a, c.b)
		if got := e.Formats(); !slices.Equal(got, c.want) {
			t.Errorf("%q %d-%d: %v", c.text, c.a, c.b, got)
		}
	}
}

func TestNotify(t *testing.T) {
	e := New("原文")
	var heard, queued int
	e.Notify = func() {
		heard++
		queued = len(e.events)
	}
	e.Select(0, 0)
	e.Type("新")
	e.Load("换")
	if heard == 0 || queued != len(e.events) || heard != len(e.Drain()) {
		t.Fatal(heard, queued)
	}
}

// A save of the document before a Load confirms nothing about the one
// loaded: the receipt is refused and the new text stays saved.
func TestStaleSaveAfterLoad(t *testing.T) {
	e := New("")
	e.Document = "A"
	e.Type("a")
	version := e.Version()
	e.Document = "B"
	e.Load("fresh B")
	if e.Saved(version) || e.Modified() {
		t.Fatal("old receipt accepted", e.Modified())
	}
	// Receipts for the loaded text work as before.
	e.Select(e.Len(), e.Len())
	e.Type("!")
	if !e.Saved(e.Version()) || e.Modified() {
		t.Fatal("receipt for the new text refused")
	}
	if !e.Undo() || !e.Modified() {
		t.Fatal("undo past the save should read as modified")
	}
}

// ModifiedChanged goes once each time Modified turns, whatever turned it,
// and never while it stays.
func TestModifiedChanged(t *testing.T) {
	e := New("")
	told := func() []bool {
		var out []bool
		for _, ev := range e.Drain() {
			if ev.Kind == ModifiedChanged {
				out = append(out, ev.Modified)
			}
		}
		return out
	}
	e.Type("a")
	e.Type("b") // still modified: nothing new
	if got := told(); !slices.Equal(got, []bool{true}) {
		t.Fatal("typing", got)
	}
	v := e.Version()
	e.Type("c")
	if !e.Saved(v) || len(told()) != 0 { // saved "ab", the text is "abc": still modified
		t.Fatal("a receipt behind the text turned nothing")
	}
	if !e.Saved(e.Version()) {
		t.Fatal("receipt refused")
	}
	if got := told(); !slices.Equal(got, []bool{false}) {
		t.Fatal("async save", got)
	}
	e.Undo()
	e.Redo()
	if got := told(); !slices.Equal(got, []bool{true, false}) {
		t.Fatal("undo away from and redo back to the save", got)
	}
	if e.Saved(0) || len(told()) != 0 {
		t.Fatal("unknown receipt")
	}
	e.Type("d")
	e.Load("x")
	if got := told(); !slices.Equal(got, []bool{true, false}) {
		t.Fatal("load", got)
	}
}

// A save request carries the text it asks to save, which later edits or
// a Load do not change.
func TestSaveRequestCarriesItsText(t *testing.T) {
	e := New("")
	e.Document = "A"
	e.Type("A1")
	e.Drain()
	e.RequestSave()
	e.Document = "B"
	e.Load("B")
	var save Event
	for _, ev := range e.Drain() {
		if ev.Kind == SaveRequested {
			save = ev
		}
	}
	if save.Text != "A1" || save.Document != "A" {
		t.Fatal(save)
	}
	if e.Saved(save.Version) || e.Modified() {
		t.Fatal("receipt for A reached B")
	}
}
