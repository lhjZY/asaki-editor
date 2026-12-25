package editor

import (
	"strconv"
	"strings"
)

// Enter continues a list or quote. All following number changes belong
// to the same transaction as the inserted newline.
func (e *Editor) Enter() bool {
	a, b := e.sel.Bounds()
	i, x := e.doc.locate(a)
	l := e.Line(i)
	if l.Kind == ImageLine && x == 0 && b == a+len(l.Text) {
		// A selected picture stays, and a line opens below it.
		a, x = b, len(l.Text)
	}
	ending := l.Ending
	if ending == "" {
		ending = "\n"
		if i > 0 && strings.HasSuffix(e.doc.lines[i-1].raw, "\r\n") {
			ending = "\r\n"
		}
	}
	p := e.doc.parsed[i]
	if a == b && e.leavesCode(i) {
		// As Incipit does: code keeps one empty line at its end, and Enter
		// on a second goes on below the block, taking both.
		closing := e.Line(i + 1)
		from := e.doc.start(i - 1)
		text := closing.Text + ending
		pos := from + len(text)
		return e.replace(from, closing.Start+len(closing.Text), text, "enter", Selection{pos, pos}, nil)
	}
	insert := ending
	var tail string
	if a == b && x >= p.prefix {
		if p.prefix > 0 && strings.TrimSpace(l.Text[p.prefix:]) == "" {
			// An empty nested item steps out one level; a top-level one,
			// or an empty quote line, ends the list or quote.
			if listItem(p) && p.indent > 0 && a == b && e.Nest(true) {
				return true
			}
			start := l.Start + p.indent
			return e.replace(start, l.Start+len(l.Text), "", "enter", Selection{start, start}, nil)
		}
		switch p.kind {
		case Quote, Bullet:
			insert += l.Text[:p.prefix]
		case Task:
			insert += l.Text[:p.indent+1] + " [ ] "
		case Ordered:
			digits := strings.TrimLeft(l.Text[p.indent:p.prefix], "0123456789")
			insert += l.Text[:p.indent] + strconv.Itoa(p.number+1) + digits
			if e.Rules.Renumber {
				number := p.number + 2
				var updated strings.Builder
				for j := i + 1; j < e.LineCount(); j++ {
					other := e.doc.parsed[j]
					if other.indent < p.indent || other.inFence || other.outFence {
						break
					}
					if other.indent > p.indent {
						continue
					}
					if other.kind != Ordered {
						break
					}
					pos := e.doc.start(j) + other.indent
					old := e.doc.lines[j].raw[other.indent:]
					width := len(old) - len(strings.TrimLeft(old, "0123456789"))
					if old[width] != digits[0] {
						break
					}
					updated.WriteString(e.doc.slice(b, pos))
					updated.WriteString(strconv.Itoa(number))
					number++
					b = pos + width
				}
				tail = updated.String()
			}
		case CodeBlock:
			// As Incipit does: keep the line's indent, one level more after
			// an opening bracket, and a bracket closed right after the caret
			// goes to a line of its own at the old indent.
			indent := l.Text[:min(p.indent, x)]
			insert += indent
			if before := strings.TrimRight(l.Text[:x], " \t"); before != "" && a == b {
				if closer, ok := closers[before[len(before)-1]]; ok {
					insert += codeIndent
					if x < len(l.Text) && l.Text[x] == closer {
						tail = ending + indent
					}
				}
			}
		case Fence:
			if p.outFence && x == len(l.Text) {
				found := false
				for _, q := range e.doc.parsed[i+1:] {
					if q.kind == Fence {
						found = true
						break
					}
				}
				if !found {
					tail = ending + fence
				}
			}
		}
	}
	pos := a + len(insert)
	return e.replace(a, b, insert+tail, "enter", Selection{pos, pos}, nil)
}

// leavesCode reports that row i is the second of the empty lines that end
// a closed code block's code.
func (e *Editor) leavesCode(i int) bool {
	rows := e.doc.parsed
	if i < 2 || i+1 >= len(rows) || rows[i+1].kind != Fence {
		return false
	}
	for j := i - 2; j <= i; j++ {
		if rows[j].kind != CodeBlock || j > i-2 && strings.TrimSpace(e.doc.lines[j].body()) != "" {
			return false
		}
	}
	return true
}

var closers = map[byte]byte{'{': '}', '(': ')', '[': ']'}

const codeIndent = "    "

// SetCodeLanguage names the language of the code block that opens at row,
// in its fence's info string; "" removes it, for detection. The rest of
// the info string stays.
func (e *Editor) SetCodeLanguage(open int, language string) bool {
	if open < 0 || open >= e.LineCount() || strings.ContainsAny(language, " \t`\r\n") {
		return false
	}
	p := e.doc.parsed[open]
	if p.kind != Fence || !p.outFence {
		return false
	}
	body := e.doc.lines[open].body()
	at := strings.Index(body, fence) + len(fence)
	info := body[at:]
	rest := strings.TrimLeft(info, " \t")
	rest = strings.TrimLeft(rest[len(p.language):], " \t")
	text := language
	if rest != "" {
		if text != "" {
			text += " "
		}
		text += rest
	}
	if text == info {
		return true
	}
	return e.rewriteLines(open, open, []string{body[:at] + text}, "language")
}

// CodeBody returns only the source between fences, including its original
// line endings. The opening row is checked again when the command runs.
func (e *Editor) CodeBody(open int) (string, bool) {
	if open < 0 || open >= e.LineCount() {
		return "", false
	}
	p := e.doc.parsed[open]
	if p.kind != Fence || !p.outFence {
		return "", false
	}
	end := open + 1
	for end < e.LineCount() && e.doc.parsed[end].kind == CodeBlock {
		end++
	}
	return e.doc.slice(e.doc.start(open+1), e.doc.start(end)), true
}

// IndentCode changes only code body lines. A selection ending at column
// zero leaves that final row alone. A single undo restores the full range.
func (e *Editor) IndentCode(outdent bool) bool {
	const indent = "    "
	a, b := e.sel.Bounds()
	first, _ := e.doc.locate(a)
	last, col := e.doc.locate(b)
	if last > first && col == 0 {
		last--
	}
	for _, p := range e.doc.parsed[first : last+1] {
		if p.kind != CodeBlock {
			return false
		}
	}
	if a == b && !outdent {
		pos := a + len(indent)
		return e.replace(a, b, indent, "indent", Selection{pos, pos}, nil)
	}
	start := e.doc.start(first)
	end := e.doc.start(last) + len(e.doc.lines[last].body())
	sel := e.sel
	var text strings.Builder
	for i := first; i <= last; i++ {
		body := e.doc.lines[i].body()
		add, remove := indent, 0
		if outdent {
			add = ""
			if strings.HasPrefix(body, "\t") {
				remove = 1
			} else {
				remove = min(len(indent), len(body)-len(strings.TrimLeft(body, " ")))
			}
		}
		pos := start + text.Len()
		for _, offset := range []*int{&sel.Anchor, &sel.Head} {
			if *offset >= pos {
				*offset += len(add) - min(remove, *offset-pos)
			}
		}
		text.WriteString(add)
		text.WriteString(body[remove:])
		if i != last {
			text.WriteString(e.doc.lines[i].raw[len(body):])
		}
	}
	if text.String() == e.doc.slice(start, end) {
		return true
	}
	return e.replace(start, end, text.String(), "indent", sel, nil)
}
