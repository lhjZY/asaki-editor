package mygoeditor

import (
	"math"
	"sort"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lhjZY/asaki-editor"
	"github.com/lhjZY/asaki-editor/motion"
)

// A sheet is an index over retained MyGo layouts. Paragraphs exclude line
// endings. Their visual UTF-16 starts still count the original LF or CRLF.
type sheet struct {
	rows   []*paragraph
	height float32
}

type markerState struct {
	motion.Transition
	hidden bool
}

// run is a piece of a paragraph painted one way. Its bounds are runes of
// the shaped text, as MyGo's layouts count.
type run struct {
	start, end int
	ink        style.Color // zero: the text colour
	background bool        // inline code's surface
	underline  bool
	strike     bool
}

type paragraph struct {
	line                     editor.Line
	task                     ui.Rect
	code                     codeLine
	text                     *ui.TextLayout
	runs                     []run
	units                    []int // UTF-16 offset of each rune and the end; nil when they match
	start, length            int
	top, height, size, width float32
	gaps                     []gap
	heading                  motion.Transition
	markers                  map[int]*markerState
	reveal                   []int // the spans whose markers show
	active, moving           bool  // active: the caret is on a heading or quote
	// The first visual line is drawn x0 in from the column and the lines
	// after it x1, so list text hangs past its marker and quotes indent.
	x0, x1, firstBottom float32
	// in is how far the line's text after its spaces stands from the
	// column, its list marker included, where lists are set in by level;
	// 0 leaves the spaces to set it in (steps.go).
	in    float32
	level int // the item's level in its list, from 1; 0 for other lines
	// A code line does not wrap: wide is its length, and pan how far its
	// block is scrolled across, nil for other lines (across.go).
	wide   float32
	pan    *pan
	prefix int // visible UTF-16 units of the list or quote prefix
	// partway: a marker was still opening or closing when the text was laid
	// out, so the layout is a little narrower than one made now.
	partway bool
	// room is the height the line takes in the column: its own, or more
	// while the room a shorter wrap left closes.
	room motion.Spring
	// A picture's row: the picture, its box in the row, and its
	// description once painted.
	picture editor.Image
	image   ui.Rect
	sized   bool // the picture's own size is known
	gripped motion.Transition
	alt     *ui.TextLayout
	altText string
	// provisional marks the row an input method composes on beside a
	// picture, which is no line of the text yet.
	provisional    bool
	roomed, sizing bool // sizing: a heading's size is on its way
}

// rune converts a UTF-16 offset in the paragraph to its rune; unit the
// other way. A layout counts runes, the rest of the view UTF-16 units.
func (row *paragraph) rune(i int) int {
	if row.units == nil {
		return i
	}
	return sort.SearchInts(row.units, i)
}

func (row *paragraph) unit(r int) int {
	if row.units == nil {
		return r
	}
	return row.units[min(max(0, r), len(row.units)-1)]
}

// dx is how far the visual line at y is drawn in from the column.
func (row *paragraph) dx(y float32) float32 {
	if y < row.firstBottom {
		return row.x0 - row.across()
	}
	return row.x1 - row.across()
}

func (row *paragraph) caretAt(i int) ui.Rect {
	if row.line.Kind == editor.ImageLine {
		return row.caretBeside(i)
	}
	x, y, h := row.text.Caret(row.rune(i))
	return ui.Rect{X: x + row.dx(y+h/2), Y: y, H: h}
}

func (row *paragraph) indexAt(p ui.Point) int {
	if row.line.Kind == editor.ImageLine {
		// Beside the picture is after it, but for the room above.
		b := row.image
		if p.Y < b.Y || p.Y < b.Y+b.H/2 && p.X < b.X+b.W {
			return 0
		}
		return 1
	}
	p.X -= row.dx(p.Y)
	return row.unit(row.text.IndexAt(p.X, p.Y))
}

