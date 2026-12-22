package editor

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

type Kind string

const (
	Paragraph  Kind = "paragraph"
	Heading    Kind = "heading"
	Quote      Kind = "quote"
	Bullet     Kind = "bullet"
	Ordered    Kind = "ordered"
	Task       Kind = "task"
	Fence      Kind = "fence"
	CodeBlock  Kind = "codeBlock"
	Strong     Kind = "strong"
	Emphasis   Kind = "emphasis"
	InlineCode Kind = "inlineCode"
	// Strike is GFM strikethrough, ~~text~~. A single tilde stays literal.
	Strike Kind = "strike"
	Link   Kind = "link"
	// Escape is a backslash before ASCII punctuation: the punctuation
	// shows as written and the backslash hides like a marker.
	Escape Kind = "escape"
	// ImageLine is a line holding one picture, ![alt](address), once
	// SetImages turned pictures on. Its only span covers the picture, with
	// the description as its text and the address as its URL.
	ImageLine Kind = "image"
)

// Span positions are UTF-8 bytes relative to the line. From:To includes
// delimiters; Content:End is the visible text in reading mode.
type Span struct {
	Kind                   Kind
	From, Content, End, To int
	URL                    string
}

type syntax struct {
	kind                          Kind
	prefix, level, indent, number int
	checked                       bool
	language                      string
	inFence, outFence             bool
	spans                         []Span
}

// Line is a detached layout snapshot. Start is document-relative.
// ID is stable across edits on this line; it is not a content hash.
type Line struct {
	ID            uint64
	Start         int
	Text, Ending  string
	Kind          Kind
	Prefix, Level int
	Checked       bool
	Language      string
	Spans         []Span
}

func (e *Editor) Line(i int) Line {
	l := e.LineHeader(i)
	l.Spans = slices.Clone(e.doc.parsed[i].spans)
	return l
}

// RowAt returns the index of the Markdown line holding offset.
func (e *Editor) RowAt(off int) int {
	i, _ := e.doc.locate(min(e.Len(), max(0, off)))
	return i
}

// LineHeader returns block metadata without copying inline spans. Renderers
// can reuse the previous spans if Text and Kind have not changed.
func (e *Editor) LineHeader(i int) Line {
	l := e.doc.lines[i]
	t := l.body()
	p := e.doc.parsed[i]
	return Line{ID: l.id, Start: e.doc.start(i), Text: t, Ending: l.raw[len(t):], Kind: p.kind,
		Prefix: p.prefix, Level: p.level, Checked: p.checked, Language: p.language}
}

// Reveal reports the inline markers exposed at a line-relative caret.
// Links are edited via the link command instead of expanding their URL.
func (s Span) Reveal(col int) bool {
	return s.Kind != Link && col > s.From && col < s.To
}

// reparse parses lines from first, through end and on while fences
// change, and returns where it stopped.
func (d *document) reparse(first, end int) int {
	fenced := first > 0 && d.parsed[first-1].outFence
	i := first
	for ; i < len(d.lines); i++ {
		if i >= end && d.parsed[i].inFence == fenced {
			break
		}
		text := d.lines[i].body()
		p := parseLine(text, fenced)
		if d.images && p.kind == Paragraph && d.lines[i].id != d.draft {
			if span, ok := parseImage(text); ok {
				p.kind, p.spans = ImageLine, []Span{span}
			}
		}
		d.parsed[i] = p
		fenced = p.outFence
	}
	return i
}

var listMarker = regexp.MustCompile("^([-+*]|[0-9]{1,9}[.)])[ \\t]+")
var taskBox = regexp.MustCompile(`^\[[xX ]\][ \t]+`)

const fence = "```"

