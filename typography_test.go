package editor_test

import (
	"testing"

	"github.com/lhjZY/asaki-editor"
)

func typeRunes(e *editor.Editor, s string) {
	for _, r := range s {
		e.Type(string(r))
	}
}

func TestTypographyKeystrokes(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		// Punctuation width follows the text around it, past closing marks.
		{"什么?!", "什么？！"},
		{"中文,,", "中文，，"},
		{"“好”,", "“好”，"},
		{"用Go,很好", "用 Go，很好"},
		{"第3.", "第 3."},
		{"中文3.14", "中文 3.14"},
		{"12:30", "12:30"},
		{"e.g.很", "e.g.很"},
		// Korean keeps Western punctuation but still spaces Latin text.
		{"한글,Go", "한글, Go"},
		{"日本語です,OK", "日本語です，OK"},
		// Symbols.
		{"中文...", "中文……"},
		{"中文--", "中文——"},
		{"wait...", "wait…"},
		{"a--b", "a—b"},
		{"a---b", "a—b"},
		// Markdown that is made of hyphens stays as typed.
		{"---", "---"},
		{"- -", "- -"},
		// Quotes stay straight and pair as typed. A period after a closing
		// quote moves inside it, and an apostrophe after a letter curls.
		{`他说"你好"`, `他说"你好"`},
		{`say "hi"`, `say "hi"`},
		{`"word".`, `"word."`},
		{"can't", "can’t"},
		{"'tis", "'tis'"},
		// Brackets: full width around Chinese, half width around code.
		{"中文(说明)", "中文（说明）"},
		{"call f(x)", "call f(x)"},
		{"中文 (English)", "中文 (English)"},
		{"（Go)", "（Go）"},
	} {
		e := editor.New("")
		typeRunes(e, tc.input)
		if e.Text() != tc.want {
			t.Errorf("%q => %q, want %q", tc.input, e.Text(), tc.want)
		}
	}
}

func TestTableRowKeepsHyphens(t *testing.T) {
	e := editor.New("| a |\n")
	e.Select(e.Len(), e.Len())
	typeRunes(e, "|--")
	if e.Text() != "| a |\n|--" {
		t.Fatalf("%q", e.Text())
	}
}

// Punctuation and spacing inside literal tokens stay as typed.
func TestTypographySparesLiterals(t *testing.T) {
	for _, s := range []string{
		"https://example.com/a--b",
		"写信给 me@example.com...",
		"路径 /usr/local--old",
		"打开 ./a--b",
		`目录 C:\a--b`,
		"公式 $a--b$",
		"`fmt.Println(\"中文Go\")`",
	} {
		e := editor.New("")
		typeRunes(e, s)
		if e.Text() != s {
			t.Errorf("%q => %q", s, e.Text())
		}
	}
	e := editor.New("")
	typeRunes(e, "价格$5,很便宜")
	if e.Text() != "价格$5，很便宜" {
		t.Fatalf("dollar amount read as math: %q", e.Text())
	}
}

func TestCorrectionsUndoToTyped(t *testing.T) {
	for _, tc := range []struct{ input, want, typed string }{
		{"中文...", "中文……", "中文。。."},
		{"中文--", "中文——", "中文--"},
		{`"word".`, `"word."`, `"word".`},
		{"用Go,很", "用 Go，很", "用 Go,很"},
	} {
		e := editor.New("")
		typeRunes(e, tc.input)
		if e.Text() != tc.want || !e.UndoCorrection() || e.Text() != tc.typed {
			t.Errorf("%q: %q then %q, want %q", tc.input, tc.want, e.Text(), tc.typed)
		}
	}
	e := editor.New("中文")
	e.Select(e.Len(), e.Len())
	e.Type("(")
	if e.Text() != "中文（）" || !e.UndoCorrection() || e.Text() != "中文()" || e.Selection().Head != len("中文(") {
		t.Fatal(e.Text(), e.Selection())
	}
}

func TestRulesSwitchOffShaping(t *testing.T) {
	e := editor.New("")
	e.Rules.Quotes = false
	e.Rules.FullWidth = false
	typeRunes(e, `中文"好".(注)`)
	if e.Text() != `中文"好".(注)` {
		t.Fatalf("%q", e.Text())
	}
}
