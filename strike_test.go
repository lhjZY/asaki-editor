package editor_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/lhjZY/asaki-editor"
)

func TestStrikeParsing(t *testing.T) {
	for _, tc := range []struct{ text, want string }{
		{"~~删除~~", "strike:删除"},
		{"这是~~删除~~线", "strike:删除"},
		{"a ~~gone~~ b", "strike:gone"},
		{"~单~", ""},
		{"~~~三~~~", ""},
		{"~~未闭合", ""},
		{"a ~~ b ~~", ""},
		{`\~~a~~`, `escape:~`},
		{`~~a\~~~`, `strike:a\~ escape:~`},
		{`~~a\~b~~`, `strike:a\~b escape:~`},
		{"**~~粗删~~**", "strong:~~粗删~~ strike:粗删"},
		{"~~**粗**删~~", "strike:**粗**删 strong:粗"},
		{"~~*斜*~~ **粗**", "strike:*斜* emphasis:斜 strong:粗"},
		{"`~~代码~~` ~~删~~", "inlineCode:~~代码~~ strike:删"},
		{"~~a `b~~` c~~", "strike:a `b~~` c inlineCode:b~~"},
		{"[~~旧~~](u)", "link:~~旧~~ strike:旧"},
		{"# ~~标题~~", "strike:标题"},
	} {
		if got := spansOf(t, tc.text); got != tc.want {
			t.Errorf("%q: %q, want %q", tc.text, got, tc.want)
		}
	}
	// No span reaches across lines.
	e := editor.New("~~a\nb~~")
	if len(e.Line(0).Spans) != 0 || len(e.Line(1).Spans) != 0 {
		t.Fatal("strike across lines")
	}
	// Code blocks hold no spans.
	if e := editor.New("```\n~~a~~\n```"); len(e.Line(1).Spans) != 0 {
		t.Fatal("strike in a code block")
	}
}

func TestStrikeToggle(t *testing.T) {
	const s = "保留这句话"
	e := editor.New(s)
	at := strings.Index(s, "这句")
	e.Select(at, at+len("这句"))
	if !e.CanToggle(editor.Strike) || !e.Toggle(editor.Strike) || e.Text() != "保留~~这句~~话" || e.Selected() != "这句" {
		t.Fatalf("%q %q", e.Text(), e.Selected())
	}
	if got := e.Formats(); !slices.Equal(got, []editor.Kind{editor.Strike}) {
		t.Fatal(got)
	}
	// Off again from the text alone or from the whole span.
	if !e.Toggle(editor.Strike) || e.Text() != s || e.Selected() != "这句" {
		t.Fatalf("off: %q %q", e.Text(), e.Selected())
	}
	e.Toggle(editor.Strike)
	e.Select(at, at+len("~~这句~~"))
	if !e.Toggle(editor.Strike) || e.Text() != s {
		t.Fatalf("off from markers: %q", e.Text())
	}
	// One undo step each, source "format".
	e.Select(at, at+len("这句"))
	e.Drain()
	e.Toggle(editor.Strike)
	for _, ev := range e.Drain() {
		if ev.Kind == editor.Changed && ev.Source != "format" {
			t.Fatal(ev.Source)
		}
	}
	if !e.Undo() || e.Text() != s || e.Selected() != "这句" {
		t.Fatalf("undo: %q", e.Text())
	}

	// Strike nests with bold, either way round.
	e = editor.New("**粗体中的删除**")
	at = strings.Index(e.Text(), "删除")
	e.Select(at, at+len("删除"))
	if !e.Toggle(editor.Strike) || e.Text() != "**粗体中的~~删除~~**" {
		t.Fatalf("%q", e.Text())
	}
	if got := e.Formats(); !slices.Equal(got, []editor.Kind{editor.Strong, editor.Strike}) {
		t.Fatal(got)
	}
	e = editor.New("~~删除中的粗体~~")
	at = strings.Index(e.Text(), "粗体")
	e.Select(at, at+len("粗体"))
	if !e.Toggle(editor.Strong) || e.Text() != "~~删除中的**粗体**~~" {
		t.Fatalf("%q", e.Text())
	}

	// Not inside code, across a marker, over a ~~ or in a read-only editor.
	for _, c := range []struct {
		text, sel string
	}{
		{"`代码`", "代码"},
		{"~~删除~~", "~~删"},
		{"a~~b", "a~~b"},
		{" a", " a"},
	} {
		e := editor.New(c.text)
		i := strings.Index(c.text, c.sel)
		e.Select(i, i+len(c.sel))
		if e.CanToggle(editor.Strike) || e.Toggle(editor.Strike) {
			t.Errorf("%q: toggled %q", c.text, c.sel)
		}
	}
	e = editor.New("ab")
	e.Select(0, 2)
	e.ReadOnly = true
	if e.CanToggle(editor.Strike) || e.Toggle(editor.Strike) {
		t.Fatal("toggled a read-only editor")
	}
}

func TestStrikeFormatsAtCaret(t *testing.T) {
	e := editor.New("a ~~删除~~ b")
	for off, want := range map[int][]editor.Kind{
		len("a ~~"):      {editor.Strike},
		len("a ~~删"):     {editor.Strike},
		len("a ~~删除"):    {editor.Strike},
		len("a ~"):       nil,
		len("a ~~删除~~ "): nil,
	} {
		e.Select(off, off)
		if got := e.Formats(); !slices.Equal(got, want) {
			t.Errorf("%d: %v", off, got)
		}
	}
	// The markers show while the caret is between them.
	s := e.Line(0).Spans[0]
	if !s.Reveal(len("a ~~")) || s.Reveal(len("a ")) || s.Reveal(len("a ~~删除~~")) {
		t.Fatal("reveal")
	}
}
