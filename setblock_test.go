package editor_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/lhjZY/asaki-editor"
)

// selecting returns the editor of s without its markers: « is the anchor
// and » the head, or | a caret.
func selecting(s string) *editor.Editor {
	if strings.Contains(s, "|") {
		return at(s)
	}
	var a, h int
	var text strings.Builder
	for _, r := range s {
		switch r {
		case '«':
			a = text.Len()
		case '»':
			h = text.Len()
		default:
			text.WriteRune(r)
		}
	}
	e := editor.New(text.String())
	e.Select(a, h)
	return e
}

// marked writes the selection of e back into its text as selecting reads it.
func marked(e *editor.Editor) string {
	s, t := e.Selection(), e.Text()
	if s.Anchor == s.Head {
		return t[:s.Head] + "|" + t[s.Head:]
	}
	if s.Anchor < s.Head {
		return t[:s.Anchor] + "«" + t[s.Anchor:s.Head] + "»" + t[s.Head:]
	}
	return t[:s.Head] + "»" + t[s.Head:s.Anchor] + "«" + t[s.Anchor:]
}

func TestSetBlock(t *testing.T) {
	type to struct {
		kind  editor.Kind
		level int
	}
	p, h1, h2, h3, q, ul, ol, code := to{editor.Paragraph, 0}, to{editor.Heading, 1}, to{editor.Heading, 2}, to{editor.Heading, 3},
		to{editor.Quote, 0}, to{editor.Bullet, 0}, to{editor.Ordered, 0}, to{editor.CodeBlock, 0}
	for _, tc := range []struct {
		name, in string
		to       to
		want     string
	}{
		// From a paragraph to each kind.
		{"p to h1", "a|bc", h1, "# a|bc"},
		{"p to h3", "a|bc", h3, "### a|bc"},
		{"p to quote", "a|bc", q, "> a|bc"},
		{"p to bullet", "a|bc", ul, "- a|bc"},
		{"p to ordered", "a|bc", ol, "1. a|bc"},
		{"p to code", "a|bc", code, "```\na|bc\n```"},
		{"empty p to bullet", "x\n|\ny", ul, "x\n- |\ny"},
		{"empty p to h2", "|", h2, "## |"},
		// From each kind to a paragraph.
		{"h2 to p", "## a|bc", p, "a|bc"},
		{"quote to p", "> a|bc", p, "a|bc"},
		{"bullet to p", "* a|bc", p, "a|bc"},
		{"nested bullet to p", "- a\n  - b|c", p, "- a\nb|c"},
		{"ordered to p", "12. a|bc", p, "a|bc"},
		{"task to p", "- [x] a|bc", p, "a|bc"},
		{"p to p", "a|bc", p, "a|bc"},
		// Between kinds.
		{"h1 to h2", "# a|bc", h2, "## a|bc"},
		{"h3 to quote", "### a|bc", q, "> a|bc"},
		{"quote to h1", "> a|bc", h1, "# a|bc"},
		{"bullet to ordered", "- a|bc", ol, "1. a|bc"},
		{"ordered to bullet", "3) a|bc", ul, "- a|bc"},
		{"nested bullet keeps indent", "- a\n  - b|c", ol, "- a\n  1. b|c"},
		{"bullet to h1 drops indent", "- a\n  - b|c", h1, "- a\n# b|c"},
		{"task to ordered drops box", "- [ ] a|bc", ol, "1. a|bc"},
		{"task stays bullet", "- [ ] a|bc", ul, "- [ ] a|bc"},
		{"ordered to quote", "1. a|bc", q, "> a|bc"},
		{"h2 to code", "## a|bc", code, "```\na|bc\n```"},
		{"caret in prefix", "#|# abc", p, "|abc"},
		// The same style again.
		{"h1 again", "# a|bc", h1, "a|bc"},
		{"quote again", "> a|bc", q, "a|bc"},
		{"bullet again", "- a|bc", ul, "- a|bc"},
		{"ordered again", "1. a|bc", ol, "1. a|bc"},
		{"code again", "```\na|bc\n```", code, "a|bc"},
		// Several lines.
		{"lines to bullet", "«a\nb\nc»", ul, "- «a\n- b\n- c»"},
		{"lines to ordered", "«a\nb\nc»", ol, "1. «a\n2. b\n3. c»"},
		{"blank lines stay", "«a\n\nb\n  \nc»", ol, "1. «a\n\n2. b\n  \n3. c»"},
		{"blank lines in quote", "«a\n\nb»", q, "> «a\n\n> b»"},
		{"mixed to h2", "«# a\n- b\nc»", h2, "«## a\n## b\n## c»"},
		{"mixed to ordered", "«1. a\n- b\nc»", ol, "«1. a\n2. b\n3. c»"},
		{"all h1 toggle off", "«# a\n# b»", h1, "«a\nb»"},
		{"mixed h1 h2 to h1", "«# a\n## b»", h1, "«# a\n# b»"},
		{"backward selection", "»a\nb«", ul, "- »a\n- b«"},
		{"inside text", "a«b\nc»d\ne", q, "> a«b\n> c»d\ne"},
		{"end at line start", "«a\n»b", ul, "- «a\n»b"},
		{"lines to code", "«- a\n  - b\n\nc»", code, "```\n«a\nb\n\nc»\n```"},
		{"nested ordered", "«a\n  - b\n  - c\nd»", ol, "1. «a\n  1. b\n  2. c\n2. d»"},
		// Numbering goes on from the list above and renumbers after.
		{"continues above", "1. a\n2. b\nc|", ol, "1. a\n2. b\n3. c|"},
		{"renumbers after", "1. a\nb|\n2. c\n3. d", ol, "1. a\n2. b|\n3. c\n4. d"},
		{"keeps nested after", "b|\n1. c\n   1. x\n2. d", ol, "1. b|\n2. c\n   1. x\n3. d"},
		// Code blocks.
		{"unwrap to p", "x\n```go\na|\n  b\n```\ny", p, "x\na|\n  b\ny"},
		{"unwrap from fence line", "```\na\n|```", p, "a|"},
		{"unwrap opening fence", "|```\na\n```", p, "|a"},
		{"unwrap unclosed", "```\na|\nb", p, "a|\nb"},
		{"unwrap empty", "x\n|```\n```\ny", p, "x\n|\ny"},
		{"code to h1", "```\n  a|\n\nb\n```", h1, "# a|\n\n# b"},
		{"code to ordered", "```\na|\nb\n```", ol, "1. a|\n2. b"},
		{"crlf", "«a\r\nb»\r\nc", code, "```\r\n«a\r\nb»\r\n```\r\nc"},
	} {
		e := selecting(tc.in)
		before := e.Text()
		ok := e.SetBlock(tc.to.kind, tc.to.level)
		if got := marked(e); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
			continue
		}
		if ok != (e.Text() != before) {
			t.Errorf("%s: reported %v", tc.name, ok)
		}
		if !ok {
			continue
		}
		// One undo step restores the text and the selection exactly.
		if !e.Undo() || marked(e) != tc.in || e.CanUndo() {
			t.Errorf("%s: undo %q", tc.name, marked(e))
		}
		if !e.Redo() || marked(e) != tc.want {
			t.Errorf("%s: redo %q", tc.name, marked(e))
		}
	}
}

