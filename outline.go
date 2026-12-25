package editor

import (
	"slices"
	"strings"
)

// Section is a heading with a title, as a table of contents lists it.
type Section struct {
	Row, Level int
	// Title is the text as read: no markers, runs of spaces as one.
	Title string
}

type outline struct {
	version uint64
	read    bool
	list    []Section
}

// Outline lists the headings that have a title, in order. Only the lines
// changed since the last call are read again, so it may be asked for at
// each frame. The slice is the caller's to keep, not to change: it is the
// same one until a heading changes or moves.
func (e *Editor) Outline() []Section {
	o := &e.outline
	if o.read && o.version == e.version {
		return o.list
	}
	first, old, now, ok := 0, 0, 0, false
	if o.read {
		first, old, now, ok = e.LinesSince(o.version)
	}
	if !ok {
		first, old, now = 0, len(e.doc.lines), len(e.doc.lines)
		o.list = nil
	}
	from, _ := slices.BinarySearchFunc(o.list, first, func(h Section, row int) int { return h.Row - row })
	to, _ := slices.BinarySearchFunc(o.list, first+old, func(h Section, row int) int { return h.Row - row })
	var changed []Section
	for row := first; row < first+now; row++ {
		if e.doc.parsed[row].kind != Heading {
			continue
		}
		if title := e.title(row); title != "" {
			changed = append(changed, Section{row, e.doc.parsed[row].level, title})
		}
	}
	if !slices.Equal(changed, o.list[from:to]) || now != old && to < len(o.list) {
		list := slices.Concat(o.list[:from], changed, o.list[to:])
		for i := from + len(changed); i < len(list); i++ {
			list[i].Row += now - old
		}
		o.list = list
	}
	o.version, o.read = e.version, true
	return o.list
}

// title is the text of a line without its prefix and inline markers.
func (e *Editor) title(row int) string {
	text, p := e.doc.lines[row].body(), e.doc.parsed[row]
	hidden := make([]bool, len(text))
	hide := func(from, to int) {
		for i := max(0, from); i < min(to, len(text)); i++ {
			hidden[i] = true
		}
	}
	hide(0, p.prefix)
	for _, s := range p.spans {
		hide(s.From, s.Content)
		hide(s.End, s.To)
	}
	var b strings.Builder
	for i := range len(text) {
		if !hidden[i] {
			b.WriteByte(text[i])
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}
