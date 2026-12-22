package editor

import (
	"strconv"
	"strings"
)

// Block reports the block style every line the selection touches shares,
// for a toolbar to show as on: Paragraph, Heading with its level, Quote,
// Bullet, Ordered or CodeBlock. Task items count as Bullet; Line tells
// them apart. A selection inside one fenced code block, its fences
// included, reports CodeBlock. Blank lines of a selection over several
// lines are passed over, as SetBlock leaves them, and so are pictures. ok
// is false when the lines differ, when they reach in or out of a code
// block, and when there is nothing but pictures.
func (e *Editor) Block() (kind Kind, level int, ok bool) {
	first, last := e.blockRows()
	if _, _, code, ok := e.fenceAround(first, last); !ok {
		return "", 0, false
	} else if code {
		return CodeBlock, 0, true
	}
	images := false
	for i := first; i <= last; i++ {
		if e.doc.image(i) {
			images = true
			continue
		}
		if first < last && e.blank(i) {
			continue
		}
		k, l := e.blockOf(i)
		if kind != "" && (k != kind || l != level) {
			return "", 0, false
		}
		kind, level = k, l
	}
	if kind == "" && images {
		return "", 0, false
	}
	if kind == "" {
		return Paragraph, 0, true
	}
	return kind, level, true
}

// CanSetBlock reports whether SetBlock takes kind and level here: the
// editor is writable, kind is Paragraph, Heading with a level from 1 to 6,
// Quote, Bullet, Ordered or CodeBlock, and the selection does not reach in
// or out of a code block. Pictures take no style: a selection of nothing
// else is refused, and so is a code block around one. SetBlock may still leave the text as it is, as
// when the lines already are such a list.
func (e *Editor) CanSetBlock(kind Kind, level int) bool {
	if e.ReadOnly || !blockKind(kind, level) {
		return false
	}
	first, last := e.blockRows()
	_, _, code, ok := e.fenceAround(first, last)
	if !ok || code {
		return ok
	}
	images, text := false, false
	for i := first; i <= last; i++ {
		if e.doc.image(i) {
			images = true
		} else if !e.blank(i) {
			text = true
		}
	}
	return !images || text && kind != CodeBlock
}

// SetBlock gives every line the selection touches, or the caret's line,
// the block style kind as one undoable edit with source "block". Only the
// line prefixes change: a heading's #s, a quote's >, a list marker with
// its task box. Lists keep each line's indent and number 1., 2., 3. on
// from an ordered item right above; the other kinds drop it. Blank lines
// of a selection over several lines stay blank, and pictures stay as they
// are.
//
// Applying a heading of the same level, a quote or a code block to lines
// that all have it makes them paragraphs again, as Incipit does. A list
// style the lines all have already, and Paragraph on paragraphs, change
// nothing. CodeBlock puts ``` fences around the lines without their
// prefixes. Inside a fenced block the whole block is the unit: Paragraph
// or CodeBlock removes its fences and keeps its lines as written; another
// kind removes them and gives each line that kind.
//
// The selection keeps covering the same text. It reports whether the
// text changed, and false in a read-only editor.
func (e *Editor) SetBlock(kind Kind, level int) bool {
	if !e.CanSetBlock(kind, level) {
		return false
	}
	if kind != Heading {
		level = 0
	}
	first, last := e.blockRows()
	open, close, code, _ := e.fenceAround(first, last)
	if code {
		return e.unwrapFence(open, close, kind, level)
	}
	if k, l, ok := e.Block(); ok && k == kind && (kind != Heading || l == level) {
		switch kind {
		case Heading, Quote:
			kind, level = Paragraph, 0
		case Paragraph, Bullet, Ordered:
			return false
		}
	}
	if kind == CodeBlock {
		return e.wrapFence(first, last)
	}
	var out []rowText
	counter := e.orderedStart(first)
	for i := first; i <= last; i++ {
		body := e.doc.lines[i].body()
		if first < last && e.blank(i) || e.doc.image(i) {
			out = append(out, rowText{i, body})
			continue
		}
		indent, content := e.blockParts(i)
		if k, l := e.blockOf(i); k == kind && l == level {
			if p := e.doc.parsed[i]; p.kind == Ordered {
				counter.saw(len(indent), p.number)
			}
			out = append(out, rowText{i, body})
			continue
		}
		out = append(out, rowText{i, prefixed(kind, level, indent, content, &counter)})
	}
	if kind == Ordered {
		last, out = e.renumberAfter(last, out, counter)
	}
	return e.rewriteRows(first, last, out, "block")
}

