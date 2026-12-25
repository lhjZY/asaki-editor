package editor

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/rivo/uniseg"
)

// piece is a word, or a run of spaces or punctuation, within one line.
type piece struct {
	start, end int
	word       bool
}

// wordy reports whether a segment is a word rather than spaces or
// punctuation.
func wordy(s string) bool {
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return true
		}
	}
	return false
}

func ideographic(s string) bool {
	r, _ := utf8.DecodeRuneInString(s)
	return hanKana(r)
}

// pieces splits a line body by Unicode word boundaries, then hands each
// run of Han and kana to the Segmenter, if any.
func (e *Editor) pieces(body string) []piece {
	var out []piece
	at, rest, state := 0, body, -1
	run := -1 // start of the current Han and kana run
	flush := func(end int) {
		if run < 0 {
			return
		}
		out = append(out, e.segment(body, run, end)...)
		run = -1
	}
	for len(rest) > 0 {
		w, tail, next := uniseg.FirstWordInString(rest, state)
		end := at + len(w)
		if ideographic(w) {
			if run < 0 {
				run = at
			}
		} else {
			flush(at)
			out = append(out, piece{at, end, wordy(w)})
		}
		at, rest, state = end, tail, next
	}
	flush(at)
	return out
}

func (e *Editor) segment(body string, from, to int) []piece {
	run := body[from:to]
	var words []string
	if e.Segmenter != nil {
		words = e.Segmenter(run)
		if strings.Join(words, "") != run {
			words = nil
		}
	}
	var out []piece
	if words == nil {
		for i, r := range run {
			out = append(out, piece{from + i, from + i + utf8.RuneLen(r), true})
		}
		return out
	}
	at := from
	for _, w := range words {
		if w != "" {
			out = append(out, piece{at, at + len(w), true})
			at += len(w)
		}
	}
	return out
}

// WordAt returns the word, or the run of spaces or punctuation, that holds
// offset, as byte offsets. At a line end it returns the last piece. In a
// code block's fence it is the backticks, or all that is written after
// them, so that a double click takes the language's name whole.
func (e *Editor) WordAt(off int) (int, int) {
	off = min(e.Len(), max(0, off))
	i, x := e.doc.locate(off)
	start := off - x
	if e.doc.image(i) {
		return start, start + len(e.doc.lines[i].body())
	}
	if from, to, ok := e.fenceRun(i, x); ok {
		return start + from, start + to
	}
	ps := e.pieces(e.doc.lines[i].body())
	if len(ps) == 0 {
		return off, off
	}
	for _, p := range ps {
		if x < p.end {
			return start + p.start, start + p.end
		}
	}
	last := ps[len(ps)-1]
	return start + last.start, start + last.end
}

// fenceRun is the part of row i, a code block's fence, that x is in: its
// backticks, or its info string.
func (e *Editor) fenceRun(i, x int) (from, to int, ok bool) {
	p, body := e.doc.parsed[i], e.doc.lines[i].body()
	if p.kind != Fence || x < p.indent {
		return 0, 0, false
	}
	ticks := p.indent + len(fence)
	info := strings.TrimSpace(body[ticks:])
	if x < ticks || info == "" {
		return p.indent, ticks, true
	}
	from = ticks + strings.Index(body[ticks:], info)
	return from, from + len(info), true
}

// WordStep returns where ⌥← or ⌥→ lands from off: the start of the
// previous word or the end of the next one, skipping spaces and
// punctuation. At a line edge it crosses the line ending. With Rules.Words
// off it is one character on.
func (e *Editor) WordStep(off, dir int) int {
	off = min(e.Len(), max(0, off))
	if !e.Rules.Words {
		return e.doc.step(off, dir)
	}
	i, x := e.doc.locate(off)
	body := e.doc.lines[i].body()
	if dir < 0 && x == 0 || dir > 0 && x >= len(body) {
		return e.doc.step(off, dir)
	}
	start := off - x
	target := start
	if dir > 0 {
		target = start + len(body)
	}
	if e.doc.image(i) {
		return target
	}
	for _, p := range e.pieces(body) {
		if !p.word {
			continue
		}
		if dir < 0 && p.start < x {
			target = start + p.start
		}
		if dir > 0 && p.end > x {
			return start + p.end
		}
	}
	return target
}

// MoveWord moves or extends the selection by one word.
func (e *Editor) MoveWord(dir int, extend bool) {
	a, b := e.sel.Bounds()
	head := e.sel.Head
	if !extend && a != b {
		head = a
		if dir > 0 {
			head = b
		}
	}
	head = e.WordStep(head, dir)
	anchor := head
	if extend {
		anchor = e.sel.Anchor
	}
	e.Select(anchor, head)
}

// Erase deletes the selection, or the text between the caret and to when
// the selection is empty, as one undo step. Word and line deletion use it.
func (e *Editor) Erase(to int) bool {
	a, b := e.sel.Bounds()
	if a == b {
		if !e.doc.boundary(to) {
			return false
		}
		a, b = min(a, to), max(a, to)
	}
	if a == b {
		return false
	}
	e.closeStep()
	ok := e.replace(a, b, "", "erase", Selection{a, a}, nil)
	if !ok && !e.ReadOnly && to > a {
		e.Select(to, to) // up to a picture, as Delete
	}
	e.closeStep()
	return ok
}

// LineAt returns the Markdown line that holds offset, without its line
// ending, as a triple click selects it.
func (e *Editor) LineAt(off int) (int, int) {
	i, _ := e.doc.locate(min(e.Len(), max(0, off)))
	start := e.doc.start(i)
	return start, start + len(e.doc.lines[i].body())
}
