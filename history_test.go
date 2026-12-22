package editor_test

import (
	"testing"
	"time"

	"github.com/lhjZY/asaki-editor"
)

type fakeClock struct{ t time.Time }

func (c *fakeClock) now() time.Time       { return c.t }
func (c *fakeClock) wait(d time.Duration) { c.t = c.t.Add(d) }
func clocked(s string) (*editor.Editor, *fakeClock) {
	e := editor.New(s)
	c := &fakeClock{t: time.Unix(0, 0)}
	e.Clock = c.now
	e.Select(e.Len(), e.Len())
	return e, c
}

func typeEach(e *editor.Editor, c *fakeClock, s string) {
	for _, r := range s {
		e.Type(string(r))
		c.wait(100 * time.Millisecond)
	}
}

func TestTypingMergesIntoOneStep(t *testing.T) {
	e, c := clocked("")
	typeEach(e, c, "Hello World")
	if !e.Undo() || e.Text() != "" || e.CanUndo() {
		t.Fatalf("%q", e.Text())
	}
	if !e.Redo() || e.Text() != "Hello World" || e.Selection().Head != len("Hello World") {
		t.Fatal(e.Text(), e.Selection())
	}
}

func TestPauseMoveAndKindSplitSteps(t *testing.T) {
	e, c := clocked("")
	typeEach(e, c, "ab")
	c.wait(2 * time.Second)
	typeEach(e, c, "cd")
	e.Move(-1, false)
	e.Move(1, false)
	typeEach(e, c, "ef")
	e.Backspace()
	e.Backspace()
	for _, want := range []string{"abcdef", "abcd", "ab", ""} {
		if !e.Undo() || e.Text() != want {
			t.Fatalf("want %q, got %q", want, e.Text())
		}
	}
	if e.Undo() {
		t.Fatal("extra step")
	}
}

// MergeWindow is the longest pause within a step, changes what is typed
// from then on, and at 0 leaves every edit a step.
func TestMergeWindow(t *testing.T) {
	steps := func(window, pause time.Duration) (n int) {
		e, c := clocked("")
		e.Rules.MergeWindow = window
		for _, k := range []string{"今", "天", "写"} {
			e.Type(k)
			c.wait(pause)
		}
		for e.Undo() {
			n++
		}
		return n
	}
	for _, tc := range []struct {
		window, pause time.Duration
		want          int
	}{
		{editor.DefaultMergeWindow, 750 * time.Millisecond, 1},
		{editor.DefaultMergeWindow, 751 * time.Millisecond, 3},
		{2 * time.Second, 2 * time.Second, 1},
		{0, 0, 3},
	} {
		if got := steps(tc.window, tc.pause); got != tc.want {
			t.Errorf("%v apart within %v: %d steps, want %d", tc.pause, tc.window, got, tc.want)
		}
	}
	e, c := clocked("")
	typeEach(e, c, "今天")
	e.Rules.MergeWindow = 0
	typeEach(e, c, "写字")
	for _, want := range []string{"今天写", "今天", ""} {
		if !e.Undo() || e.Text() != want {
			t.Fatalf("got %q, want %q", e.Text(), want)
		}
	}
}

func TestBackspaceMergesAcrossCharacters(t *testing.T) {
	e, c := clocked("今天写计划")
	for range 3 {
		e.Backspace()
		c.wait(50 * time.Millisecond)
	}
	if e.Text() != "今天" || !e.Undo() || e.Text() != "今天写计划" || e.Selection().Head != len("今天写计划") {
		t.Fatal(e.Text(), e.Selection())
	}
}

func TestCorrectionKeepsItsOwnStep(t *testing.T) {
	e, c := clocked("")
	typeEach(e, c, "今天使用")
	typeEach(e, c, "A")
	start, end, ok := e.Correction()
	if e.Text() != "今天使用 A" || !ok || e.Text()[start:end] != " " {
		t.Fatalf("%q %d %d %v", e.Text(), start, end, ok)
	}
	typeEach(e, c, "saki")
	if _, _, ok := e.Correction(); ok {
		t.Fatal("feedback outlived the next edit")
	}
	if !e.Undo() || e.Text() != "今天使用 A" || !e.CanUndoCorrection() || !e.UndoCorrection() || e.Text() != "今天使用A" {
		t.Fatalf("%q", e.Text())
	}
}

