package editor

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Inline formats are markers in the text, so two things need care that an
// editor with its formats apart from the text has for free. A caret has
// nothing to put markers around: the editor remembers what the next text
// takes (armed) and writes the markers with it. And markers have rules of
// their own, as that no space stands inside them: every rewrite here is
// parsed again and taken only when it reads as meant (reads).

// formatSet is a set of the four formats Toggle knows.
type formatSet uint8

// formatKinds are those formats as new markers nest, outermost first.
var formatKinds = []Kind{Strike, Strong, Emphasis, InlineCode}

func formatBit(kind Kind) formatSet {
	if i := slices.Index(formatKinds, kind); i >= 0 {
		return 1 << i
	}
	return 0
}

const codeBit formatSet = 1 << 3

// formatMarks are the markers new formats may be written with, by the
// order of formatKinds. The first are used wherever they read right.
var formatMarks = [][]string{
	{"~~", "**", "*", "`"},
	{"~~", "**", "_", "`"},
	{"~~", "__", "*", "`"},
}

// armed is the formats the text typed at a caret takes in place of the
// ones around it. It lasts until the caret or the text changes.
type armed struct {
	on   bool
	at   int
	want formatSet
}

func (e *Editor) pending() (formatSet, bool) {
	if !e.armed.on || e.sel.Anchor != e.sel.Head || e.sel.Head != e.armed.at {
		return 0, false
	}
	return e.armed.want, true
}

// arm has the next text at the caret take want, if it would not anyway.
func (e *Editor) arm(want formatSet) {
	i, x := e.doc.locate(e.sel.Head)
	e.armed = armed{}
	if formatsAt(e.doc.parsed[i], x) != want {
		e.armed = armed{true, e.sel.Head, want}
	}
}

// Pending reports the formats the next text typed at the caret takes when
// they are not those around it, as after Toggle with nothing selected. A
// view shows a composition in them. ok is false when typing goes by the
// text around the caret.
func (e *Editor) Pending() (kinds []Kind, ok bool) {
	want, ok := e.pending()
	return want.kinds(), ok
}

func (f formatSet) kinds() []Kind {
	var out []Kind
	for i, k := range formatKinds {
		if f&(1<<i) != 0 {
			out = append(out, k)
		}
	}
	return out
}

// formatsAt is what a caret at column x stands in.
func formatsAt(p syntax, x int) formatSet {
	var f formatSet
	for _, s := range p.spans {
		if x >= s.Content && x <= s.End {
			f |= formatBit(s.Kind)
		}
	}
	return f
}

// Formats lists the inline formats of the selection, outermost first, for
// a toolbar to show as on. At a caret they are the ones the next text
// takes; over a selection the ones all its text has, blank space, pictures
// and code blocks aside. A link is listed when it holds the selection.
func (e *Editor) Formats() []Kind {
	a, b := e.sel.Bounds()
	i, x := e.doc.locate(a)
	j, y := e.doc.locate(b)
	want, pending := e.pending()
	var out []Kind
	if i == j {
		for _, s := range e.doc.parsed[i].spans {
			bit := formatBit(s.Kind)
			if x >= s.Content && y <= s.End && (s.Kind == Link || bit != 0) && (!pending || bit == 0 || want&bit != 0) && !slices.Contains(out, s.Kind) {
				out = append(out, s.Kind)
			}
		}
	}
	for _, k := range formatKinds {
		if slices.Contains(out, k) {
			continue
		}
		if pending && want&formatBit(k) != 0 || a != b && e.covered(k) {
			out = append(out, k)
		}
	}
	return out
}

// CanToggle reports whether Toggle takes kind here. Formats go on text:
// not in a code block, on a picture, inside a marker or a link's address,
// nor within inline code, whose markers would be text.
func (e *Editor) CanToggle(kind Kind) bool {
	bit := formatBit(kind)
	if e.ReadOnly || bit == 0 {
		return false
	}
	a, b := e.sel.Bounds()
	if a == b {
		i, x := e.doc.locate(a)
		p := e.doc.parsed[i]
		return e.formattable(i) && x >= p.prefix && !insideMarker(p, x) && (kind == InlineCode || formatsAt(p, x)&codeBit == 0)
	}
	first, last := e.blockRows()
	if first == last {
		from, to := e.columns(first)
		_, ok := e.formatLine(first, from, to, kind, !e.covered(kind))
		return ok
	}
	for i := first; i <= last; i++ {
		if from, to := e.columns(i); e.formattable(i) {
			for _, c := range cells(e.doc.lines[i].body(), e.doc.parsed[i]) {
				if c.at >= from && c.at < to && !unicode.IsSpace(c.r) && (kind == InlineCode || c.formats&codeBit == 0) {
					return true
				}
			}
		}
	}
	return false
}