func blockKind(kind Kind, level int) bool {
	switch kind {
	case Heading:
		return level >= 1 && level <= 6
	case Paragraph, Quote, Bullet, Ordered, CodeBlock:
		return true
	}
	return false
}

// blockRows are the rows the selection touches. A selection ending at the
// start of a line does not touch it.
func (e *Editor) blockRows() (int, int) {
	a, b := e.sel.Bounds()
	first, _ := e.doc.locate(a)
	last, col := e.doc.locate(b)
	if last > first && col == 0 {
		last--
	}
	return first, last
}

func (e *Editor) blank(i int) bool { return strings.TrimSpace(e.doc.lines[i].body()) == "" }

// code reports whether row i belongs to a fenced block, fences included.
func (e *Editor) code(i int) bool {
	p := e.doc.parsed[i]
	return p.inFence || p.outFence
}

// fenceAround finds the fenced block holding rows first to last: its
// opening fence and its closing one, or -1 when it runs to the end. code
// is false when no row is in one; ok is false when only some are, or
// when they are in different blocks.
func (e *Editor) fenceAround(first, last int) (open, close int, code, ok bool) {
	in := 0
	for i := first; i <= last; i++ {
		if e.code(i) {
			in++
		}
	}
	if in == 0 {
		return 0, 0, false, true
	}
	if in != last-first+1 {
		return 0, 0, false, false
	}
	open = first
	for !(e.doc.parsed[open].kind == Fence && !e.doc.parsed[open].inFence) {
		open--
	}
	close = open + 1
	for close < e.LineCount() && e.doc.parsed[close].inFence && e.doc.parsed[close].kind != Fence {
		close++
	}
	if close == e.LineCount() {
		close = -1
	}
	if close >= 0 && last > close {
		return 0, 0, false, false
	}
	return open, close, true, true
}

// blockOf is the style Block reports for row i.
func (e *Editor) blockOf(i int) (Kind, int) {
	p := e.doc.parsed[i]
	switch p.kind {
	case Heading:
		return Heading, p.level
	case Task:
		return Bullet, 0
	}
	return p.kind, 0
}

// blockParts splits row i into the indent a list keeps and the text after
// its block prefix.
func (e *Editor) blockParts(i int) (indent, content string) {
	body := e.doc.lines[i].body()
	p := e.doc.parsed[i]
	if p.prefix > 0 {
		return body[:p.indent], body[p.prefix:]
	}
	return body[:p.indent], body[p.indent:]
}

// numbers hands out the numbers of new ordered items, one count per
// indent, each going on from the item before it.
type numbers map[int]int

func (n numbers) saw(indent, number int) {
	for k := range n {
		if k > indent {
			delete(n, k)
		}
	}
	n[indent] = number + 1
}

func (n numbers) next(indent int) int {
	v := max(1, n[indent])
	n.saw(indent, v)
	return v
}

// orderedStart counts on from an ordered item right above row first.
func (e *Editor) orderedStart(first int) numbers {
	n := numbers{}
	if first > 0 {
		if p := e.doc.parsed[first-1]; p.kind == Ordered {
			n.saw(p.indent, p.number)
		}
	}
	return n
}

func prefixed(kind Kind, level int, indent, content string, n *numbers) string {
	switch kind {
	case Heading:
		return strings.Repeat("#", level) + " " + content
	case Quote:
		return "> " + content
	case Bullet:
		return indent + "- " + content
	case Ordered:
		return indent + strconv.Itoa(n.next(len(indent))) + ". " + content
	}
	return content
}

