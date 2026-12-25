package mygoeditor

import (
	"slices"
	"sort"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lhjZY/asaki-editor"
)

// The find's matches are underlined, and the one it is on stands on the
// same amber, which flashes as the find goes to it, as in Incipit. The
// find itself is the Engine's (Find, FindNext, EndFind); the host has the
// field.

// found is the last match the find went to that the page has shown.
type found struct {
	steps uint64
	at    time.Time
}

const (
	matchFlash = 700 * time.Millisecond
	matchLine  = 2
)

// shownMatch is a match on the page: its place in the committed text and
// its boxes in the column.
type shownMatch struct {
	at    ui.TextInputRange
	boxes []ui.Rect
}

// matchesIn are the matches from top to bottom of the column.
func (v *View) matchesIn(top, bottom float32) (shown []shownMatch) {
	list, rows := v.Engine.Matches(), v.layout.rows
	first := sort.Search(len(rows), func(i int) bool { return rows[i].top+rows[i].height >= top })
	if len(list) == 0 || first == len(rows) {
		return nil
	}
	row := v.Engine.RowAt(rows[first].line.Start)
	i, _ := slices.BinarySearchFunc(list, row, func(m editor.Match, row int) int { return m.Row - row })
	// What an input method composes stands in the layout before it is in
	// the text: matches after it move on, and one it is within waits.
	from, to, shift := v.Engine.Len(), 0, 0
	if v.mark.active {
		from, to = v.mark.from, v.mark.to
		shift = ui.UTF16Len(v.mark.text) - (v.Engine.UTF16Offset(to) - v.Engine.UTF16Offset(from))
	}
	for _, m := range list[i:] {
		start := v.Engine.LineHeader(m.Row).Start
		a, b := start+m.From, start+m.To
		at := ui.TextInputRange{Start: v.Engine.UTF16Offset(a), End: v.Engine.UTF16Offset(b)}
		r := at
		if b > from {
			if a < to {
				continue
			}
			r.Start += shift
			r.End += shift
		}
		r.Start, r.End = v.visual(r.Start), v.visual(r.End)
		if rows[v.layout.rowAt(r.Start)].top > bottom {
			break
		}
		if boxes := v.layout.selectionRects(r, top, bottom); len(boxes) > 0 {
			shown = append(shown, shownMatch{at, boxes})
		}
	}
	return shown
}

// under is where the line under a match's box goes: just below its text.
func (s *sheet) under(box ui.Rect) float32 {
	y := box.Y + box.H - matchLine
	row := s.rows[s.rowUnder(box.Y+box.H/2)]
	if l, ok := row.lineAt(box.Y + box.H/2 - row.top); ok && l.baseline > 0 {
		y = min(y, row.top+l.baseline+row.size*0.3)
	}
	return y
}

// paintMatch paints what the match the find is on stands on.
func (v *View) paintMatch(p *ui.Painter, shown []shownMatch, x, y float32, selection ui.TextInputRange) {
	for _, m := range shown {
		if m.at != selection {
			continue
		}
		wash := color(v.th.Correction).Alpha(v.matchWash(p))
		for _, r := range m.boxes {
			r.X += x
			r.Y += y
			p.Fill(r, wash, 2)
		}
	}
}

// matchWash is how strong the amber behind the match the find is on is:
// it starts strong and settles.
func (v *View) matchWash(p *ui.Painter) float32 {
	rest, flash := float32(0.4), float32(0.8)
	if v.dark {
		rest, flash = 0.3, 0.6
	}
	age := v.now.Sub(v.found.at)
	if v.reduce || age < 0 || age >= matchFlash {
		return rest
	}
	p.AnimationFrame()
	left := 1 - float32(age)/float32(matchFlash)
	return rest + (flash-rest)*left*left*left
}