// Toggle turns one inline format on, or off where all of the selection has
// it, as a single undoable edit, line by line. Spaces at the ends of what
// is formatted stay outside the markers.
//
// With nothing selected it changes no text: the text typed next takes the
// format, or goes without it, until the caret moves. SelectionChanged
// tells of it, as Formats then answers otherwise.
func (e *Editor) Toggle(kind Kind) bool {
	if !e.CanToggle(kind) {
		return false
	}
	if e.sel.Anchor == e.sel.Head {
		e.toggleCaret(formatBit(kind))
		return true
	}
	return e.toggleRange(kind)
}

func (e *Editor) toggleCaret(bit formatSet) {
	i, x := e.doc.locate(e.sel.Head)
	p := e.doc.parsed[i]
	want, ok := e.pending()
	if !ok {
		want = formatsAt(p, x)
	}
	want ^= bit
	e.closeStep()
	// At a format's edge the caret steps over the marker instead.
	if to, ok := settle(p, x, want); ok && to != x {
		at := e.sel.Head - x + to
		e.Select(at, at)
		return
	}
	e.arm(want)
	e.emit(Event{Kind: SelectionChanged})
}

func (e *Editor) formattable(i int) bool {
	p := e.doc.parsed[i]
	return !p.inFence && !p.outFence && p.kind != ImageLine
}

// insideMarker reports whether column x is within what hides: between a
// marker's characters or in a link's address.
func insideMarker(p syntax, x int) bool {
	for _, s := range p.spans {
		if x > s.From && x < s.Content || x > s.End && x < s.To || s.Kind == Escape && x == s.Content {
			return true
		}
	}
	return false
}

// settle finds a column with nothing but markers between it and x where a
// caret stands in just want.
func settle(p syntax, x int, want formatSet) (int, bool) {
	seen := []int{x}
	for k := 0; k < len(seen); k++ {
		at := seen[k]
		if formatsAt(p, at) == want {
			return at, true
		}
		for _, s := range p.spans {
			if formatBit(s.Kind) == 0 {
				continue
			}
			for _, step := range [][2]int{{s.End, s.To}, {s.To, s.End}, {s.Content, s.From}, {s.From, s.Content}} {
				if step[0] == at && !slices.Contains(seen, step[1]) {
					seen = append(seen, step[1])
				}
			}
		}
	}
	return 0, false
}

// back finds where want ends right before x, inside the markers there.
func back(p syntax, x int, want formatSet) (int, bool) {
	for at, moved := x, true; moved; {
		moved = false
		for _, s := range p.spans {
			if formatBit(s.Kind) != 0 && s.To == at {
				at, moved = s.End, true
				if formatsAt(p, at) == want {
					return at, true
				}
				break
			}
		}
	}
	return 0, false
}

// outside is where a space typed at x goes, out of the markers it would
// unmake: past those that close at x, or before those that open there.
// Code keeps the spaces inside it, so it is not left for them.
func outside(p syntax, x int) int {
	if formatsAt(p, x)&codeBit != 0 {
		return x
	}
	at := x
	for k := len(p.spans) - 1; k >= 0; k-- {
		if s := p.spans[k]; s.Content == at && formatBit(s.Kind) != 0 {
			at = s.From
		}
	}
	if at < x {
		return at
	}
	for k := len(p.spans) - 1; k >= 0; k-- {
		if s := p.spans[k]; s.End == at && formatBit(s.Kind) != 0 {
			at = s.To
		}
	}
	return at
}

// cell is a character of a line as it reads: its column, the formats it
// has and the link it is in. Markers have none.
type cell struct {
	at      int
	r       rune
	formats formatSet
	link    string
}

