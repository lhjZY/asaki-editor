package editor

import (
	"strings"
	"testing"
)

// atCaret opens text with the caret at its "|", and caretIn is the text
// with the caret put back.
func atCaret(text string) *Editor {
	i := strings.Index(text, "|")
	e := New(text[:i] + text[i+1:])
	e.Select(i, i)
	return e
}

func caretIn(e *Editor) string {
	at := e.Selection().Head
	return e.Text()[:at] + "|" + e.Text()[at:]
}

// Code keeps one empty line at its end; Enter on the second leaves the
// block and takes both, in one step to undo.
func TestEnterLeavesCode(t *testing.T) {
	for _, tc := range []struct{ name, text, want string }{
		{"second empty line", "```go\na\n\n|\n```\nb", "```go\na\n```\n|\nb"},
		{"at the text's end", "```\na\n\n|\n```", "```\na\n```\n|"},
		{"CRLF", "```\r\na\r\n\r\n|\r\n```\r\nb", "```\r\na\r\n```\r\n|\r\nb"},
		{"lines of indent", "```\n  a\n  \n  |\n```\n", "```\n  a\n```\n|\n"},
		{"first empty line", "```go\na\n|\n```\nb", "```go\na\n\n|\n```\nb"},
		{"only empty lines", "```\n\n|\n```", "```\n\n\n|\n```"},
		{"among the code", "```\na\n\n|\nb\n```", "```\na\n\n\n|\nb\n```"},
		{"not closed", "```\na\n\n|", "```\na\n\n\n|"},
	} {
		e := atCaret(tc.text)
		before := e.Text()
		e.Enter()
		if got := caretIn(e); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
		if e.Undo(); e.Text() != before {
			t.Errorf("%s: undone to %q", tc.name, e.Text())
		}
	}
}

// A word in a fence is its backticks, or all that is written after them.
func TestWordInFence(t *testing.T) {
	for _, tc := range []struct{ text, want string }{
		{"```|c++\nx\n```", "c++"},
		{"```objective-|c\nx\n```", "objective-c"},
		{"```go|\nx\n```", "go"},
		{"``` |go title \nx\n```", "go title"},
		{"  ``|`go\nx\n```", "```"},
		{"```|\nx\n```", "```"},
		{"```\nx\n|```", "```"},
		{"```\nfoo |bar\n```", "bar"},
	} {
		e := atCaret(tc.text)
		from, to := e.WordAt(e.Selection().Head)
		if got := e.Text()[from:to]; got != tc.want {
			t.Errorf("%q: %q, want %q", tc.text, got, tc.want)
		}
	}
}
