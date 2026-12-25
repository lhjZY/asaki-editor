package editor

import (
	"strings"
	"unicode"

	"github.com/clipperhouse/uax29/v2/sentences"
)

// SentenceAt returns the sentence that holds offset, as byte offsets,
// without the spaces after it. Between two sentences the spaces belong to
// the first. A line's prefix, such as a heading's hashes, is no part of
// its sentences; a format's markers go with a sentence that holds all of
// its text. Code and pictures have no sentences, nor has a line with
// nothing after its prefix: there it returns the line.
func (e *Editor) SentenceAt(off int) (int, int) {
	off = min(e.Len(), max(0, off))
	i, x := e.doc.locate(off)
	found, ok := span{}, false
	for _, s := range e.sentences(i) {
		if ok && s.from > x {
			break
		}
		found, ok = s, true
	}
	if !ok {
		return e.LineAt(off)
	}
	return off - x + found.from, off - x + found.to
}

// span is a stretch of a line, in bytes from its start.
type span struct{ from, to int }

// sentences are the sentences of the line at row, by Unicode's rules.
func (e *Editor) sentences(row int) []span {
	p := e.doc.parsed[row]
	if p.kind == Fence || p.kind == CodeBlock || p.kind == ImageLine {
		return nil
	}
	body := e.doc.lines[row].body()
	// The text as one reads it: markers would come between a full stop and
	// the quote that closes after it, and the stops in code end nothing.
	const shown, marker, literal = 0, 1, 2
	marks := make([]byte, len(body))
	mark := func(from, to int, as byte) {
		for i := from; i < to; i++ {
			marks[i] = as
		}
	}
	for _, s := range p.spans {
		if s.Kind == InlineCode {
			mark(s.Content, s.End, literal)
		}
	}
	for _, s := range p.spans {
		mark(s.From, s.Content, marker)
		mark(s.End, s.To, marker)
	}
	var text strings.Builder
	var at []int // where each byte of text stands in body
	for i := p.prefix; i < len(body); i++ {
		switch marks[i] {
		case shown:
			text.WriteByte(body[i])
		case literal:
			text.WriteByte('X') // a capital may start a sentence
		default:
			continue
		}
		at = append(at, i)
	}
	var out []span
	start := 0
	for it := sentences.FromString(text.String()); it.Next(); {
		s := it.Value()
		a := start + len(s) - len(strings.TrimLeftFunc(s, unicode.IsSpace))
		b := start + len(strings.TrimRightFunc(s, unicode.IsSpace))
		start += len(s)
		if a < b {
			out = append(out, whole(span{at[a], at[b-1] + 1}, p.spans))
		}
	}
	return out
}

// whole widens s over the markers of the formats and links it holds all
// the text of.
func whole(s span, formats []Span) span {
	for grown := true; grown; {
		grown = false
		for _, f := range formats {
			if s.from <= f.Content && f.End <= s.to && (f.From < s.from || s.to < f.To) {
				s.from, s.to = min(s.from, f.From), max(s.to, f.To)
				grown = true
			}
		}
	}
	return s
}