func cells(text string, p syntax) []cell {
	hidden := make([]bool, len(text))
	formats := make([]formatSet, len(text))
	links := map[int]string{}
	for _, s := range p.spans {
		for i := s.From; i < s.To; i++ {
			switch {
			case i < s.Content || i >= s.End && s.Kind != Escape:
				hidden[i] = true
			case s.Kind == Link:
				links[i] = s.URL
			default:
				formats[i] |= formatBit(s.Kind)
			}
		}
	}
	var out []cell
	for i, r := range text {
		if i >= p.prefix && !hidden[i] {
			out = append(out, cell{i, r, formats[i], links[i]})
		}
	}
	return out
}

// reads reports whether text, a rewrite of the line at row, reads as want.
// A space's formats do not show and do not count.
func (e *Editor) reads(row int, text string, want []cell) bool {
	p, old := parseLine(text, false), e.doc.parsed[row]
	if p.kind != old.kind || p.prefix != old.prefix || p.outFence {
		return false
	}
	got := cells(text, p)
	return slices.EqualFunc(got, want, func(a, b cell) bool {
		return a.r == b.r && a.link == b.link && (a.formats == b.formats || unicode.IsSpace(a.r))
	})
}

// formatsFor is what input at the caret takes where that calls for
// markers: what Toggle armed, or at a format's edge the format, when the
// input would leave a space against its marker, which unmakes it.
func (e *Editor) formatsFor(a, b int, input string) *formatSet {
	if a != b || e.sel != (Selection{a, a}) || strings.ContainsAny(input, "\r\n") {
		return nil
	}
	i, x := e.doc.locate(a)
	p := e.doc.parsed[i]
	if !e.formattable(i) || insideMarker(p, x) {
		return nil
	}
	want, ok := e.pending()
	if !ok {
		if last, _ := utf8.DecodeLastRuneInString(input); !unicode.IsSpace(last) || outside(p, x) == x {
			return nil
		}
		want = formatsAt(p, x)
	}
	return &want
}

// enter is replace for typed text, in the formats it takes.
func (e *Editor) enter(a, b int, text, source string, sel Selection, raw *typedText) bool {
	if e.shaping == nil {
		return e.replace(a, b, text, source, sel, raw)
	}
	want := *e.shaping
	if c := e.sel.Head; a < c {
		// A correction reaching back over text in other formats is let go.
		if raw == nil || len(raw.text) < c-a {
			return e.replace(a, b, text, source, sel, raw)
		}
		a, text, raw = c, raw.text[c-a:], nil
		sel = Selection{a + len(text), a + len(text)}
	}
	i, x := e.doc.locate(a)
	in, ok := e.formatted(i, x, text, want)
	if !ok {
		// Markers cannot do it here, as around a bracket right after a
		// word: the text goes in plain and what follows is tried again.
		if !e.replace(a, b, text, source, sel, raw) {
			return false
		}
		e.arm(want)
		return true
	}
	line := a - x
	if raw != nil {
		r, ok := e.formatted(i, x, raw.text, want)
		if ok && r.from == in.from && r.to == in.to {
			raw = &typedText{r.text(), line + r.from + r.place(raw.caret-a)}
		} else {
			raw = nil
		}
	}
	at := line + in.from + in.place(sel.Head-a)
	if !e.replace(line+in.from, line+in.to, in.text(), source, Selection{at, at}, raw) {
		return false
	}
	e.arm(want)
	return true
}

// insertion is typed text with its markers, for the columns from to to:
// the text's own leading and trailing spaces stay outside new markers.
type insertion struct {
	from, to                 int
	before, open             string
	lead, core, close, trail string
	after                    string
}

func (in insertion) text() string {
	return in.before + in.lead + in.open + in.core + in.close + in.trail + in.after
}

// place maps a byte of the typed text to one of text().
func (in insertion) place(at int) int {
	switch n := len(in.lead) + len(in.core); {
	case at < len(in.lead):
		return len(in.before) + at
	case at <= n && in.core != "":
		return len(in.before) + len(in.open) + at
	default:
		return len(in.before) + len(in.open) + len(in.close) + at
	}
}

