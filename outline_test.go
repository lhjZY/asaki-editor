package editor

import (
	"math/rand"
	"slices"
	"strings"
	"testing"
)

func TestOutline(t *testing.T) {
	e := New("前言\n# 第一章 **重点**\n\n## \n## 见 [文档](https://a.b/c) 与 `code`\n```\n# 注释\n```\n> # 引用\n###   多个   空格\n#标签\n")
	want := []Section{{1, 1, "第一章 重点"}, {4, 2, "见 文档 与 code"}, {9, 3, "多个 空格"}}
	if got := e.Outline(); !slices.Equal(got, want) {
		t.Fatalf("%+v, want %+v", got, want)
	}
	if got := New("").Outline(); len(got) != 0 {
		t.Fatal(got)
	}
	// Writing in a paragraph keeps the very list.
	was := e.Outline()
	e.Select(0, 0)
	e.Replace("写")
	if got := e.Outline(); &got[0] != &was[0] {
		t.Fatal("read again")
	}
	e.Load("# 另一篇")
	if got := e.Outline(); !slices.Equal(got, []Section{{0, 1, "另一篇"}}) {
		t.Fatal(got)
	}
}

// However the text changes, the outline kept is what reading the whole
// text again gives.
func TestOutlineFollowsEdits(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	pieces := []string{"# a", "## b\n", "\n", "文字", "```\n", "### c\n\n", " ", "#", "**x**"}
	e := New(strings.Repeat("# one\ntext\n## two\n", 5))
	for i := range 4000 {
		at := func() int { return e.doc.start(r.Intn(e.LineCount())) }
		switch r.Intn(6) {
		case 0:
			e.Undo()
		case 1:
			e.Redo()
		case 2:
			e.Select(at(), at())
			e.Replace("")
		default:
			p := at()
			e.Select(p, p)
			e.Replace(pieces[r.Intn(len(pieces))])
		}
		if r.Intn(3) == 0 {
			continue // several edits between two looks
		}
		if got, want := e.Outline(), New(e.Text()).Outline(); !slices.Equal(got, want) {
			t.Fatalf("edit %d: %+v, want %+v in %q", i, got, want, e.Text())
		}
	}
}