func TestSetBlockEvents(t *testing.T) {
	e := selecting("«a\nb»")
	e.Drain()
	if !e.SetBlock(editor.Bullet, 0) {
		t.Fatal("refused")
	}
	var sources []string
	for _, ev := range e.Drain() {
		if ev.Kind == editor.Changed {
			sources = append(sources, ev.Source)
		}
	}
	if !slices.Equal(sources, []string{"block"}) {
		t.Fatal(sources)
	}
	// Two calls are two undo steps, however close.
	e.SetBlock(editor.Ordered, 0)
	e.Undo()
	if e.Text() != "- a\n- b" {
		t.Fatalf("%q", e.Text())
	}
}

func TestSetBlockRenumberOff(t *testing.T) {
	e := selecting("1. a\nb|\n2. c")
	e.Rules.Renumber = false
	e.SetBlock(editor.Ordered, 0)
	if e.Text() != "1. a\n2. b\n2. c" {
		t.Fatalf("%q", e.Text())
	}
}

func TestSetBlockRefuses(t *testing.T) {
	for name, in := range map[string]string{
		"into code":     "«a\n```\nb»\n```",
		"out of code":   "```\n«a\n```\nb»",
		"two code":      "```\n«a\n```\n```\nb»\n```",
		"code and text": "«```\na\n```\nb»",
	} {
		e := selecting(in)
		for _, k := range []editor.Kind{editor.Paragraph, editor.Heading, editor.Quote, editor.Bullet, editor.Ordered, editor.CodeBlock} {
			if e.CanSetBlock(k, 1) || e.SetBlock(k, 1) {
				t.Errorf("%s: took %s", name, k)
			}
		}
		if _, _, ok := e.Block(); ok {
			t.Errorf("%s: reported a block", name)
		}
	}
	e := at("a|")
	for _, c := range []struct {
		kind  editor.Kind
		level int
	}{{editor.Heading, 0}, {editor.Heading, 7}, {editor.Task, 0}, {editor.Strong, 0}, {editor.Fence, 0}} {
		if e.CanSetBlock(c.kind, c.level) || e.SetBlock(c.kind, c.level) {
			t.Errorf("took %s %d", c.kind, c.level)
		}
	}
	if !e.CanSetBlock(editor.Heading, 6) || !e.CanSetBlock(editor.Bullet, 3) {
		t.Fatal("refused a valid style")
	}
	e.ReadOnly = true
	if e.CanSetBlock(editor.Heading, 1) || e.SetBlock(editor.Heading, 1) || e.Text() != "a" {
		t.Fatal("edited a read-only editor")
	}
	if k, _, ok := e.Block(); !ok || k != editor.Paragraph {
		t.Fatal("read-only editor reports no block")
	}
}