// formatted finds how to write text at column x of row in just want.
func (e *Editor) formatted(row, x int, text string, want formatSet) (insertion, bool) {
	p, line := e.doc.parsed[row], e.doc.lines[row].body()
	core := strings.TrimSpace(text)
	at := outside(p, x)
	if core == "" {
		return insertion{from: at, to: at, trail: text}, true
	}
	k := strings.Index(text, core)
	in := insertion{from: x, to: x, lead: text[:k], core: core, trail: text[k+len(core):]}

	old := cells(line, p)
	n := 0
	for n < len(old) && old[n].at < x {
		n++
	}
	link := ""
	for _, s := range p.spans {
		if s.Kind == Link && x >= s.Content && x <= s.End {
			link = s.URL
		}
	}
	var typed []cell
	for _, r := range text {
		typed = append(typed, cell{0, r, want, link})
	}
	wanted := slices.Concat(old[:n], typed, old[n:])
	right := func(in insertion) bool {
		return e.reads(row, line[:in.from]+in.text()+line[in.to:], wanted)
	}

	if formatsAt(p, x) == want {
		if at < x {
			// "a " at a format's start: the text and its space go in it.
			return in, right(in)
		}
		in.to, in.close = at, line[x:at]
		return in, right(in)
	}
	// Go on with the same formats ending before the caret, spaces between
	// them and it or not.
	q := p.prefix + len(strings.TrimRight(line[p.prefix:x], " \t"))
	if from, ok := back(p, q, want); ok {
		c := in
		c.from, c.close, c.before = from, line[from:q], line[q:x]
		if right(c) {
			return c, true
		}
	}

	// Or go into them where they start right after it.
	if to, ok := settle(p, x, want); ok && to > x {
		c := in
		c.to, c.before = to, line[x:to]
		if right(c) {
			return c, true
		}
	}

	// around are the spans the caret is in, from the outermost one the text
	// is not to have.
	var around []Span
	outer := formatSet(0)
	for _, s := range p.spans {
		if x < s.Content || x > s.End || s.Kind == Escape {
			continue
		}
		if len(around) == 0 && want&formatBit(s.Kind) == formatBit(s.Kind) {
			outer |= formatBit(s.Kind)
			continue
		}
		around = append(around, s)
	}
	if len(around) > 0 {
		first, last := around[0], around[len(around)-1]
		starts, ends := x == last.Content, x == last.End
		for k, s := range around {
			if s.Kind == Link {
				return in, false
			}
			if k > 0 {
				starts = starts && s.From == around[k-1].Content
				ends = ends && s.To == around[k-1].End
			}
		}
		switch {
		case ends:
			in.from, in.to = first.To, first.To
		case starts:
			in.from, in.to = first.From, first.From
		default:
			// In the middle they end before the text and start again after.
			l := last.Content + len(strings.TrimRight(line[last.Content:x], " \t"))
			r := last.End - len(strings.TrimLeft(line[x:last.End], " \t"))
			in.from, in.to = l, r
			for _, s := range around {
				in.before = line[s.End:s.To] + in.before
				in.after += line[s.From:s.Content]
			}
			in.before += line[l:x]
			in.after = line[x:r] + in.after
		}
	}
	for _, marks := range formatMarks {
		in.open, in.close = "", ""
		for k, m := range marks {
			if (want&^outer)&(1<<k) != 0 {
				in.open += m
				in.close = m + in.close
			}
		}
		if right(in) {
			return in, true
		}
	}
	return in, false
}

// erase is Backspace's edit. The formats at the caret outlast the text it
// removes, so what is typed over it takes them again: emptied markers go
// with their last character, and the caret goes back into a format it
// comes to the end of.
func (e *Editor) erase(a, b int) bool {
	plain := Selection{a, a}
	i, x := e.doc.locate(a)
	j, y := e.doc.locate(b)
	if e.sel.Anchor != e.sel.Head || i != j || a == b || !e.formattable(i) || insideMarker(e.doc.parsed[i], y) {
		return e.replace(a, b, "", "backspace", plain, nil)
	}
	p := e.doc.parsed[i]
	want, pending := e.pending()
	if !pending {
		want = formatsAt(p, y)
	}
	from, to := x, y
	for k := len(p.spans) - 1; k >= 0; k-- {
		if s := p.spans[k]; formatBit(s.Kind) != 0 && s.Content == from && s.End == to {
			from, to = s.From, s.To
		}
	}
	line := a - x
	at := from
	if pending && from == x {
		if in, ok := back(p, x, want); ok {
			at = in
		}
	}
	if !e.replace(line+from, line+to, "", "backspace", Selection{line + at, line + at}, nil) {
		return false
	}
	if pending || from != x {
		e.arm(want)
	}
	return true
}

