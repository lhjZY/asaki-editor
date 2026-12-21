package mygoeditor

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lhjZY/asaki-editor"
)

func TestBlockKeys(t *testing.T) {
	v, tt := newTester(t, "标题", 600, 300)
	e := v.Engine
	tt.Key(ui.Cmd, ui.KeyEqual)
	size := v.typo.size
	for _, c := range []struct {
		mods ui.Modifiers
		key  ui.Key
		want string
	}{
		{ui.Cmd | ui.Alt, ui.Key2, "## 标题"},
		{ui.Cmd | ui.Alt, ui.Key1, "# 标题"},
		{ui.Cmd | ui.Alt, ui.Key3, "### 标题"},
		{ui.Cmd | ui.Alt, ui.Key0, "标题"},
		// ⌥⌘0 on a paragraph changes nothing and still is not ⌘0.
		{ui.Cmd | ui.Alt, ui.Key0, "标题"},
		{ui.Cmd | ui.Shift, ui.Key8, "- 标题"},
		{ui.Cmd | ui.Shift, ui.Key7, "1. 标题"},
		{ui.Cmd | ui.Alt, ui.Key0, "标题"},
	} {
		tt.Key(c.mods, c.key)
		if e.Text() != c.want {
			t.Fatalf("%v %v: %q, want %q", c.mods, c.key, e.Text(), c.want)
		}
		if e.Selection().Head != len(e.Text()) {
			t.Fatalf("caret %d in %q", e.Selection().Head, e.Text())
		}
	}
	if v.typo.size != size {
		t.Fatalf("size %v, want %v", v.typo.size, size)
	}
	tt.Key(ui.Cmd, ui.Key0)
	if v.typo.size != defaultSize || e.Text() != "标题" {
		t.Fatal("⌘0 no longer resets the size", v.typo.size)
	}
	// Each key is one undo step.
	tt.Key(ui.Cmd|ui.Alt, ui.Key1)
	tt.Key(ui.Cmd|ui.Shift, ui.Key8)
	tt.Key(ui.Cmd, ui.KeyZ)
	if e.Text() != "# 标题" {
		t.Fatalf("%q", e.Text())
	}
	e.ReadOnly = true
	tt.Key(ui.Cmd|ui.Alt, ui.Key2)
	if e.Text() != "# 标题" {
		t.Fatal("read-only editor changed")
	}
}

func TestCodeKey(t *testing.T) {
	const s = "运行 make 命令"
	v, tt := newTester(t, s, 600, 300)
	e := v.Engine
	at := strings.Index(s, "make")
	e.Select(at, at+len("make"))
	tt.Key(ui.Cmd, ui.KeyE)
	if e.Text() != "运行 `make` 命令" || e.Selected() != "make" {
		t.Fatalf("%q %q", e.Text(), e.Selected())
	}
	tt.Key(ui.Cmd, ui.KeyE)
	if e.Text() != s {
		t.Fatalf("%q", e.Text())
	}
}

// Struck text is muted with a line through it; its markers hide and show
// as the others do.
func TestStrikeShows(t *testing.T) {
	const s = "前~~删除~~后"
	v, tt := newTester(t, s+"\n", 600, 300)
	tt.Advance(time.Second)
	tt.Frame()
	row := v.layout.rows[0]
	if got := row.length; got != ui.UTF16Len("前删除后") {
		t.Fatalf("visible length %d", got)
	}
	var struck string
	for _, r := range row.runs {
		if r.strike {
			struck += string([]rune("前删除后")[r.start:r.end])
			if r.ink != color(v.th.Secondary) {
				t.Fatal("struck text keeps the text colour")
			}
		}
	}
	if struck != "删除" {
		t.Fatalf("struck %q", struck)
	}
	v.Engine.Select(len("前~~删"), len("前~~删"))
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if got := v.layout.rows[0].length; got != ui.UTF16Len(s) {
		t.Fatalf("markers hidden at the caret: %d", got)
	}
	if got := v.Engine.Formats(); len(got) != 1 || got[0] != editor.Strike {
		t.Fatal(got)
	}
}