func TestBlock(t *testing.T) {
	for _, tc := range []struct {
		in    string
		kind  editor.Kind
		level int
		ok    bool
	}{
		{"a|", editor.Paragraph, 0, true},
		{"|", editor.Paragraph, 0, true},
		{"## a|", editor.Heading, 2, true},
		{"> a|", editor.Quote, 0, true},
		{"- a|", editor.Bullet, 0, true},
		{"- [x] a|", editor.Bullet, 0, true},
		{"«- a\n- [ ] b»", editor.Bullet, 0, true},
		{"1. a|", editor.Ordered, 0, true},
		{"«# a\n## b»", "", 0, false},
		{"«# a\nb»", "", 0, false},
		{"«# a\n\n# b»", editor.Heading, 1, true},
		{"«\n\n»", editor.Paragraph, 0, true},
		{"«a\n»b", editor.Paragraph, 0, true},
		{"|```go\na\n```", editor.CodeBlock, 0, true},
		{"```go\na|\n```", editor.CodeBlock, 0, true},
		{"```go\na\n|```", editor.CodeBlock, 0, true},
		{"«```go\na\n```»", editor.CodeBlock, 0, true},
		{"```\na|", editor.CodeBlock, 0, true},
		{"«```\na\n```\nb»", "", 0, false},
	} {
		e := selecting(tc.in)
		kind, level, ok := e.Block()
		if kind != tc.kind || level != tc.level || ok != tc.ok {
			t.Errorf("%q: %s %d %v", tc.in, kind, level, ok)
		}
	}
}