// renumberAfter goes on numbering the ordered items after row last that
// continue the list the new items end, when Rules.Renumber is on, and
// returns the rows the rewrite now covers.
func (e *Editor) renumberAfter(last int, out []rowText, n numbers) (int, []rowText) {
	if !e.Rules.Renumber || len(n) == 0 || strings.TrimSpace(out[len(out)-1].body) == "" {
		return last, out
	}
	// Deeper counts go as a shallower item is numbered: the deepest left
	// is the last item's.
	indent := 0
	for k := range n {
		indent = max(indent, k)
	}
	end := last
	for i := last + 1; i < e.LineCount(); i++ {
		q := e.doc.parsed[i]
		if e.code(i) || !listItem(q) || q.indent < indent {
			break
		}
		if q.indent > indent {
			continue
		}
		if q.kind != Ordered {
			break
		}
		want := n.next(indent)
		if want == q.number {
			break
		}
		body := e.doc.lines[i].body()
		digits := len(body[q.indent:]) - len(strings.TrimLeft(body[q.indent:], "0123456789"))
		for j := end + 1; j < i; j++ {
			out = append(out, rowText{j, e.doc.lines[j].body()})
		}
		out = append(out, rowText{i, body[:q.indent] + strconv.Itoa(want) + body[q.indent+digits:]})
		end = i
	}
	return end, out
}

// wrapFence puts rows first to last between ``` fences, without their
// block prefixes.
func (e *Editor) wrapFence(first, last int) bool {
	out := []rowText{{-1, fence}}
	for i := first; i <= last; i++ {
		body := e.doc.lines[i].body()
		if p := e.doc.parsed[i]; p.prefix > 0 {
			body = body[p.prefix:]
		}
		out = append(out, rowText{i, body})
	}
	out = append(out, rowText{-1, fence})
	return e.rewriteRows(first, last, out, "block")
}

// unwrapFence removes the fences of the block from open to close (-1: it
// is not closed) and gives its lines kind, keeping them as written for
// Paragraph and CodeBlock.
func (e *Editor) unwrapFence(open, close int, kind Kind, level int) bool {
	end := close
	if end < 0 {
		end = e.LineCount() - 1
	}
	inner := end - open - 1
	if close < 0 {
		inner = end - open
	}
	n := numbers{}
	var out []rowText
	for i := open + 1; i <= open+inner; i++ {
		body := e.doc.lines[i].body()
		if kind != Paragraph && kind != CodeBlock && !(inner > 1 && e.blank(i)) {
			body = prefixed(kind, level, "", strings.TrimLeft(body, " \t"), &n)
		}
		out = append(out, rowText{i, body})
	}
	if len(out) == 0 {
		out = append(out, rowText{-1, prefixed(kind, level, "", "", &n)})
	}
	return e.rewriteRows(open, end, out, "block")
}

// rowText is a line of a rewrite: row's text replaced by body, or a new
// line where row is -1. Rows left out are removed.
type rowText struct {
	row  int
	body string
}

// rewriteRows replaces rows first to last with out as one step. The
// selection keeps its place in the text of each row kept; on a removed
// row it moves to the next row kept, or to the end of the one before.
func (e *Editor) rewriteRows(first, last int, out []rowText, source string) bool {
	start := e.doc.start(first)
	end := e.doc.start(last) + len(e.doc.lines[last].body())
	eol := "\n"
	for i := max(0, first-1); i <= last; i++ {
		if ending := e.doc.lines[i].raw[len(e.doc.lines[i].body()):]; ending != "" {
			eol = ending
			break
		}
	}
	at := make(map[int]int, len(out)) // where each kept row starts in text
	var text strings.Builder
	for k, r := range out {
		if k > 0 {
			sep := eol
			if prev := out[k-1].row; prev >= 0 && prev != last {
				sep = e.doc.lines[prev].raw[len(e.doc.lines[prev].body()):]
			}
			text.WriteString(sep)
		}
		if r.row >= 0 {
			at[r.row] = start + text.Len()
		}
		text.WriteString(r.body)
	}
	bodies := make(map[int]string, len(out))
	for _, r := range out {
		if r.row >= 0 {
			bodies[r.row] = r.body
		}
	}
	old := [2]int{e.sel.Anchor, e.sel.Head}
	mapped := old
	for k, off := range old {
		switch {
		case off > end:
			mapped[k] = off + text.Len() - (end - start)
		case off >= start:
			i, col := e.doc.locate(off)
			if pos, ok := at[i]; ok {
				mapped[k] = pos + mapColumn(e.doc.lines[i].body(), bodies[i], col)
				continue
			}
			mapped[k] = start + text.Len()
			for j := i + 1; j <= last; j++ {
				if pos, ok := at[j]; ok {
					mapped[k] = pos
					break
				}
			}
		}
	}
	if text.String() == e.doc.slice(start, end) {
		return false
	}
	return e.replace(start, end, text.String(), source, Selection{mapped[0], mapped[1]}, nil)
}
