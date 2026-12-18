package editor_test

import (
	"strings"
	"testing"

	"github.com/lhjZY/asaki-editor"
)

// at selects the caret at the first "|" in s and returns the editor of s
// without it.
func at(s string) *editor.Editor {
	i := strings.Index(s, "|")
	e := editor.New(s[:i] + s[i+1:])
	e.Select(i, i)
	return e
}

func withCaret(e *editor.Editor) string {
	h := e.Selection().Head
	return e.Text()[:h] + "|" + e.Text()[h:]
}

func TestNest(t *testing.T) {
	for _, tc := range []struct {
		name, in, want string
		out            bool
	}{
		{"bullet in", "- a\n- |b\n- c", "- a\n  - |b\n- c", false},
		{"bullet out", "- a\n  - |b\n- c", "- a\n- |b\n- c", true},
		{"first item stays", "- |a\n- b", "- |a\n- b", false},
		{"children follow", "- a\n- |b\n  - c\n- d", "- a\n  - |b\n    - c\n- d", false},
		{"ordered in renumbers", "1. a\n2. |b\n3. c", "1. a\n   1. |b\n2. c", false},
		{"ordered out continues", "1. a\n   1. |b\n2. c", "1. a\n2. |b\n3. c", true},
		{"joins sublist", "1. a\n   1. x\n2. |b", "1. a\n   1. x\n   2. |b", false},
		{"task", "- [ ] a\n- [x] |b", "- [ ] a\n  - [x] |b", false},
		{"tab outdent", "- a\n\t- |b", "- a\n- |b", true},
	} {
		e := at(tc.in)
		ok := e.Nest(tc.out)
		if got := withCaret(e); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
		if ok != (tc.in != tc.want) {
			t.Errorf("%s: reported %v", tc.name, ok)
		}
	}
	e := at("段落|")
	if e.Nest(false) {
		t.Fatal("nested a paragraph")
	}
}

func TestNestSelectionAndUndo(t *testing.T) {
	const s = "1. a\n2. b\n3. c\n4. d"
	e := editor.New(s)
	e.Select(strings.Index(s, "b"), strings.Index(s, "c")+1)
	if !e.Nest(false) || e.Text() != "1. a\n   1. b\n   2. c\n2. d" {
		t.Fatalf("%q", e.Text())
	}
	if e.Selected() != "b\n   2. c" {
		t.Fatalf("selection %q", e.Selected())
	}
	e.Undo()
	if e.Text() != s {
		t.Fatalf("undo %q", e.Text())
	}
	// Without renumbering, only the moved items take new numbers.
	e.Rules.Renumber = false
	e.Select(strings.Index(s, "b"), strings.Index(s, "b"))
	e.Nest(false)
	if e.Text() != "1. a\n   1. b\n3. c\n4. d" {
		t.Fatalf("%q", e.Text())
	}
}

func TestEnterLeavesEmptyItemLevelByLevel(t *testing.T) {
	e := at("- a\n  - b\n  - |")
	e.Enter()
	if got := withCaret(e); got != "- a\n  - b\n- |" {
		t.Fatalf("%q", got)
	}
	e.Enter()
	if got := withCaret(e); got != "- a\n  - b\n|" {
		t.Fatalf("%q", got)
	}
	e = at("1. a\n   1. b\n   2. |")
	e.Enter()
	if got := withCaret(e); got != "1. a\n   1. b\n2. |" {
		t.Fatalf("%q", got)
	}
	e = at("> 引用\n> |")
	e.Enter()
	if got := withCaret(e); got != "> 引用\n|" {
		t.Fatalf("%q", got)
	}
}
