package editor

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

// Lines outside what LinesSince reports are the lines of that version,
// for any version, across random edits, undo, redo, fences and lists.
func TestLinesSince(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	pieces := []string{"a", "字", "\n", "```\n", "1. ", "- [ ] ", "# ", "**", "\r\n", "😀", "> "}
	for round := range 40 {
		e := New("一\n```go\nx\n```\n1. a\n2. b\n> 引\n")
		snapshots := map[uint64][]Line{0: headers(e)}
		for step := range 120 {
			switch k := r.IntN(10); {
			case k < 6:
				a := r.IntN(e.Len() + 1)
				b := min(e.Len(), a+r.IntN(6))
				if e.Select(a, b) {
					e.Type(pieces[r.IntN(len(pieces))])
				}
			case k < 7:
				e.Enter()
			case k < 8:
				e.Backspace()
			case k < 9:
				e.Undo()
			default:
				e.Redo()
			}
			if step == 60 && round%4 == 0 {
				e.Load(strings.Repeat("新\n", r.IntN(4)))
			}
			snapshots[e.Version()] = headers(e)
		}
		e.Drain()
		now := headers(e)
		for v, then := range snapshots {
			first, old, n, ok := e.LinesSince(v)
			if !ok {
				continue
			}
			if len(then)-old != len(now)-n {
				t.Fatalf("round %d since %d: %d lines then, %d now, range %d %d %d", round, v, len(then), len(now), first, old, n)
			}
			same := func(a, b Line) bool {
				return a.ID == b.ID && a.Text == b.Text && a.Ending == b.Ending && a.Kind == b.Kind && a.Level == b.Level &&
					a.Prefix == b.Prefix && a.Checked == b.Checked && a.Language == b.Language
			}
			for i := range first {
				if !same(then[i], now[i]) {
					t.Fatalf("round %d since %d: line %d before the range changed: %+v → %+v", round, v, i, then[i], now[i])
				}
			}
			for i := first + old; i < len(then); i++ {
				if !same(then[i], now[i+n-old]) {
					t.Fatalf("round %d since %d: line %d after the range changed", round, v, i)
				}
			}
		}
		if _, _, _, ok := e.LinesSince(e.Version() + 1); ok {
			t.Fatal("a version to come")
		}
	}
}

func headers(e *Editor) []Line {
	var out []Line
	for i := range e.LineCount() {
		out = append(out, e.LineHeader(i))
	}
	return slices.Clip(out)
}

// A Load ends what LinesSince can tell about the text before it.
func TestLinesSinceLoad(t *testing.T) {
	e := New("a\nb")
	e.Type("x")
	v := e.Version()
	e.Load("c")
	if _, _, _, ok := e.LinesSince(v); ok {
		t.Fatal("across a load")
	}
	if first, old, now, ok := e.LinesSince(e.Version()); !ok || first != 0 || old != 0 || now != 0 {
		t.Fatal(first, old, now, ok)
	}
}