func TestCorrectionRangeForSymbols(t *testing.T) {
	e, c := clocked("wait")
	typeEach(e, c, "...")
	start, end, ok := e.Correction()
	if e.Text() != "wait…" || !ok || e.Text()[start:end] != "…" {
		t.Fatalf("%q %v", e.Text(), ok)
	}
	e.Undo()
	if _, _, ok := e.Correction(); ok {
		t.Fatal("undo kept feedback")
	}
	e.Redo()
	if start, end, ok := e.Correction(); !ok || e.Text()[start:end] != "…" {
		t.Fatal("redo lost feedback")
	}
}

func TestWordStep(t *testing.T) {
	const s = "Hello, brave new_world\n第二行 v1.2"
	e := editor.New(s)
	for _, tc := range []struct{ from, dir, want int }{
		{0, 1, 5},
		{5, 1, 12},
		{12, -1, 7},
		{7, -1, 0},
		{len("Hello, brave new_world"), 1, len("Hello, brave new_world\n")},
		{len("Hello, brave new_world\n"), -1, len("Hello, brave new_world")},
		{len(s), -1, len("Hello, brave new_world\n第二行 ")},
	} {
		if got := e.WordStep(tc.from, tc.dir); got != tc.want {
			t.Errorf("WordStep(%d,%d)=%d want %d", tc.from, tc.dir, got, tc.want)
		}
	}
}

func TestEraseIsOneStep(t *testing.T) {
	e, _ := clocked("keep these words")
	if !e.Erase(e.WordStep(e.Len(), -1)) || e.Text() != "keep these " {
		t.Fatalf("%q", e.Text())
	}
	if !e.Erase(0) || e.Text() != "" {
		t.Fatalf("%q", e.Text())
	}
	if !e.Undo() || e.Text() != "keep these " || !e.Undo() || e.Text() != "keep these words" {
		t.Fatalf("%q", e.Text())
	}
}

func TestHistoryLimit(t *testing.T) {
	e, c := clocked("")
	for range editor.HistoryLimit + 20 {
		e.Type("x")
		c.wait(2 * time.Second)
	}
	n := 0
	for e.Undo() {
		n++
	}
	if n != editor.HistoryLimit {
		t.Fatal(n)
	}
}

// A dictionary segmenter only changes how Han and kana runs split. Pieces
// that do not join back into the run fall back to single characters.
func TestSegmenter(t *testing.T) {
	const s = "今天天气很好 Go语言"
	e := editor.New(s)
	if a, b := e.WordAt(len("今天")); s[a:b] != "天" {
		t.Fatalf("default %q", s[a:b])
	}
	e.Segmenter = func(run string) []string {
		switch run {
		case "今天天气很好":
			return []string{"今天", "天气", "很", "好"}
		case "语言":
			return []string{"语言"}
		}
		return []string{"wrong"}
	}
	for _, tc := range []struct {
		at   int
		want string
	}{{0, "今天"}, {len("今天天"), "天气"}, {len("今天天气很好 G"), "Go"}, {len("今天天气很好 Go语"), "语言"}} {
		if a, b := e.WordAt(tc.at); s[a:b] != tc.want {
			t.Errorf("WordAt(%d) = %q, want %q", tc.at, s[a:b], tc.want)
		}
	}
	if got := e.WordStep(0, 1); got != len("今天") {
		t.Fatal(got)
	}
	if got := e.WordStep(len(s), -1); got != len("今天天气很好 Go") {
		t.Fatal(got)
	}
	e.Segmenter = func(string) []string { return []string{"wrong"} }
	if a, b := e.WordAt(0); s[a:b] != "今" {
		t.Fatalf("bad pieces not ignored: %q", s[a:b])
	}
	if a, b := e.LineAt(3); a != 0 || b != len(s) {
		t.Fatal(a, b)
	}
}
