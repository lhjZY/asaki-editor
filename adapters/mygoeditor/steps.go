package mygoeditor

import (
	"strings"

	"github.com/lhjZY/asaki-editor"
)

// A list's first level stands a short step in from the prose, its marker
// near the text's edge, and each deeper one a full step, as Incipit sets
// them: in sizes of the prose.
const (
	firstStep = 0.75
	levelStep = 1.6
	// spaceWidth is a written space's width in a line set in by level, as
	// long as all of them stay within the first step.
	spaceWidth = 0.25
)

// listSteps follows the lists down a page, line by line, for how far in
// each line stands. The spaces a line starts with say only which item it
// is under.
type listSteps struct {
	levels []listLevel // the items the last line is under, outermost first
}

type listLevel struct {
	indent int     // the characters before the item's marker
	text   float32 // where its text stands, once it is laid out
}

// next is how far in from the column l stands after its spaces, or 0 for
// a line no list sets in, and its level if it is an item.
func (s *listSteps) next(l editor.Line, size, column float32) (in float32, level int) {
	indent := indentOf(l.Text)
	if indent == len(l.Text) {
		return 0, 0 // between the items of a list, or after it
	}
	n := len(s.levels)
	for n > 0 && s.levels[n-1].indent >= indent {
		n--
	}
	switch l.Kind {
	case editor.Bullet, editor.Ordered, editor.Task:
		s.levels = append(s.levels[:n], listLevel{indent: indent})
		return stepIn(n+1, size, column), n + 1
	case editor.CodeBlock:
		return 0, 0 // its spaces are the code's
	}
	s.levels = s.levels[:n]
	if n == 0 || l.Kind != editor.Paragraph {
		return 0, 0
	}
	return s.levels[n-1].text, 0 // goes on with the item's text
}

// text notes where the text of the line next was last asked of stands.
func (s *listSteps) text(x float32) { s.levels[len(s.levels)-1].text = x }

// stepIn is how far in the markers of a list's level stand, from 1. No
// list takes more than half the column.
func stepIn(level int, size, column float32) float32 {
	return min(size*(firstStep+levelStep*float32(level-1)), column/2)
}

// indentOf counts the spaces and tabs text starts with.
func indentOf(text string) int { return len(text) - len(strings.TrimLeft(text, " \t")) }
