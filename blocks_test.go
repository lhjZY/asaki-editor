package editor_test

import (
	"testing"

	"github.com/lhjZY/asaki-editor"
)

func TestLinkTargets(t *testing.T) {
	for _, tc := range []struct{ text, url string }{
		{"[Go](https://en.wikipedia.org/wiki/Go_(programming_language))", "https://en.wikipedia.org/wiki/Go_(programming_language)"},
		{"[笔记](./notes/a.md) 之后", "./notes/a.md"},
		{"[坏](https://a.com/x)y)", "https://a.com/x"},
		{"[空]()", ""},
		{"[空格](a b)", ""},
		{"[不配对](https://a.com/(x)", ""},
	} {
		e := editor.New(tc.text)
		url := ""
		if s, ok := e.LinkAt(1); ok {
			url = s.URL
		}
		if url != tc.url {
			t.Errorf("%q: %q, want %q", tc.text, url, tc.url)
		}
	}
	for url, kind := range map[string]editor.LinkKind{
		"https://example.com":  editor.WebLink,
		"HTTP://EXAMPLE.COM":   editor.WebLink,
		"mailto:a@b.c":         editor.MailLink,
		"./a.md":               editor.RelativeLink,
		"#标题":                  editor.RelativeLink,
		"notes/a:b.md":         editor.RelativeLink,
		`C:\notes\a.md`:        editor.RelativeLink,
		"file:///tmp/a":        editor.OtherLink,
		"obsidian://open":      editor.OtherLink,
		"javascript:alert(1)":  editor.UnsafeLink,
		" JavaScript:alert(1)": editor.UnsafeLink, // browsers drop the leading space
		"data:text/html,<b>":   editor.UnsafeLink,
	} {
		if got := editor.LinkKindOf(url); got != kind {
			t.Errorf("%q: %s, want %s", url, got, kind)
		}
	}
	if editor.ValidLink("x", "javascript:alert(1)") || editor.ValidLink("x", "https://a.com/(x") || !editor.ValidLink("x", "https://a.com/(x)") {
		t.Fatal("ValidLink")
	}
	e := editor.New("[x](javascript:alert(1))")
	if _, ok := e.LinkAt(1); !ok || e.RequestLink(1) {
		t.Fatal("a script link was requested")
	}
}

func TestSetLinkKeepsParentheses(t *testing.T) {
	e := editor.New("维基")
	e.Select(0, e.Len())
	const url = "https://en.wikipedia.org/wiki/Go_(programming_language)"
	if !e.SetLink("维基", url) {
		t.Fatal("refused")
	}
	if s, ok := e.LinkAt(1); !ok || s.URL != url {
		t.Fatalf("%q", e.Text())
	}
}

// Typing in a link's address leaves it as typed; its label is prose.
func TestTypographyAroundLinks(t *testing.T) {
	e := at("[说明](https://a.com/x|)")
	typeRunes(e, "--y,中")
	if e.Text() != "[说明](https://a.com/x--y,中)" {
		t.Fatalf("address changed: %q", e.Text())
	}
	e = at("[说明|](https://a.com)")
	typeRunes(e, "Go")
	if e.Text() != "[说明 Go](https://a.com)" {
		t.Fatalf("label: %q", e.Text())
	}
}

func TestSetCodeLanguage(t *testing.T) {
	e := editor.New("```\ncode\n```")
	if !e.SetCodeLanguage(0, "go") || e.Text() != "```go\ncode\n```" || e.Line(0).Language != "go" {
		t.Fatalf("%q", e.Text())
	}
	e = editor.New("  ```js title=a.js\ncode\n```")
	e.SetCodeLanguage(0, "ts")
	if e.Text() != "  ```ts title=a.js\ncode\n```" {
		t.Fatalf("%q", e.Text())
	}
	e.SetCodeLanguage(0, "")
	if e.Text() != "  ```title=a.js\ncode\n```" {
		t.Fatalf("%q", e.Text())
	}
	e.Undo()
	if e.Text() != "  ```ts title=a.js\ncode\n```" {
		t.Fatalf("undo %q", e.Text())
	}
	if e.SetCodeLanguage(1, "go") || e.SetCodeLanguage(0, "a b") || editor.New("```\ncode\n```").SetCodeLanguage(2, "go") {
		t.Fatal("set a language off an opening fence")
	}
}

func TestCodeEnterIndents(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"```go\nfunc f() {|}\n```", "```go\nfunc f() {\n    |\n}\n```"},
		{"```go\n    if x {|\n```", "```go\n    if x {\n        |\n```"},
		{"```py\n    call(|)\n```", "```py\n    call(\n        |\n    )\n```"},
		{"```\n  plain|\n```", "```\n  plain\n  |\n```"},
	} {
		e := at(tc.in)
		e.Enter()
		if got := withCaret(e); got != tc.want {
			t.Errorf("%q: %q, want %q", tc.in, got, tc.want)
		}
	}
}