// indexUnder is indexAt, but for a point over the character before it, or
// past the end of a visual line, where it is that character's.
func (row *paragraph) indexUnder(p ui.Point) int {
	i := row.indexAt(p)
	if row.line.Kind == editor.ImageLine {
		return i
	}
	r := row.rune(i)
	l, ok := row.lineAt(p.Y)
	if !ok || r <= l.start {
		return i
	}
	before := row.unit(r - 1)
	if r == l.end {
		return before
	}
	for _, b := range row.rects(ui.TextInputRange{Start: before, End: i}) {
		if p.X >= b.X && p.X < b.X+b.W {
			return before
		}
	}
	return i
}

func (row *paragraph) rects(r ui.TextInputRange) []ui.Rect {
	if row.line.Kind == editor.ImageLine {
		return nil // a ring shows it selected
	}
	var rects []ui.Rect
	for _, b := range row.text.Selection(row.rune(r.Start), row.rune(r.End)) {
		rects = append(rects, ui.Rect{X: b.X + row.dx(b.Y+b.H/2), Y: b.Y, W: b.W, H: b.H})
	}
	return rects
}

// lineAt is the visual line holding the y, which the caret's height and
// line movement read.
func (row *paragraph) lineAt(y float32) (textLine, bool) {
	for _, l := range row.text.Lines {
		if y >= l.Y && y <= l.Y+l.Height {
			return textLine{l.Y, l.Height, l.Baseline, l.Ascent, l.Descent, l.Start, l.End}, true
		}
	}
	return textLine{}, false
}

// textLine is what the view reads of a layout's line; its Start and End
// are runes.
type textLine struct {
	y, height, baseline, ascent, descent float32
	start, end                           int
}

// lines are the layout's visual lines.
func (row *paragraph) lines() []textLine {
	if row.line.Kind == editor.ImageLine {
		return []textLine{{height: row.height, end: 1}}
	}
	out := make([]textLine, len(row.text.Lines))
	for i, l := range row.text.Lines {
		out[i] = textLine{l.Y, l.Height, l.Baseline, l.Ascent, l.Descent, l.Start, l.End}
	}
	return out
}

// surfaces paints what inline code stands on, under the selection and all
// else that marks the text.
func (row *paragraph) surfaces(p *ui.Painter, x, y float32, surface style.Color) {
	for _, r := range row.runs {
		if r.background {
			for _, b := range row.text.Selection(r.start, r.end) {
				p.Fill(ui.Rect{X: x + b.X + row.dx(b.Y+b.H/2), Y: y + b.Y, W: b.W, H: b.H}, surface, 3)
			}
		}
	}
}

// draw paints the text with its first line and the rest at their offsets.
func (row *paragraph) draw(p *ui.Painter, x, y float32, ink style.Color) {
	paint := func(dx float32) {
		x := x + dx
		k := 0
		p.TextColored(row.text, x, y, ink, func(i int) (style.Color, bool) {
			// Glyphs come mostly in order: keep the run of the last one.
			if k >= len(row.runs) || i < row.runs[k].start || i >= row.runs[k].end {
				k = sort.Search(len(row.runs), func(j int) bool { return row.runs[j].end > i })
			}
			if k < len(row.runs) && row.runs[k].ink != (style.Color{}) {
				return row.runs[k].ink, true
			}
			return ink, false
		})
		for _, r := range row.runs {
			if r.underline || r.strike {
				c := ink
				if r.ink != (style.Color{}) {
					c = r.ink
				}
				p.Decorate(row.text, x, y, r.start, r.end, c, r.underline, r.strike)
			}
		}
	}
	if row.pan.most() > 0 {
		panel := ui.Rect{X: x - codePad + 0.5, Y: y, W: row.pan.room + 2*codePad - 1, H: row.height}
		p.Clip(panel, 0, func() { paint(-row.across()) })
		return
	}
	if row.x0 == row.x1 {
		paint(row.x0)
		return
	}
	const wide = 1e5
	p.Clip(ui.Rect{X: -wide, Y: y, W: 2 * wide, H: row.firstBottom}, 0, func() { paint(row.x0) })
	p.Clip(ui.Rect{X: -wide, Y: y + row.firstBottom, W: 2 * wide, H: row.height - row.firstBottom}, 0, func() { paint(row.x1) })
}

