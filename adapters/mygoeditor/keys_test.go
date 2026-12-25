package mygoeditor

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lhjZY/asaki-editor"
)

func TestWordAndLineKeys(t *testing.T) {
	v, tt := newTester(t, "Hello brave world", 800, 400)
	e := v.Engine
	press(tt, moveWordLeft, false)
	if e.Selection().Head != len("Hello brave ") {
		t.Fatal(e.Selection())
	}
	press(tt, moveWordLeft, true)
	if e.Selected() != "brave " {
		t.Fatalf("%q", e.Selected())
	}
	press(tt, moveLineEnd, false)
	press(tt, deleteWordBackward, false)
	if e.Text() != "Hello brave " {
		t.Fatalf("%q", e.Text())
	}
	press(tt, deleteLineStart, false)
	if e.Text() != "" {
		t.Fatalf("%q", e.Text())
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	tt.Key(ui.Cmd, ui.KeyZ)
	if e.Text() != "Hello brave world" {
		t.Fatalf("%q", e.Text())
	}
	press(tt, moveDocStart, false)
	if e.Selection().Head != 0 {
		t.Fatal(e.Selection())
	}
	press(tt, moveDocEnd, true)
	if e.Selected() != e.Text() {
		t.Fatal(e.Selection())
	}
}

// ⌘→ on a wrapped line stays on that visual line instead of jumping to
// the start of the next one, and ⌘← returns to the wrap point.
func TestLineKeysFollowWrapping(t *testing.T) {
	words := strings.Repeat("word ", 40)
	v, tt := newTester(t, words, 420, 400)
	e := v.Engine
	e.Select(0, 0)
	tt.Frame()
	press(tt, moveLineEnd, false)
	end := e.Selection().Head
	if end <= 0 || end >= len(words)-1 || words[end] != ' ' {
		t.Fatalf("line end %d", end)
	}
	first := v.layout.caret(v.visual(v.Selection().Caret()))
	press(tt, moveRight, false)
	press(tt, moveRight, false)
	press(tt, moveLineStart, false)
	start := e.Selection().Head
	second := v.layout.caret(v.visual(v.Selection().Caret()))
	if start != end+1 || second.Y <= first.Y {
		t.Fatalf("line start %d after end %d", start, end)
	}
}

func TestVerticalMovesKeepColumn(t *testing.T) {
	v, tt := newTester(t, "一二三四五六七\n短\n一二三四五六七", 800, 400)
	e := v.Engine
	e.Select(len("一二三四五"), len("一二三四五"))
	tt.Frame()
	press(tt, moveDown, false)
	press(tt, moveDown, false)
	want := len("一二三四五六七\n短\n一二三四五")
	if e.Selection().Head != want {
		t.Fatal(e.Selection().Head, want)
	}
	press(tt, moveDown, false)
	if e.Selection().Head != e.Len() {
		t.Fatal("↓ on the last line should reach the end")
	}
}

func TestTypingUndoesAsOneStep(t *testing.T) {
	v, tt := newTester(t, "", 800, 400)
	for _, r := range "Hello World" {
		tt.Type(string(r))
		tt.Advance(80 * time.Millisecond)
	}
	tt.Advance(2 * time.Second)
	tt.Type("!")
	tt.Key(ui.Cmd, ui.KeyZ)
	if v.Engine.Text() != "Hello World" {
		t.Fatalf("%q", v.Engine.Text())
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	if v.Engine.Text() != "" {
		t.Fatalf("%q", v.Engine.Text())
	}
}

func TestSaveShortcutRequestsSave(t *testing.T) {
	v, tt := newTester(t, "草稿", 800, 400)
	tt.Key(ui.Cmd, ui.KeyS)
	tt.Frame()
	if n := len(v.recent); n == 0 || v.recent[n-1].Kind != editor.SaveRequested {
		t.Fatal(v.recent)
	}
}

func TestExpandAndShrinkKeys(t *testing.T) {
	v, tt := newTester(t, "今天天气很好。去散步。", 900, 400)
	v.Engine.Select(len("今天天"), len("今天天"))
	tt.Frame()
	mods := ui.Cmd | ui.Alt | ui.Shift
	for _, step := range []struct {
		key  ui.Key
		want string
	}{{ui.KeyRight, "天气"}, {ui.KeyRight, "今天天气很好。"}, {ui.KeyRight, "今天天气很好。去散步。"},
		{ui.KeyRight, "今天天气很好。去散步。"}, {ui.KeyLeft, "今天天气很好。"}, {ui.KeyLeft, "天气"}, {ui.KeyLeft, ""}, {ui.KeyLeft, ""}} {
		tt.Key(mods, step.key)
		if v.Engine.Selected() != step.want {
			t.Fatalf("%q, want %q", v.Engine.Selected(), step.want)
		}
	}
	if head := v.Engine.Selection().Head; head != len("今天天") {
		t.Errorf("the caret came back at %d", head)
	}
}