func parseLine(text string, inside bool) syntax {
	s := strings.TrimLeft(text, " \t")
	p := syntax{kind: Paragraph, indent: len(text) - len(s), inFence: inside}
	if inside {
		if strings.TrimSpace(s) == fence {
			p.kind = Fence
		} else {
			p.kind = CodeBlock
			p.outFence = true
		}
		return p
	}
	if info, ok := strings.CutPrefix(s, fence); ok && !strings.Contains(info, "`") {
		p.kind, p.outFence = Fence, true
		if fields := strings.Fields(info); len(fields) > 0 {
			p.language = fields[0]
		}
		return p
	}
	if n := len(s) - len(strings.TrimLeft(s, "#")); n > 0 && n <= 6 && n < len(s) && s[n] == ' ' {
		p.kind, p.level, p.prefix = Heading, n, p.indent+n+1
	} else if strings.HasPrefix(s, "> ") {
		p.kind, p.prefix = Quote, p.indent+2
	} else if marker := listMarker.FindString(s); marker != "" {
		p.prefix = p.indent + len(marker)
		if marker[0] >= '0' && marker[0] <= '9' {
			p.kind = Ordered
			p.number, _ = strconv.Atoi(strings.TrimRight(marker, ". )\t"))
		} else if box := taskBox.FindString(text[p.prefix:]); box != "" {
			p.kind, p.checked = Task, box[1] != ' '
			p.prefix += len(box)
		} else {
			p.kind = Bullet
		}
	}
	p.spans = inline(text, p.prefix)
	return p
}

// inline finds the inline spans of a line after its block prefix, parents
// before the spans nested in them. Incomplete markup stays literal. Code
// spans and link targets are opaque; link labels hold formats of their own.
func inline(text string, start int) []Span {
	spans := inlineIn(text, start, len(text), nil)
	slices.SortStableFunc(spans, func(a, b Span) int {
		if a.From != b.From {
			return a.From - b.From
		}
		return b.To - a.To
	})
	return spans
}

// delimiter is a run of * or _ that may open or close emphasis, or of
// exactly two ~ that may open or close a strikethrough.
type delimiter struct {
	at, n, size int // where the unused part starts, its length, the run's length
	c           byte
	open, close bool
	active      bool
}

func inlineIn(text string, from, to int, spans []Span) []Span {
	var runs []delimiter
	for i := from; i < to; {
		c := text[i]
		switch {
		case c == '\\' && i+1 < to && asciiPunct(text[i+1]):
			spans = append(spans, Span{Escape, i, i + 1, i + 2, i + 2, ""})
			i += 2
			continue
		case c == '`':
			n := run(text, i, to)
			if n == 1 {
				if k := strings.IndexByte(text[i+1:to], '`'); k > 0 && run(text, i+1+k, to) == 1 {
					end := i + 1 + k
					spans = append(spans, Span{InlineCode, i, i + 1, end, end + 1, ""})
					i = end + 1
					continue
				}
			}
			i += n
			continue
		case c == '[' && (i == 0 || text[i-1] != '!'):
			if span, ok := link(text, i, to); ok {
				spans = append(spans, span)
				spans = inlineIn(text, span.Content, span.End, spans)
				i = span.To
				continue
			}
		case c == '*' || c == '_':
			n := run(text, i, to)
			open, close := flanking(text, i, i+n, from, to)
			if c == '_' {
				before, _ := utf8.DecodeLastRuneInString(text[from:i])
				after, _ := utf8.DecodeRuneInString(text[i+n : to])
				open, close = open && (!close || unicode.IsPunct(before)), close && (!open || unicode.IsPunct(after))
			}
			runs = append(runs, delimiter{i, n, n, c, open, close, true})
			i += n
			continue
		case c == '~':
			n := run(text, i, to)
			if n == 2 {
				open, close := flanking(text, i, i+n, from, to)
				runs = append(runs, delimiter{i, n, n, c, open, close, true})
			}
			i += n
			continue
		}
		i++
	}
	return emphasis(runs, spans)
}

