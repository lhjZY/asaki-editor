package mygoeditor

import (
	"math"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/lhjZY/asaki-editor"
	"github.com/lhjZY/asaki-editor/settings"
)

// stepped is a view with headings' marks in view and lists set in by level.
func stepped(t *testing.T, s string, w, h float32) (*testView, *ui.Tester) {
	t.Helper()
	v, tt := newTester(t, s, w, h)
	c := settings.Default()
	c.Typography.HeadingMarks, c.Typography.ListSteps = true, true
	v.SetSettings(c)
	tt.Frame()
	if v.Settings() != c {
		t.Fatal(v.Settings())
	}
	return v, tt
}

// at is where the caret stands before the column-th UTF-16 unit of a row.
func (v *testView) at(row, column int) float32 { return v.layout.rows[row].caretAt(column).X }

func close(a, b float32) bool { return math.Abs(float64(a-b)) < 0.6 }

// A heading's signs stay as the caret leaves it, and its text where it was.
func TestHeadingMarksStay(t *testing.T) {
	const text = "## 标题\n\n正文"
	v, tt := stepped(t, text, 900, 400)
	away := v.at(0, 3)
	if away < v.typo.size || len(v.gaps) != 0 {
		t.Fatalf("the heading's text stands at %v, its signs hidden: %v", away, v.gaps)
	}
	v.Engine.Select(3, 3)
	tt.Frame()
	tt.Advance(1e9)
	if got := v.at(0, 3); got != away {
		t.Errorf("the heading's text moved from %v to %v with the caret", away, got)
	}
	v, _ = newTester(t, text, 900, 400)
	if len(v.gaps) != 1 {
		t.Errorf("unset, the signs hide off the caret: %v", v.gaps)
	}
}

// Each level stands a step in from the one above, whatever spaces or tabs
// it was written with, and what wraps or goes on with an item stands under
// its text.
func TestListLevelsStepIn(t *testing.T) {
	const long = "很长的一项很长的一项很长的一项很长的一项很长的一项很长的一项很长的一项很长的一项很长的一项"
	first, second, third := float32(0.75*17), float32(2.35*17), float32(3.95*17)
	for _, c := range []struct {
		name, text string
		marker     []int // the units before each line's marker
		want       []float32
	}{
		{"two spaces", "- a\n  - b\n    - c\n- d", []int{0, 2, 4, 0}, []float32{first, second, third, first}},
		{"four spaces", "1. a\n    1. b\n        - c", []int{0, 4, 8}, []float32{first, second, third}},
		{"tabs", "- a\n\t- b\n\t\t- c\n\t- d", []int{0, 1, 2, 1}, []float32{first, second, third, second}},
		{"loose", "- a\n\n  - b", []int{0, 0, 2}, []float32{first, 0, second}},
		{"ended by prose", "- a\n  - b\n\n正文\n\n- c", []int{0, 2, 0, 0, 0, 0}, []float32{first, second, 0, 0, 0, first}},
		{"task", "- [ ] a\n  - [x] b", []int{0, 2}, []float32{first, second}},
		{"many spaces", "        - a\n\t\t\t\t\t- b", []int{8, 5}, []float32{first, first}},
		{"ended, then indented", "- a\n  - b\n\n正文\n\n    - c", []int{0, 2, 0, 0, 0, 4}, []float32{first, second, 0, 0, 0, first}},
		{"code between", "- a\n  ```\nx\n  ```\n  - b", []int{0, 0, 0, 0, 2}, []float32{first, 0, 0, 0, second}},
		{"others in an item", "- a\n  ```\n  x\n  ```", []int{0, 0, 0, 0}, []float32{first, 0, 0, 0}},
		{"written in", "  - a\n  - b", []int{2, 2}, []float32{first, first}},
	} {
		v, _ := stepped(t, c.text, 900, 600)
		for i, want := range c.want {
			if got := v.at(i, c.marker[i]); !close(got, want) {
				t.Errorf("%s: line %d stands at %.1f, want %.1f", c.name, i, got, want)
			}
			if row := v.layout.rows[i]; row.line.Kind == editor.Task && !close(row.task.X, want) {
				t.Errorf("%s: line %d has its box at %.1f, want %.1f", c.name, i, row.task.X, want)
			}
			if got := v.at(i, 0); got < 0 {
				t.Errorf("%s: line %d starts at %.1f, off the column", c.name, i, got)
			}
		}
	}

	v, tt := stepped(t, "- "+long+long+"\n  接着写"+long+long+"\n    - 下一层", 600, 600)
	item := v.at(0, 2)
	for i, column := range []int{2, 2} {
		row := v.layout.rows[i]
		if row.height < row.firstBottom+1 {
			t.Fatalf("line %d does not wrap", i)
		}
		if got := v.at(i, column); !close(got, item) {
			t.Errorf("line %d starts at %.1f, the item's text at %.1f", i, got, item)
		}
		if row.x1 != v.layout.rows[0].x1 || !close(row.x1, item) {
			t.Errorf("line %d goes on at %.1f, the item's text at %.1f", i, row.x1, item)
		}
		for _, l := range row.text.Lines {
			if l.X+l.Width+row.dx(l.Y+1) > v.width-2*v.left+1 {
				t.Errorf("line %d runs past the column", i)
			}
		}
	}

	// A click lands where the text is drawn.
	r := v.layout.rows[2].caretAt(7)
	tt.ClickAt(ui.Point{X: v.left + r.X + 1, Y: v.top - v.scroll + v.layout.rows[2].top + r.Y + r.H/2})
	if got, want := v.Engine.Selection().Head, v.layout.rows[2].line.Start+6; got != want && got != want+3 {
		t.Errorf("the click went to %d, want by %d", got, want)
	}
}