func (s *sheet) rowAt(index int) int {
	i := max(0, sort.Search(len(s.rows), func(i int) bool { return s.rows[i].start > index })-1)
	if i > 0 && s.rows[i].start == index && s.rows[i-1].provisional {
		i-- // the end of what is being composed, not the picture below
	}
	return i
}

// rowUnder is the row at y.
func (s *sheet) rowUnder(y float32) int {
	return max(0, sort.Search(len(s.rows), func(i int) bool { return s.rows[i].top > y })-1)
}

func (s *sheet) caret(index int) ui.Rect {
	row := s.rows[s.rowAt(index)]
	r := row.caretAt(min(row.length, max(0, index-row.start)))
	r.Y += row.top
	return r
}

// The caret is drawn as Incipit draws it: two DIPs wide, 25 DIPs tall at
// a 19 DIP body, its height rounded at the body size and scaled with the
// row's own (a heading's caret is taller), and 78% of it above the
// baseline, so fallback fonts and headings keep it on the baseline.
const (
	caretWidth       = float32(2)
	caretReference   = float32(25)
	caretBody        = float32(19)
	caretAscentShare = float32(0.78)
)

// caretShape is the caret as drawn at index, the body text being body
// DIPs. Scrolling and the input method keep using caret.
func (s *sheet) caretShape(index int, body float32) ui.Rect {
	row := s.rows[s.rowAt(index)]
	r := row.caretAt(min(row.length, max(0, index-row.start)))
	if row.line.Kind == editor.ImageLine {
		// Beside a picture the caret lies across it, in the middle of the
		// room above or below, where a line typed there opens.
		return ui.Rect{X: r.X, Y: row.top + r.Y + (r.H-caretWidth)/2, W: max(row.image.W, 2*body), H: caretWidth}
	}
	r.W = caretWidth
	scale := float32(1)
	if row.size > 0 && body > 0 {
		scale = row.size / body
	}
	h := float32(math.Round(float64(caretReference*body/caretBody))) * scale
	if l, ok := row.lineAt(r.Y + r.H/2); ok && l.ascent > 0 {
		r.Y = l.baseline - h*caretAscentShare
	} else {
		// No line to stand on: centred in the line box, a little low.
		r.Y += (r.H-h)/2 + body/caretBody*scale
	}
	r.H = h
	r.Y += row.top
	return r
}

func (s *sheet) indexAt(p ui.Point) int {
	row := s.rows[s.rowUnder(p.Y)]
	p.Y -= row.top
	return row.start + min(row.length, row.indexAt(p))
}

func (s *sheet) indexUnder(p ui.Point) int {
	row := s.rows[s.rowUnder(p.Y)]
	p.Y -= row.top
	return row.start + min(row.length, row.indexUnder(p))
}

func (s *sheet) selectionRects(r ui.TextInputRange, top, bottom float32) []ui.Rect {
	if r.End <= r.Start {
		return nil
	}
	var rects []ui.Rect
	i := max(s.rowAt(r.Start), sort.Search(len(s.rows), func(i int) bool {
		row := s.rows[i]
		return row.top+row.height >= top
	}))
	for ; i < len(s.rows); i++ {
		row := s.rows[i]
		if row.start >= r.End || row.top > bottom {
			break
		}
		local := ui.TextInputRange{Start: max(0, r.Start-row.start), End: min(row.length, r.End-row.start)}
		for _, box := range row.rects(local) {
			if box, ok := row.shown(box); ok {
				box.Y += row.top
				rects = append(rects, box)
			}
		}
		if r.End > row.start+row.length && i+1 < len(s.rows) {
			// A selected line ending needs a visible target even on empty lines.
			if row.line.Kind == editor.ImageLine {
				continue
			}
			box := row.caretAt(row.length)
			box.W = 5
			if box, ok := row.shown(box); ok {
				box.Y += row.top
				rects = append(rects, box)
			}
		}
	}
	return rects
}