// emphasis pairs delimiter runs as CommonMark does: each closer takes the
// nearest opener of its character, two characters when both have them.
// Unlike CommonMark, a pair whose runs keep characters left over stays
// literal, so **计划* does not turn italic on its way to bold.
func emphasis(runs []delimiter, spans []Span) []Span {
	type pair struct {
		span           Span
		opener, closer int
	}
	var pairs []pair
	for c := 0; c < len(runs); c++ {
		closer := &runs[c]
		for closer.close && closer.n > 0 {
			o := c - 1
			for ; o >= 0; o-- {
				opener := &runs[o]
				if !opener.active || !opener.open || opener.n == 0 || opener.c != closer.c {
					continue
				}
				// The rule of three: a run that both opens and closes pairs
				// only when the lengths do not add to a multiple of three.
				// Tildes always come in twos and skip it.
				if closer.c != '~' && (opener.close || closer.open) && (opener.size+closer.size)%3 == 0 && (opener.size%3 != 0 || closer.size%3 != 0) {
					continue
				}
				break
			}
			if o < 0 {
				break
			}
			opener := &runs[o]
			use, kind := 1, Emphasis
			if closer.c == '~' {
				use, kind = 2, Strike
			} else if opener.n >= 2 && closer.n >= 2 {
				use, kind = 2, Strong
			}
			opener.n -= use
			content := opener.at + opener.n + use
			pairs = append(pairs, pair{Span{kind, content - use, content, closer.at, closer.at + use, ""}, o, c})
			closer.at += use
			closer.n -= use
			for k := o + 1; k < c; k++ {
				runs[k].active = false
			}
		}
	}
	for _, p := range pairs {
		if runs[p.opener].n == 0 && runs[p.closer].n == 0 {
			spans = append(spans, p.span)
		}
	}
	return spans
}

func run(text string, i, to int) int {
	n := 1
	for i+n < to && text[i+n] == text[i] {
		n++
	}
	return n
}

// flanking reports whether the run text[i:j] can open and close emphasis.
// Han, kana and Hangul count as space beside punctuation, so **“引号”**
// in Chinese prose formats as it reads.
func flanking(text string, i, j, from, to int) (open, close bool) {
	before, after := ' ', ' '
	if i > from {
		before, _ = utf8.DecodeLastRuneInString(text[from:i])
	}
	if j < to {
		after, _ = utf8.DecodeRuneInString(text[j:to])
	}
	loose := func(r rune) bool { return unicode.IsSpace(r) || unicode.IsPunct(r) || unicode.IsSymbol(r) || cjk(r) }
	punct := func(r rune) bool { return unicode.IsPunct(r) || unicode.IsSymbol(r) }
	open = !unicode.IsSpace(after) && (!punct(after) || loose(before))
	close = !unicode.IsSpace(before) && (!punct(before) || loose(after))
	return
}

// link reads [label](url) at i. Labels hold no brackets; targets hold no
// spaces, and their parentheses pair up, as in a Wikipedia address.
func link(text string, i, to int) (Span, bool) {
	close := strings.Index(text[i+1:to], "](")
	if close <= 0 || strings.ContainsAny(text[i+1:i+1+close], "[]") {
		return Span{}, false
	}
	end := i + 1 + close
	stop, ok := target(text, end+2, to)
	if !ok {
		return Span{}, false
	}
	return Span{Link, i, i + 1, end, stop + 1, text[end+2 : stop]}, true
}

// target reads the address after ]( at from and returns where the
// parenthesis that closes it is.
func target(text string, from, to int) (int, bool) {
	depth := 0
	for j := from; j < to; j++ {
		switch text[j] {
		case ' ', '\t':
			return 0, false
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
				continue
			}
			return j, j > from
		}
	}
	return 0, false
}

// balanced reports whether the parentheses of s pair up in order.
func balanced(s string) bool {
	depth := 0
	for _, c := range s {
		switch c {
		case '(':
			depth++
		case ')':
			if depth--; depth < 0 {
				return false
			}
		}
	}
	return depth == 0
}