// columns is the part of row the selection covers.
func (e *Editor) columns(row int) (int, int) {
	a, b := e.sel.Bounds()
	start, n := e.doc.start(row), len(e.doc.lines[row].body())
	return min(max(0, a-start), n), min(max(0, b-start), n)
}

// covered reports whether all the text selected has the format kind.
func (e *Editor) covered(kind Kind) bool {
	first, last := e.blockRows()
	any := false
	for i := first; i <= last; i++ {
		if !e.formattable(i) {
			continue
		}
		from, to := e.columns(i)
		for _, c := range cells(e.doc.lines[i].body(), e.doc.parsed[i]) {
			if c.at < from || c.at >= to || unicode.IsSpace(c.r) {
				continue
			}
			if c.formats&formatBit(kind) == 0 {
				return false
			}
			any = true
		}
	}
	return any
}

// toggleRange formats what the selection covers of each line. A line that
// cannot take the format, as one of punctuation alone may not, keeps its
// text.
func (e *Editor) toggleRange(kind Kind) bool {
	first, last := e.blockRows()
	a, b := e.sel.Bounds()
	on := !e.covered(kind)
	sel := [2]int{a, b}
	var out strings.Builder
	from, to := -1, 0 // the document bytes out replaces
	grown := 0
	for i := first; i <= last; i++ {
		start, body := e.doc.start(i), e.doc.lines[i].body()
		x, y := e.columns(i)
		l, ok := e.formatLine(i, x, y, kind, on)
		if !ok || l.text == body {
			continue
		}
		if i == first {
			sel[0] = start + l.outer[0]
			if first == last {
				sel[0] = start + l.inner[0]
			}
		}
		if from < 0 {
			from, to = start, start
		}
		out.WriteString(e.doc.slice(to, start))
		if a, _ := e.doc.locate(b); a == i {
			sel[1] = start + grown + l.outer[1]
			if first == last {
				sel[1] = start + l.inner[1]
			}
		} else if a > i {
			sel[1] += len(l.text) - len(body)
		}
		out.WriteString(l.text)
		to = start + len(body)
		grown += len(l.text) - len(body)
	}
	if from < 0 {
		return false
	}
	// Only what differs is replaced.
	old, text := e.doc.slice(from, to), out.String()
	p := 0
	for p < len(old) && p < len(text) && old[p] == text[p] {
		p++
	}
	for p > 0 && (p < len(old) && !utf8.RuneStart(old[p]) || p < len(text) && !utf8.RuneStart(text[p])) {
		p--
	}
	q := 0
	for q < len(old)-p && q < len(text)-p && old[len(old)-1-q] == text[len(text)-1-q] {
		q++
	}
	for q > 0 && !utf8.RuneStart(old[len(old)-q]) {
		q--
	}
	if e.sel.Anchor > e.sel.Head {
		sel[0], sel[1] = sel[1], sel[0]
	}
	return e.replace(from+p, to-q, text[p:len(text)-q], "format", Selection{sel[0], sel[1]}, nil)
}

// formattedLine is a line with a format put on or taken off part of it,
// and where that part is now, without the markers at its ends and with.
type formattedLine struct {
	text         string
	inner, outer [2]int
}

// formatLine puts kind on, or takes it off, columns from to to of row.
func (e *Editor) formatLine(row, from, to int, kind Kind, on bool) (formattedLine, bool) {
	if !e.formattable(row) {
		return formattedLine{}, false
	}
	line, p := e.doc.lines[row].body(), e.doc.parsed[row]
	all := cells(line, p)
	// Punctuation at the ends goes without where markers beside it would
	// not read as markers, as in word(**this**).
	for _, skip := range []func(rune) bool{unicode.IsSpace, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsPunct(r) || unicode.IsSymbol(r)
	}} {
		x, y := -1, 0
		for _, c := range all {
			if c.at >= from && c.at < to && !skip(c.r) {
				if x < 0 {
					x = c.at
				}
				y = c.at + utf8.RuneLen(c.r)
			}
		}
		if x < 0 {
			return formattedLine{}, false
		}
		for _, marks := range formatMarks {
			mark := marks[slices.Index(formatKinds, kind)]
			if l, ok := e.markLine(row, x, y, kind, mark, on, all); ok {
				return l, true
			}
		}
		if !on {
			break
		}
	}
	return formattedLine{}, false
}

