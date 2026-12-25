package editor

import (
	"unicode"
	"unicode/utf8"
)

// A scope is a stretch of a line one writes in and then leaves: the text
// between a pair's two sides or a format's two markers. Its columns are
// bytes of the line, named as a Span's are.
type scope struct{ from, content, end, to int }

// scopes lists the scopes of the line at row. Code is literal, so a code
// block has none and inline code holds none; the code span itself is one.
func (e *Editor) scopes(row int) []scope {
	p := e.doc.parsed[row]
	if p.inFence || p.outFence || p.kind == ImageLine {
		return nil
	}
	text := e.doc.lines[row].body()
	var out []scope
	// Markers, link targets, escapes and code hold no sides of a pair.
	var opaque [][2]int
	for _, s := range p.spans {
		switch s.Kind {
		case Escape:
			opaque = append(opaque, [2]int{s.From, s.To})
			continue
		case InlineCode:
			opaque = append(opaque, [2]int{s.From, s.To})
		default:
			opaque = append(opaque, [2]int{s.From, s.Content}, [2]int{s.End, s.To})
		}
		// Formats over the same text, as in ***bold italic***, are one scope.
		if k := len(out) - 1; k >= 0 && out[k].content == s.From && out[k].end == s.To {
			out[k].content, out[k].end = s.Content, s.End
			continue
		}
		out = append(out, scope{s.From, s.Content, s.End, s.To})
	}
	if e.Rules.Pairs {
		out = append(out, pairs(text, p.prefix, opaque, e.Rules.QuotePairs)...)
	}
	return out
}

// pairs finds the balanced pairs of text from byte at on, passing over the
// opaque ranges. A side with no mate is text. Straight quotes pair only
// with quotes on, as Typing pairs them only then.
func pairs(text string, at int, opaque [][2]int, quotes bool) []scope {
	hidden := make([]bool, len(text))
	for _, r := range opaque {
		for i := r[0]; i < r[1]; i++ {
			hidden[i] = true
		}
	}
	type side struct {
		closer        rune
		from, content int
	}
	var open []side
	var out []scope
	prev := rune(0)
	for i := at; i < len(text); {
		r, n := utf8.DecodeRuneInString(text[i:])
		next, _ := utf8.DecodeRuneInString(text[i+n:])
		from, was := i, prev
		i, prev = i+n, r
		straight := r == '"' || r == '\''
		switch {
		case hidden[from], straight && !quotes:
			continue
		case (r == '\'' || r == '’') && unicode.Is(unicode.Latin, was) && unicode.Is(unicode.Latin, next):
			continue // an apostrophe
		}
		// A closer ends the nearest side it closes, and the sides opened
		// since stay open for good. A straight quote closes only what it
		// would otherwise open inside of.
		k := len(open) - 1
		for k >= 0 && open[k].closer != r && !straight {
			k--
		}
		if k >= 0 && open[k].closer == r {
			out = append(out, scope{open[k].from, open[k].content, from, i})
			open = open[:k]
			continue
		}
		if r == '\'' && latin(was) {
			continue // as after a plural or a measure, it opens nothing
		}
		if closer, ok := mates[r]; ok {
			open = append(open, side{closer, from, i})
		}
	}
	return out
}

// exit is where Leave goes: past the end of the innermost scope around the
// selection, or from a code block's opening fence to its first line.
func (e *Editor) exit() (int, bool) {
	if !e.Rules.Leave {
		return 0, false
	}
	a, b := e.sel.Bounds()
	i, x := e.doc.locate(a)
	j, y := e.doc.locate(b)
	if i != j {
		return 0, false
	}
	if p := e.doc.parsed[i]; p.kind == Fence && p.outFence {
		ok := x >= p.indent+len(fence) && i+1 < len(e.doc.lines) && e.doc.parsed[i+1].kind == CodeBlock
		return e.doc.start(i + 1), ok
	}
	to, ok := 0, false
	for _, s := range e.scopes(i) {
		if x > s.from && y < s.to && (!ok || s.to < to) {
			to, ok = s.to, true
		}
	}
	return a - x + to, ok
}

// entry is where Return goes: the inner end of the scope that ends right
// at the caret, however the caret came there.
func (e *Editor) entry() (int, bool) {
	a, b := e.sel.Bounds()
	if !e.Rules.Leave || a != b {
		return 0, false
	}
	i, x := e.doc.locate(a)
	for _, s := range e.scopes(i) {
		if s.to == x {
			return a - x + s.end, true
		}
	}
	return 0, false
}

// Leave moves the caret past the end of the innermost pair, format or link
// it stands in, or from a code block's opening fence into the code. It
// reports false with nothing to leave, for the key to mean something else.
func (e *Editor) Leave() bool {
	to, ok := e.exit()
	return ok && e.Select(to, to)
}

// Return goes back into the pair, format or link that ends at the caret,
// to where Leave would have left it from.
func (e *Editor) Return() bool {
	to, ok := e.entry()
	return ok && e.Select(to, to)
}

// SelectScope grows the selection to the next scope around it: the pair or
// format, the line, the list or quote or code block it belongs to, a level
// at a time, and the whole text last. With Rules.GrowSelection off it
// selects the whole text at once. It reports whether there was more to
// select.
func (e *Editor) SelectScope() bool {
	s, ok := e.wider()
	return ok && e.climb(s)
}