func asciiPunct(c byte) bool {
	return c >= '!' && c <= '/' || c >= ':' && c <= '@' || c >= '[' && c <= '`' || c >= '{' && c <= '~'
}

func asciiWord(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}

type formatEdit struct {
	from, to  int
	text      string
	selection Selection
}

// The toolbar and keyboard shortcuts validate the exact same operation.
func (e *Editor) formatEdit(kind Kind) (formatEdit, bool) {
	delim := ""
	switch kind {
	case Strong:
		delim = "**"
	case Emphasis:
		delim = "*"
	case InlineCode:
		delim = "`"
	case Strike:
		delim = "~~"
	default:
		return formatEdit{}, false
	}
	a, b := e.sel.Bounds()
	i, x := e.doc.locate(a)
	j, y := e.doc.locate(b)
	p := e.doc.parsed[i]
	if a == b || i != j || p.inFence || p.outFence || p.kind == ImageLine || x < p.prefix {
		return formatEdit{}, false
	}
	base := a - x
	for _, s := range p.spans {
		if s.Kind == kind && ((x == s.Content && y == s.End) || (x == s.From && y == s.To)) {
			body := e.doc.lines[i].raw[s.Content:s.End]
			pos := base + s.From
			sel := Selection{pos, pos + len(body)}
			if e.sel.Anchor > e.sel.Head {
				sel.Anchor, sel.Head = sel.Head, sel.Anchor
			}
			return formatEdit{pos, base + s.To, body, sel}, true
		}
	}
	// Formats nest: the selection may lie inside another format's text or
	// hold whole formats, but never cross a marker or sit in code.
	for _, s := range p.spans {
		inside := x >= s.Content && y <= s.End && s.Kind != InlineCode && s.Kind != Escape && s.Kind != kind
		holds := x <= s.From && y >= s.To
		if x < s.To && y > s.From && !inside && !holds {
			return formatEdit{}, false
		}
	}
	body := e.Selected()
	if strings.TrimSpace(body) != body || strings.Contains(body, delim) {
		return formatEdit{}, false
	}
	sel := Selection{e.sel.Anchor + len(delim), e.sel.Head + len(delim)}
	return formatEdit{a, b, delim + body + delim, sel}, true
}

// CanToggle reports whether formatting can preserve the entire selection.
func (e *Editor) CanToggle(kind Kind) bool {
	if e.ReadOnly {
		return false
	}
	_, ok := e.formatEdit(kind)
	return ok
}

// Toggle applies or removes one inline style as a single undoable edit.
func (e *Editor) Toggle(kind Kind) bool {
	edit, ok := e.formatEdit(kind)
	if !ok {
		return false
	}
	return e.replace(edit.from, edit.to, edit.text, "format", edit.selection, nil)
}

func (e *Editor) ToggleTask(row int) bool {
	if row < 0 || row >= e.LineCount() {
		return false
	}
	p := e.doc.parsed[row]
	if p.kind != Task {
		return false
	}
	line := e.doc.lines[row].raw
	at := e.doc.start(row) + strings.IndexByte(line[:p.prefix], '[') + 1
	value := "x"
	if p.checked {
		value = " "
	}
	return e.replace(at, at+1, value, "task", e.sel, nil)
}

// LinkAt returns the source link under a document byte offset.
func (e *Editor) LinkAt(off int) (Span, bool) {
	if off < 0 || off > e.Len() {
		return Span{}, false
	}
	i, x := e.doc.locate(off)
	for _, s := range e.doc.parsed[i].spans {
		if s.Kind == Link && x >= s.From && x < s.To {
			return s, true
		}
	}
	return Span{}, false
}

