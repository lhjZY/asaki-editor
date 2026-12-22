package editor

import (
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
	"weak"
)

// Image is a picture as the text writes it, ![Alt](Address), alone on its
// line, or ![Alt|Width](Address) with the width it was given, as Obsidian
// writes one. What the address names is the host's business: the editor
// neither reads files nor knows where pictures are kept.
type Image struct {
	Alt, Address string
	// Width is how wide the picture shows, in DIPs, its height following;
	// 0 is its own width.
	Width int
}

// maxImageWidth is the widest a picture's Markdown says.
const maxImageWidth = 99999

// Valid reports whether the line for img reads back as the same picture:
// the address is not empty, holds no spaces or control characters, and its
// parentheses pair up, and the width is one a line can say.
func (img Image) Valid() bool {
	return img.Width >= 0 && img.Width <= maxImageWidth && img.Address != "" && utf8.ValidString(img.Alt) && utf8.ValidString(img.Address) && balanced(img.Address) &&
		!strings.ContainsFunc(img.Address, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) })
}

// Markdown is the picture's line, without a line ending. Line breaks in
// Alt become spaces, and its brackets are escaped, as is an end that would
// read as a width.
func (img Image) Markdown() string {
	alt := escapeAlt.Replace(strings.Join(strings.Fields(img.Alt), " "))
	if img.Width > 0 {
		alt += widthMark(img.Width)
	} else if at, w := imageWidth(alt); w > 0 {
		alt = alt[:at] + `\` + alt[at:]
	}
	return "![" + alt + "](" + img.Address + ")"
}

func widthMark(width int) string { return "|" + strconv.Itoa(width) }

// imageWidth reads the width at the end of a picture's description as
// written, |360, or |360x240, whose height follows the width all the same.
// at is where it starts; width is 0, and at the end, for none.
func imageWidth(alt string) (at, width int) {
	at = strings.LastIndexByte(alt, '|')
	if at < 0 {
		return len(alt), 0
	}
	slashes := 0
	for at-slashes > 0 && alt[at-slashes-1] == '\\' {
		slashes++
	}
	w, h, tall := strings.Cut(alt[at+1:], "x")
	width = imageLength(w)
	if slashes%2 > 0 || tall && imageLength(h) == 0 || width == 0 {
		return len(alt), 0
	}
	return at, width
}

// imageLength reads digits alone, with no leading zero; 0 for others.
func imageLength(s string) int {
	if s == "" || s[0] == '0' || strings.ContainsFunc(s, func(r rune) bool { return r < '0' || r > '9' }) {
		return 0
	}
	n, err := strconv.Atoi(s)
	if err != nil || n > maxImageWidth {
		return 0
	}
	return n
}

var escapeAlt = strings.NewReplacer(`\`, `\\`, `[`, `\[`, `]`, `\]`)

// Image is the picture of a line whose Kind is ImageLine.
func (l Line) Image() (Image, bool) {
	if l.Kind != ImageLine || len(l.Spans) == 0 {
		return Image{}, false
	}
	s := l.Spans[0]
	alt := l.Text[s.Content:s.End]
	at, width := imageWidth(alt)
	return Image{Alt: unescape(alt[:at]), Address: s.URL, Width: width}, true
}

// SetImageWidth has the picture on row show width DIPs wide, or with 0 at
// its own width, as one undo step with source "image-width". The selection
// stays where it is in the text. It reports false, changing nothing, when
// the row holds no picture, the editor is read-only, or the picture is
// that wide already.
func (e *Editor) SetImageWidth(row, width int) bool {
	if e.ReadOnly || row < 0 || row >= e.LineCount() || width < 0 || width > maxImageWidth {
		return false
	}
	l := e.Line(row)
	img, ok := l.Image()
	if !ok || img.Width == width {
		return false
	}
	s := l.Spans[0]
	at, _ := imageWidth(l.Text[s.Content:s.End])
	var mark string
	if width > 0 {
		mark = widthMark(width)
	}
	// The whole line is replaced: an edit inside it would be one beside
	// the picture, which goes to a line of its own.
	text := l.Text[:s.Content+at] + mark + l.Text[s.End:]
	a, b := l.Start, l.Start+len(l.Text)
	sel := Selection{moved(e.sel.Anchor, a, b, len(text)), moved(e.sel.Head, a, b, len(text))}
	e.closeStep()
	ok = e.replace(a, b, text, "image-width", sel, nil)
	e.closeStep()
	return ok
}

func unescape(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var out strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) && asciiPunct(s[i+1]) {
			i++
		}
		out.WriteByte(s[i])
	}
	return out.String()
}

// parseImage reads a line that holds one picture and nothing else but
// spaces around it. Brackets inside the description pair up or are
// escaped; the address follows the rules of a link's.
func parseImage(text string) (Span, bool) {
	from := len(text) - len(strings.TrimLeft(text, " \t"))
	to := len(strings.TrimRight(text, " \t"))
	if from >= to || !strings.HasPrefix(text[from:], "![") {
		return Span{}, false
	}
	depth := 0
	for i := from + 2; i < to; i++ {
		switch text[i] {
		case '\\':
			i++
		case '[':
			depth++
		case ']':
			if depth > 0 {
				depth--
				continue
			}
			if i+1 >= to || text[i+1] != '(' {
				return Span{}, false
			}
			end, ok := target(text, i+2, to)
			if !ok || end+1 != to {
				return Span{}, false
			}
			return Span{ImageLine, from, from + 2, i, to, text[i+2 : end]}, true
		}
	}
	return Span{}, false
}

// SetImages turns pictures on or off. On, a line that holds only
// ![alt](address), or ![alt|width](address), outside a code block, is one object with the Kind
// ImageLine: the caret stands before or after it and never inside, one
// Backspace or Delete beside it removes it, and what is typed beside it
// goes to a line of its own. Off, as New leaves it, the line is a
// paragraph like any other. The text and its history stay as they are.
func (e *Editor) SetImages(on bool) {
	d := &e.doc
	if d.images == on {
		return
	}
	e.CancelProtection()
	d.images, d.draft = on, 0
	d.reparse(0, len(d.lines))
	e.forgetLines()
	prev := e.sel
	e.sel = Selection{d.near(e.sel.Anchor), d.near(e.sel.Head)}
	if prev != e.sel {
		e.closeStep()
		e.emit(Event{Kind: SelectionChanged})
	}
}

// Images reports whether pictures are on.
func (e *Editor) Images() bool { return e.doc.images }

// near is off, or the boundary after it when off splits a character or a
// picture.
func (d *document) near(off int) int {
	if d.boundary(off) {
		return off
	}
	return d.step(off, 1)
}

func (d *document) image(row int) bool { return d.parsed[row].kind == ImageLine }

// Draft is the ID of the line being written that already reads as a
// picture while the caret is still inside its Markdown, as when brackets
// close themselves; 0 for none. The line stays text until the caret
// leaves it. A view lays the line out again when Draft changes, which no
// Version tells.
func (e *Editor) Draft() uint64 { return e.doc.draft }

// settleDraft follows the selection into and out of a line that reads as
// a picture. Only an edit can put the caret inside one.
func (e *Editor) settleDraft(edited bool) {
	d := &e.doc
	if !d.images || d.draft == 0 && !edited {
		return
	}
	var want uint64
	for _, p := range []int{e.sel.Head, e.sel.Anchor} {
		i, x := d.locate(p)
		if id := d.lines[i].id; x > 0 && x < len(d.lines[i].body()) && (id == d.draft || edited && d.image(i)) {
			want = id
			break
		}
	}
	if want == d.draft {
		return
	}
	was := d.draft
	d.draft = want
	for i := range d.lines {
		if id := d.lines[i].id; id == was || id == want {
			d.reparse(i, i+1)
		}
	}
}

// ending is the line ending row uses, or its neighbours do.
func (e *Editor) ending(row int) string {
	for i := row; i >= max(0, row-1); i-- {
		if l := e.doc.lines[i]; len(l.raw) > len(l.body()) {
			return l.raw[len(l.body()):]
		}
	}
	return "\n"
}

// apart gives the line endings an edit needs so that a picture beside it
// keeps its line to itself: text replacing columns x to y of rows i to j
// goes below the picture it follows and above the one it precedes.
func (e *Editor) apart(i, x, j, y int, text string) (lead, trail string) {
	d := &e.doc
	if !d.images {
		return "", ""
	}
	if d.image(i) && x > 0 {
		rest, _, broken := strings.Cut(text, "\n")
		if !broken {
			rest += d.lines[j].body()[y:]
		}
		if strings.TrimSuffix(rest, "\r") != "" {
			lead = e.ending(i)
		}
	}
	if d.image(j) && y == 0 {
		before := lead + text
		if at := strings.LastIndexByte(before, '\n'); at >= 0 {
			before = before[at+1:]
		} else {
			before = d.lines[i].body()[:x] + before
		}
		if before != "" {
			trail = e.ending(j)
		}
	}
	return lead, trail
}

// Place is a spot in the text that a host holds while it stores a picture:
// it follows the edits made meanwhile. A Place ends when Load brings
// another document (by Editor.Document, which the host sets before Load,
// or any Load of a document without a name); reloading the same document
// keeps it.
type Place struct {
	editor   *Editor
	from, to int
	edited   bool // the lines it is on changed since
}

// Place holds the selection.
func (e *Editor) Place() *Place { return e.hold(e.sel.Bounds()) }

// PlaceAt holds an offset, as where a file was dropped.
func (e *Editor) PlaceAt(off int) *Place {
	off = min(e.Len(), max(0, off))
	return e.hold(off, off)
}

func (e *Editor) hold(a, b int) *Place {
	p := &Place{editor: e, from: a, to: b}
	e.places = append(slices.DeleteFunc(e.places, func(w weak.Pointer[Place]) bool { return w.Value() == nil }), weak.Make(p))
	e.loaded = e.Document
	return p
}

// Offset is where the place is now. ok is false once its document is gone.
func (p *Place) Offset() (off int, ok bool) {
	if p == nil || p.editor == nil {
		return 0, false
	}
	return p.to, true
}

// movePlaces follows an edit that replaced [start, end) with n bytes, on
// count rows from first. It runs before the edit is installed.
func (e *Editor) movePlaces(start, end, n, first, count int) {
	for _, w := range e.places {
		p := w.Value()
		if p == nil || p.editor == nil {
			continue
		}
		if a, _ := e.doc.locate(min(p.from, e.Len())); a < first+count {
			if b, _ := e.doc.locate(min(p.to, e.Len())); b >= first {
				p.edited = true
			}
		}
		p.from, p.to = moved(p.from, start, end, n), moved(p.to, start, end, n)
	}
}

// moved is where off goes when [start, end) becomes n bytes. An insertion
// right at off lands after it.
func moved(off, start, end, n int) int {
	switch {
	case off <= start:
		return off
	case off >= end:
		return off + n - (end - start)
	}
	return start + n
}

// loadPlaces keeps the places of a document read again and ends those of
// one that is gone.
func (e *Editor) loadPlaces(old, text string) {
	same := e.Document != "" && e.Document == e.loaded
	if same {
		start := 0
		for start < len(old) && start < len(text) && old[start] == text[start] {
			start++
		}
		tail := 0
		for tail < len(old)-start && tail < len(text)-start && old[len(old)-1-tail] == text[len(text)-1-tail] {
			tail++
		}
		if start+tail < len(old) || start+tail < len(text) {
			e.movePlaces(start, len(old)-tail, len(text)-tail-start, 0, len(e.doc.lines))
		}
		return
	}
	for _, w := range e.places {
		if p := w.Value(); p != nil {
			p.editor = nil
		}
	}
	e.places = nil
}

// InsertImages puts pictures at the caret, or in place of the selection,
// each on its own line, as one undo step with source "image", and leaves
// the caret after the last. A paragraph splits at the caret; a heading, a
// list item, a quote, or a line whose formatting or link holds the caret
// stays whole and the pictures go below it, and from a code block they go
// below the block. It reports false, changing nothing, when pictures are
// off, the editor is read-only, or an image is not Valid.
func (e *Editor) InsertImages(images ...Image) bool {
	return e.InsertImagesAt(e.Place(), images...)
}

// InsertImagesAt is InsertImages at a place held earlier, for a host that
// stored the pictures meanwhile. Where the place's own lines changed since,
// nothing is removed or split: the pictures go below the line, or above
// the one the place is at the start of. A caret that has moved elsewhere
// stays where it is in the text. The place then follows the last picture,
// so pictures stored one by one line up. It also reports false once the
// place's document is gone.
func (e *Editor) InsertImagesAt(p *Place, images ...Image) bool {
	if p == nil || p.editor != e || e.ReadOnly || !e.doc.images || len(images) == 0 {
		return false
	}
	lines := make([]string, len(images))
	for i, img := range images {
		if !img.Valid() {
			return false
		}
		lines[i] = img.Markdown()
	}
	d := &e.doc
	a, b := min(p.from, e.Len()), min(p.to, e.Len())
	for a > 0 && !d.boundary(a) {
		a--
	}
	for b > a && !d.boundary(b) {
		b--
	}
	from, to := e.sel.Bounds()
	here := from == a && to == b
	if p.edited {
		a = b
	}
	a, b = e.imageSpot(a, b, !p.edited)
	i, x := d.locate(a)
	j, y := d.locate(b)
	eol := e.ending(i)
	text := strings.Join(lines, eol)
	if x > 0 {
		text = eol + text
	}
	after := a + len(text)
	if y < len(d.lines[j].body()) {
		text += eol
	}
	sel := Selection{after, after}
	if !here {
		follow := func(off int) int {
			if off == a && a == b && x == 0 {
				return off + len(text) // it goes down with its line
			}
			return moved(off, a, b, len(text))
		}
		sel = Selection{follow(e.sel.Anchor), follow(e.sel.Head)}
	}
	e.closeStep()
	ok := e.replace(a, b, text, "image", sel, nil)
	e.closeStep()
	if ok {
		p.from, p.to, p.edited = after, after, false
	}
	return ok
}

// imageSpot settles what a picture inserted over [a, b) replaces: the
// range, a blank line, or nothing at the edge of a line it leaves whole.
func (e *Editor) imageSpot(a, b int, split bool) (int, int) {
	d := &e.doc
	i, x := d.locate(a)
	j, _ := d.locate(b)
	for row := i; row <= j; row++ {
		if !e.code(row) || a == b && x == 0 && !d.parsed[row].inFence {
			continue // the start of a block's opening fence is still above it
		}
		open, close := row, row
		for d.parsed[open].inFence {
			open--
		}
		for close+1 < len(d.lines) && d.parsed[close].outFence {
			close++
		}
		if d.parsed[close].outFence {
			// Nothing closes the block: below it is still code.
			at := d.start(open)
			return at, at
		}
		at := d.start(close) + len(d.lines[close].body())
		return at, at
	}
	if a != b {
		return a, b
	}
	body, p := d.lines[i].body(), d.parsed[i]
	start, end := a-x, a-x+len(body)
	if strings.TrimSpace(body[p.prefix:]) == "" {
		return start, end
	}
	if x == 0 {
		return start, start
	}
	split = split && p.kind == Paragraph
	for _, s := range p.spans {
		split = split && !(x > s.From && x < s.To)
	}
	if split {
		return a, a
	}
	return end, end
}