// ExpandSelection grows the selection as SelectScope does, the word at the
// caret and the sentence among the steps, whatever Rules.GrowSelection. It
// reports whether there was more to select.
func (e *Editor) ExpandSelection() bool {
	a, b := e.sel.Bounds()
	i, x := e.doc.locate(a)
	steps := e.around(a, b)
	if a == b && !e.doc.image(i) {
		if w, ok := e.wordBy(i, x); ok {
			steps = append(steps, Selection{a - x + w.start, a - x + w.end})
		}
	}
	for _, s := range e.sentences(i) {
		steps = append(steps, Selection{a - x + s.from, a - x + s.to})
	}
	s, ok := e.smallest(steps, a, b)
	return ok && e.climb(s)
}

// ShrinkSelection goes back to what the last SelectScope or
// ExpandSelection grew the selection from, a step each time, down to where
// it began. It reports false once anything else has selected or changed
// the text.
func (e *Editor) ShrinkSelection() bool {
	c := e.climbed
	if len(c.from) == 0 || c.at != e.sel || c.version != e.version {
		return false
	}
	last := len(c.from) - 1
	if to := c.from[last]; !e.Select(to.Anchor, to.Head) {
		return false
	}
	e.climbed = climb{e.sel, e.version, c.from[:last]}
	return true
}

// A climb is the selections the present one, at, grew from, first to last.
type climb struct {
	at      Selection
	version uint64
	from    []Selection
}

// climb selects s, a step wider than the selection.
func (e *Editor) climb(s Selection) bool {
	c, was := e.climbed, e.sel
	if c.at != was || c.version != e.version {
		c.from = nil
	}
	if !e.Select(s.Anchor, s.Head) {
		return false
	}
	e.climbed = climb{e.sel, e.version, append(c.from, was)}
	return true
}

// wordBy is the word at x in the line at row: the one that holds it, or
// else the one that ends there.
func (e *Editor) wordBy(row, x int) (word piece, ok bool) {
	for _, p := range e.pieces(e.doc.lines[row].body()) {
		if p.word && p.start <= x && x <= p.end {
			word, ok = p, true
		}
	}
	return word, ok
}

// wider is the smallest scope that holds the selection and more. A caret
// takes the innermost scope with something in it.
func (e *Editor) wider() (Selection, bool) {
	a, b := e.sel.Bounds()
	if !e.Rules.GrowSelection {
		return e.smallest(nil, a, b)
	}
	return e.smallest(e.around(a, b), a, b)
}

// smallest is the smallest of steps, or else the whole text, that holds
// the range from a to b and more.
func (e *Editor) smallest(steps []Selection, a, b int) (Selection, bool) {
	best := Selection{0, e.Len()}
	for _, s := range steps {
		if s.Anchor <= a && b <= s.Head && s.Head-s.Anchor > b-a && s.Head-s.Anchor < best.Head-best.Anchor {
			best = s
		}
	}
	return best, best.Head-best.Anchor > b-a
}

// around lists the scopes the range from a to b may stand in, in no order;
// some may not hold it.
func (e *Editor) around(a, b int) []Selection {
	i, x := e.doc.locate(a)
	var out []Selection
	for _, s := range e.scopes(i) {
		out = append(out, Selection{a - x + s.content, a - x + s.end})
	}
	rows := func(first, last int) {
		out = append(out, Selection{e.doc.start(first), e.doc.start(last) + len(e.doc.lines[last].body())})
	}
	// run is the rows around row that same holds, one after another.
	run := func(row int, same func(syntax) bool) (first, last int) {
		first, last = row, row
		for first > 0 && same(e.doc.parsed[first-1]) {
			first--
		}
		for last+1 < len(e.doc.lines) && same(e.doc.parsed[last+1]) {
			last++
		}
		return first, last
	}
	p := e.doc.parsed[i]
	switch {
	case p.kind == Fence || p.kind == CodeBlock:
		// The code, then the block with its fences.
		first, last := i, i
		for e.doc.parsed[first].inFence {
			first--
		}
		for e.doc.parsed[last].outFence && last+1 < len(e.doc.lines) {
			last++
		}
		end := last
		if !e.doc.parsed[last].outFence {
			end--
		}
		if end > first {
			rows(first+1, end)
		}
		rows(first, last)
	case listItem(p):
		rows(i, i)
		top, bottom := run(i, listItem)
		// Each level: the item with what is nested in it, then the list of
		// the items beside it, out to the whole list.
		for item := i; ; {
			indent := e.doc.parsed[item].indent
			end := item
			for end < bottom && e.doc.parsed[end+1].indent > indent {
				end++
			}
			rows(item, end)
			first, last := item, end
			for first > top && e.doc.parsed[first-1].indent >= indent {
				first--
			}
			for last < bottom && e.doc.parsed[last+1].indent >= indent {
				last++
			}
			rows(first, last)
			if first == top {
				break
			}
			item = first - 1
		}
		rows(top, bottom)
	case p.kind == Quote:
		rows(i, i)
		rows(run(i, func(q syntax) bool { return q.kind == Quote }))
	default:
		rows(i, i)
	}
	return out
}
