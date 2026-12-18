package editor

import (
	"strconv"
	"strings"
)

func listItem(p syntax) bool {
	return p.kind == Bullet || p.kind == Ordered || p.kind == Task
}

// Nest moves the list items the selection touches one level in, under the
// item before them, or one level out, as Tab and Shift+Tab do. Each item
// takes the lines nested under it along. An ordered item that changes
// level takes the number after its new previous sibling, or 1; with
// Rules.Renumber the items after it on both levels follow. It reports
// false outside a list, and when the first item has no level to go to.
func (e *Editor) Nest(outdent bool) bool {
	a, b := e.sel.Bounds()
	first, _ := e.doc.locate(a)
	last, col := e.doc.locate(b)
	if last > first && col == 0 {
		last--
	}
	for i := first; i <= last; i++ {
		p := e.doc.parsed[i]
		if !listItem(p) && !(i > first && strings.TrimSpace(e.doc.lines[i].body()) == "") {
			return false
		}
	}
	top := e.doc.parsed[first]
	target, ok := e.nestTarget(first, outdent)
	if !ok {
		return false
	}
	delta := target - top.indent
	// The last item's own children move with it.
	end := last
	for end+1 < e.LineCount() {
		q := e.doc.parsed[end+1]
		if !listItem(q) || q.indent <= e.doc.parsed[last].indent {
			break
		}
		end++
	}
	moved := map[int]bool{}
	bodies := e.listBodies()
	for i := first; i <= end; i++ {
		if strings.TrimSpace(bodies[i]) == "" {
			continue
		}
		bodies[i] = shift(bodies[i], delta)
		if i <= last {
			moved[i] = true
		}
	}
	return e.rewriteList(bodies, moved, "nest")
}

// nestTarget is the indent the item at row moves to. In, it goes under
// the previous sibling, at that item's text; out, to its parent's indent.
func (e *Editor) nestTarget(row int, outdent bool) (int, bool) {
	p := e.doc.parsed[row]
	for i := row - 1; i >= 0; i-- {
		q := e.doc.parsed[i]
		if !listItem(q) {
			return 0, false
		}
		if outdent && q.indent < p.indent {
			return q.indent, true
		}
		if !outdent && q.indent == p.indent {
			body := e.doc.lines[i].body()
			return q.indent + len(listMarker.FindString(body[q.indent:])), true
		}
		if !outdent && q.indent < p.indent {
			return 0, false
		}
	}
	return 0, false
}

// shift indents body by delta spaces, or outdents it by as many, or by
// one tab when it is indented with tabs.
func shift(body string, delta int) string {
	if delta >= 0 {
		return strings.Repeat(" ", delta) + body
	}
	if strings.HasPrefix(body, "\t") {
		return body[1:]
	}
	n := 0
	for n < -delta && n < len(body) && body[n] == ' ' {
		n++
	}
	return body[n:]
}

func (e *Editor) listBodies() []string {
	bodies := make([]string, e.LineCount())
	for i := range bodies {
		bodies[i] = e.doc.lines[i].body()
	}
	return bodies
}

// rewriteList numbers the ordered items of the lists holding the moved
// rows, then writes the changed lines as one undo step.
func (e *Editor) rewriteList(bodies []string, moved map[int]bool, source string) bool {
	lo, hi := e.LineCount(), -1
	for i := range moved {
		lo, hi = min(lo, i), max(hi, i)
	}
	if hi < 0 {
		return false
	}
	for lo > 0 && listItem(parseLine(bodies[lo-1], false)) {
		lo--
	}
	for hi+1 < len(bodies) && listItem(parseLine(bodies[hi+1], false)) {
		hi++
	}
	number(bodies, lo, hi, moved, e.Rules.Renumber)
	return e.rewriteLines(lo, hi, bodies[lo:hi+1], source)
}

// number gives each moved ordered item the number after its previous
// sibling, or 1 when it starts a list; with renumber, the siblings after
// a changed item follow it.
func number(bodies []string, lo, hi int, moved map[int]bool, renumber bool) {
	type level struct {
		indent, next int
		delim        byte
		ordered      bool
		changed      bool
	}
	var stack []level
	for i := lo; i <= hi; i++ {
		p := parseLine(bodies[i], false)
		for len(stack) > 0 && stack[len(stack)-1].indent > p.indent {
			stack = stack[:len(stack)-1]
		}
		if moved[i] {
			// The levels around a moved item lose or gain an item.
			for k := range stack {
				stack[k].changed = true
			}
		}
		var prev *level
		if len(stack) > 0 && stack[len(stack)-1].indent == p.indent {
			prev = &stack[len(stack)-1]
		} else {
			stack = append(stack, level{indent: p.indent})
		}
		cur := &stack[len(stack)-1]
		if p.kind != Ordered {
			*cur = level{indent: p.indent}
			continue
		}
		body := bodies[i]
		digits := len(body[p.indent:]) - len(strings.TrimLeft(body[p.indent:], "0123456789"))
		delim := body[p.indent+digits]
		want := p.number
		sibling := prev != nil && prev.ordered && prev.delim == delim
		switch {
		case moved[i] && sibling:
			want = prev.next
		case moved[i]:
			want = 1
		case sibling && prev.changed && renumber:
			want = prev.next
		}
		if want != p.number {
			bodies[i] = body[:p.indent] + strconv.Itoa(want) + body[p.indent+digits:]
		}
		*cur = level{indent: p.indent, next: want + 1, delim: delim, ordered: true,
			changed: moved[i] || want != p.number || sibling && prev.changed}
	}
}

// rewriteLines replaces the bodies of rows first..last as one step. The
// selection keeps its place in each line's text.
func (e *Editor) rewriteLines(first, last int, bodies []string, source string) bool {
	start := e.doc.start(first)
	end := e.doc.start(last) + len(e.doc.lines[last].body())
	old := [2]int{e.sel.Anchor, e.sel.Head}
	mapped := old
	var text strings.Builder
	for i := first; i <= last; i++ {
		was, body := e.doc.lines[i].body(), bodies[i-first]
		from := e.doc.start(i)
		pos := start + text.Len()
		for k, off := range old {
			if off >= from && off <= from+len(was) {
				mapped[k] = pos + mapColumn(was, body, off-from)
			}
		}
		text.WriteString(body)
		if i != last {
			text.WriteString(e.doc.lines[i].raw[len(was):])
		}
	}
	for k, off := range old {
		if off > end {
			mapped[k] = off + text.Len() - (end - start)
		}
	}
	sel := Selection{mapped[0], mapped[1]}
	if text.String() == e.doc.slice(start, end) {
		return true
	}
	return e.replace(start, end, text.String(), source, sel, nil)
}

// mapColumn moves column x of old to the same text in body, which differs
// from old in one place.
func mapColumn(old, body string, x int) int {
	p := 0
	for p < len(old) && p < len(body) && old[p] == body[p] {
		p++
	}
	s := 0
	for s < len(old)-p && s < len(body)-p && old[len(old)-1-s] == body[len(body)-1-s] {
		s++
	}
	switch {
	case x <= p && x < len(old)-s:
		return x
	case x >= len(old)-s:
		return x + len(body) - len(old)
	}
	return len(body) - s
}
