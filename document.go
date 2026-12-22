package editor

import (
	"slices"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/rivo/uniseg"
)

// Every document has a final line, including after a trailing newline.
// Raw includes the line ending. Lines are immutable in history.
type line struct {
	id    uint64
	raw   string
	units int // UTF-16 units of raw, set as the line is installed
}

func (l line) body() string {
	if s, ok := strings.CutSuffix(l.raw, "\n"); ok {
		return strings.TrimSuffix(s, "\r")
	}
	return l.raw
}

type lengths struct{ bytes, units int }

func utf16Length(s string) int {
	n := 0
	for _, r := range s {
		n += utf16.RuneLen(r)
	}
	return n
}

type document struct {
	lines  []line
	nextID uint64
	// Fenwick tree of UTF-8 bytes and UTF-16 units. Typing near the start of a notebook
	// must not re-index every subsequent line.
	lengths []lengths
	parsed  []syntax
	images  bool   // lines that hold only a picture are ImageLine
	draft   uint64 // the line that stays text while the caret is inside it
}

func (d *document) split(s string) []line {
	lines := make([]line, 0, strings.Count(s, "\n")+1)
	for {
		n := strings.IndexByte(s, '\n') + 1
		d.nextID++
		if n == 0 {
			return append(lines, line{id: d.nextID, raw: s})
		}
		lines = append(lines, line{id: d.nextID, raw: s[:n]})
		s = s[n:]
	}
}

// install replaces count lines at first with rows and returns the end of
// the lines whose text or syntax changed: past the rows when the change
// opened or closed a fence.
func (d *document) install(first, count int, rows []line) int {
	// A line's raw text never changes once installed, so its length in
	// UTF-16 is counted once; undo and redo install the same lines again.
	for k := range rows {
		if rows[k].units == 0 && rows[k].raw != "" {
			rows[k].units = utf16Length(rows[k].raw)
		}
	}
	if count != len(rows) {
		d.lines = slices.Replace(d.lines, first, first+count, rows...)
		d.lengths = make([]lengths, len(d.lines)+1)
		for i, row := range d.lines {
			j := i + 1
			d.lengths[j].bytes += len(row.raw)
			d.lengths[j].units += row.units
			if p := j + (j & -j); p < len(d.lengths) {
				d.lengths[p].bytes += d.lengths[j].bytes
				d.lengths[p].units += d.lengths[j].units
			}
		}
	} else {
		for i, row := range rows {
			j := first + i + 1
			old := d.lines[j-1]
			d.lines[j-1] = row
			delta := len(row.raw) - len(old.raw)
			units := row.units - old.units
			for ; j < len(d.lengths); j += j & -j {
				d.lengths[j].bytes += delta
				d.lengths[j].units += units
			}
		}
	}
	d.parsed = slices.Replace(d.parsed, first, first+count, make([]syntax, len(rows))...)
	return d.reparse(first, first+len(rows))
}

func (d *document) start(row int) int {
	off := 0
	for row > 0 {
		off += d.lengths[row].bytes
		row -= row & -row
	}
	return off
}

// locate returns the line and byte column, including a possible final empty line.
func (d *document) locate(off int) (int, int) {
	idx := 0
	step := 1
	for step < len(d.lines) {
		step <<= 1
	}
	for ; step > 0; step >>= 1 {
		j := idx + step
		if j < len(d.lines) && d.lengths[j].bytes <= off {
			idx = j
			off -= d.lengths[j].bytes
		}
	}
	return idx, off
}

func (d *document) slice(a, b int) string {
	i, x := d.locate(a)
	j, y := d.locate(b)
	if i == j {
		return d.lines[i].raw[x:y]
	}
	var buf strings.Builder
	buf.Grow(b - a)
	buf.WriteString(d.lines[i].raw[x:])
	for _, l := range d.lines[i+1 : j] {
		buf.WriteString(l.raw)
	}
	buf.WriteString(d.lines[j].raw[:y])
	return buf.String()
}

// step returns a complete extended grapheme boundary. CRLF is one cluster.
func (d *document) step(off, dir int) int {
	i, x := d.locate(off)
	if dir < 0 && x == 0 {
		if i == 0 {
			return 0
		}
		prev := d.lines[i-1]
		return off - (len(prev.raw) - len(prev.body()))
	}
	s := d.lines[i].raw
	if dir > 0 && x == len(s) {
		return off
	}
	if body := len(d.lines[i].body()); d.image(i) {
		// A picture is one step across.
		if dir < 0 {
			return off - x
		}
		if x < body {
			return off - x + body
		}
	}
	at := 0
	for len(s) > 0 {
		cluster, rest, _, _ := uniseg.FirstGraphemeClusterInString(s, -1)
		end := at + len(cluster)
		if dir < 0 && end >= x {
			return off - x + at
		}
		if dir > 0 && end > x {
			return off - x + end
		}
		at, s = end, rest
	}
	return off
}

func (d *document) boundary(off int) bool {
	if off < 0 || off > d.start(len(d.lines)) {
		return false
	}
	i, x := d.locate(off)
	s := d.lines[i].raw
	if x == 0 || x == len(s) {
		return true
	}
	if d.image(i) {
		return x == len(d.lines[i].body())
	}
	if !utf8.RuneStart(s[x]) {
		return false
	}
	return d.step(d.step(off, -1), 1) == off
}

// UTF16Offset converts a source byte position for text services. Out-of-range
// offsets are clamped and partial UTF-8 runes round down.
func (e *Editor) UTF16Offset(offset int) int {
	d := &e.doc
	i, col := d.locate(min(e.Len(), max(0, offset)))
	s := d.lines[i].raw
	for col > 0 && col < len(s) && !utf8.RuneStart(s[col]) {
		col--
	}
	units := utf16Length(s[:col])
	for i > 0 {
		units += d.lengths[i].units
		i -= i & -i
	}
	return units
}

// ByteOffset converts a UTF-16 index, rounding down inside surrogate pairs.
// Select still checks grapheme boundaries.
func (e *Editor) ByteOffset(units int) int {
	d := &e.doc
	i, base := 0, 0
	step := 1
	for step < len(d.lines) {
		step <<= 1
	}
	for ; step > 0; step >>= 1 {
		j := i + step
		if j < len(d.lines) && d.lengths[j].units <= units {
			i = j
			units -= d.lengths[j].units
			base += d.lengths[j].bytes
		}
	}
	s := d.lines[i].raw
	for col, r := range s {
		units -= utf16.RuneLen(r)
		if units < 0 {
			return base + col
		}
	}
	return base + len(s)
}