// Nesting moves an item and what is under it, and the hints stand where the
// marker is and would go.
func TestNestedItemsStepAgain(t *testing.T) {
	v, tt := stepped(t, "- a\n- b\n  - c", 900, 600)
	v.Engine.Select(len("- a\n- b"), len("- a\n- b"))
	tt.Frame()
	before := v.at(2, 2)
	v.Engine.Nest(false)
	tt.Frame()
	tt.Advance(1e9)
	size := v.typo.size
	if got := v.at(1, 2); !close(got, 2.35*size) {
		t.Errorf("the nested item stands at %.1f", got)
	}
	if got := v.at(2, 4); !close(got-before, 1.6*size) {
		t.Errorf("the item under it moved by %.1f", got-before)
	}
	for _, g := range v.Engine.Guides() {
		if g.Command == editor.GuideOutdent {
			if x := v.guidePlace(g)[0]; !close(x, 0.75*size) {
				t.Errorf("the hint to move out stands at %.1f", x)
			}
			return
		}
	}
	t.Error("no hint to move out")
}

// However narrow the column and deep the list, a marker stands at its
// level, text wraps under text, and the hint to move out is where the
// marker then goes.
func TestStepsInANarrowColumn(t *testing.T) {
	for _, indent := range []string{"  ", "    ", "\t"} {
		for _, item := range []string{"- configurationconfiguration", "- [ ] x"} {
			for level := 2; level <= 12; level++ {
				var text string
				for i := range level {
					text += strings.Repeat(indent, i) + item + "\n"
				}
				text = strings.TrimSuffix(text, "\n")
				v, tt := stepped(t, text, 260, 600)
				column := v.width - 2*v.left
				row := v.layout.rows[level-1]
				lead := len(indent) * (level - 1)
				want := min(v.typo.size*(0.75+1.6*float32(level-1)), column/2)
				if got := row.caretAt(lead); !close(got.X, want) || got.Y > 1 {
					t.Errorf("%q level %d: marker at %v, want %.1f on the first line", indent, level, got, want)
				}
				if row.x1 <= want {
					t.Errorf("%q level %d: text wraps to %.1f, left of its marker", indent, level, row.x1)
				}
				var hint float32 = -1
				for _, g := range v.Engine.Guides() {
					if g.Command == editor.GuideOutdent {
						hint = v.guidePlace(g)[0]
					}
				}
				v.Engine.Nest(true)
				tt.Frame()
				row = v.layout.rows[level-1]
				if got := row.caretAt(indentOf(row.line.Text)).X; hint >= 0 && !close(got, hint) {
					t.Errorf("%q level %d: the hint stood at %.1f, the marker went to %.1f", indent, level, hint, got)
				}
			}
		}
	}
}

// Turning the steps off gives the spaces their width back.
func TestStepsTurnOff(t *testing.T) {
	const text = "- a\n    - b\n      接着"
	v, tt := stepped(t, text, 900, 400)
	v.SetSettings(settings.Default())
	tt.Frame()
	fresh, _ := newTester(t, text, 900, 400)
	for i := range v.layout.rows {
		if got, want := v.at(i, 4), fresh.at(i, 4); i > 0 && got != want {
			t.Errorf("line %d: %v, want %v", i, got, want)
		}
	}
}

// What an input method composes among a line's leading spaces moves only
// what comes after it.
func TestComposingInLeadingSpaces(t *testing.T) {
	v, tt := stepped(t, "- a\n    - b", 500, 300)
	v.Engine.Select(len("- a\n"), len("- a\n"))
	tt.Frame()
	start := v.at(1, 0)
	for _, s := range []string{"w", "wo", "women"} {
		tt.Compose(s, len(s))
		tt.Frame()
		if got := v.at(1, 0); !close(got, start) || v.at(1, len(s)) <= start {
			t.Errorf("composing %q the line starts at %.1f, not %.1f", s, got, start)
		}
	}
}