func (e *Editor) markLine(row, x, y int, kind Kind, mark string, on bool, all []cell) (formattedLine, bool) {
	line, p := e.doc.lines[row].body(), e.doc.parsed[row]
	// Take whole what cannot be cut, and the markers of what the part
	// begins or ends with when it goes on past it.
	for again := true; again; {
		again = false
		for _, s := range p.spans {
			if s.Kind == kind || x >= s.To || y <= s.From {
				continue
			}
			whole := s.Kind == Escape || s.Kind == InlineCode && !(x > s.Content || y < s.End)
			if s.Kind == InlineCode && !whole {
				if x >= s.Content && y <= s.End {
					return formattedLine{}, false
				}
				whole = true
			}
			if x > s.From && (whole || x == s.Content && y > s.End) {
				x, again = s.From, true
			}
			if y < s.To && (whole || y == s.End && x < s.Content) {
				y, again = s.To, true
			}
		}
	}
	bit := formatBit(kind)
	want := slices.Clone(all)
	for k, c := range want {
		if c.at >= x && c.at < y {
			if on {
				want[k].formats |= bit
			} else {
				want[k].formats &^= bit
			}
		}
	}

	// The format's markers on and beside the part go, and what it is then
	// to cover is marked anew.
	gone := make([]bool, len(line)+1)
	var rest []Span
	var parts [][2]int
	low, high := x, y
	for _, s := range p.spans {
		if s.Kind != kind || s.To < x || s.From > y {
			if s.Kind != Escape {
				rest = append(rest, s)
			}
			continue
		}
		for i := s.From; i < s.Content; i++ {
			gone[i] = true
		}
		for i := s.End; i < s.To; i++ {
			gone[i] = true
		}
		low, high = min(low, s.Content), max(high, s.End)
		if !on {
			parts = append(parts, [2]int{s.Content, min(s.End, x)}, [2]int{max(s.Content, y), s.End})
		}
	}
	if on {
		parts = [][2]int{{low, high}}
	}
	opens, closes := map[int]bool{}, map[int]bool{}
	add := func(a, b int) {
		for a < b && (gone[a] || line[a] == ' ' || line[a] == '\t') {
			a++
		}
		for a < b && (gone[b-1] || line[b-1] == ' ' || line[b-1] == '\t') {
			b--
		}
		if a < b {
			opens[a], closes[b] = true, true
		}
	}
	// Markers may not cross: where another span reaches out of the part,
	// the format stops at its marker and goes on inside.
	var cut func(a, b int, spans []Span)
	cut = func(a, b int, spans []Span) {
		at, over := a, 0
		for k, s := range spans {
			if s.From < over || s.To <= a || s.From >= b {
				continue
			}
			over = s.To
			if s.From >= a && s.To <= b && kind != InlineCode {
				continue
			}
			add(at, s.From)
			if s.Kind != InlineCode {
				inner := k + 1
				for inner < len(spans) && spans[inner].To <= s.End {
					inner++
				}
				cut(max(a, s.Content), min(b, s.End), spans[k+1:inner])
			}
			at = s.To
		}
		add(at, b)
	}
	for _, r := range parts {
		if r[0] < r[1] {
			cut(r[0], r[1], rest)
		}
	}

	var out strings.Builder
	l := formattedLine{}
	for i := 0; i <= len(line); i++ {
		if i == y {
			l.inner[1] = out.Len()
		}
		if i == x {
			l.outer[0] = out.Len()
		}
		if closes[i] {
			out.WriteString(mark)
		}
		if i == y {
			l.outer[1] = out.Len()
		}
		if opens[i] {
			out.WriteString(mark)
		}
		if i == x {
			l.inner[0] = out.Len()
		}
		if i < len(line) && !gone[i] {
			out.WriteByte(line[i])
		}
	}
	l.text = out.String()
	return l, e.reads(row, l.text, want)
}