// RequestLink asks the host to open the link at off. Links that would run
// script are never requested.
func (e *Editor) RequestLink(off int) bool {
	s, ok := e.LinkAt(off)
	if !ok || LinkKindOf(s.URL) == UnsafeLink {
		return false
	}
	e.emit(Event{Kind: OpenLinkRequested, URL: s.URL})
	return true
}

// LinkDraft describes a complete existing link or a plain range that can
// become one. From and To are document byte offsets including its delimiters.
type LinkDraft struct {
	From, To   int
	Label, URL string
}

func (e *Editor) LinkDraft() (LinkDraft, bool) {
	if e.ReadOnly {
		return LinkDraft{}, false
	}
	a, b := e.sel.Bounds()
	i, x := e.doc.locate(a)
	j, y := e.doc.locate(b)
	p := e.doc.parsed[i]
	if i != j || p.inFence || p.outFence || p.kind == ImageLine || x < p.prefix {
		return LinkDraft{}, false
	}
	for _, s := range p.spans {
		if s.Kind == Link && x >= s.From && x < s.To && y <= s.To {
			base := a - x
			return LinkDraft{base + s.From, base + s.To, e.doc.lines[i].raw[s.Content:s.End], s.URL}, true
		}
		if x < s.To && y > s.From {
			return LinkDraft{}, false
		}
	}
	if e.literalAt(i, x) || strings.ContainsAny(e.Selected(), "[]\r\n") {
		return LinkDraft{}, false
	}
	return LinkDraft{From: a, To: b, Label: e.Selected()}, true
}

// ValidLink limits edits to forms the inline parser can round-trip, and
// refuses addresses that run script. What else may open is the host's call.
func ValidLink(label, url string) bool {
	return strings.TrimSpace(label) != "" && url != "" && !strings.ContainsAny(label, "[]\r\n") &&
		!strings.ContainsAny(url, " \t\r\n") && balanced(url) && LinkKindOf(url) != UnsafeLink &&
		utf8.ValidString(label) && utf8.ValidString(url)
}

// LinkKind sorts link targets for the host's opening policy.
type LinkKind string

const (
	WebLink      LinkKind = "web"      // http and https
	MailLink     LinkKind = "mail"     // mailto
	RelativeLink LinkKind = "relative" // a path or #anchor, resolved by the host
	OtherLink    LinkKind = "other"    // any other scheme, as file: or an app's own
	UnsafeLink   LinkKind = "unsafe"   // javascript:, vbscript: and data:, never opened
)

// LinkKindOf classifies a link target by its scheme.
func LinkKindOf(url string) LinkKind {
	colon := strings.IndexByte(url, ':')
	if colon <= 0 || strings.ContainsAny(url[:colon], "/?#") {
		return RelativeLink
	}
	// Browsers drop leading spaces before they read the scheme.
	scheme := strings.ToLower(strings.TrimSpace(url[:colon]))
	for _, r := range scheme {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '+' || r == '-' || r == '.') {
			return RelativeLink
		}
	}
	switch scheme {
	case "http", "https":
		return WebLink
	case "mailto":
		return MailLink
	case "javascript", "vbscript", "data":
		return UnsafeLink
	}
	if len(scheme) == 1 {
		return RelativeLink // a Windows drive, C:\notes
	}
	return OtherLink
}

func (e *Editor) SetLink(label, url string) bool {
	d, ok := e.LinkDraft()
	if !ok || !ValidLink(label, url) {
		return false
	}
	text := "[" + label + "](" + url + ")"
	end := d.From + len(text)
	return e.replace(d.From, d.To, text, "link", Selection{end, end}, nil)
}

func (e *Editor) RemoveLink() bool {
	d, ok := e.LinkDraft()
	if !ok || d.URL == "" {
		return false
	}
	sel := Selection{d.From, d.From + len(d.Label)}
	if e.sel.Anchor > e.sel.Head {
		sel.Anchor, sel.Head = sel.Head, sel.Anchor
	}
	return e.replace(d.From, d.To, d.Label, "unlink", sel, nil)
}
