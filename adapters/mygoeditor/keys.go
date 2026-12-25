package mygoeditor

import (
	"runtime"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/lhjZY/asaki-editor"
)

// macOS picks the key bindings of its text fields.
var macOS = runtime.GOOS == "darwin"

// action is a standard caret or deletion key's meaning.
type action int

const (
	noAction action = iota
	moveLeft
	moveRight
	moveWordLeft
	moveWordRight
	moveUp
	moveDown
	movePageUp
	movePageDown
	moveLineStart
	moveLineEnd
	moveParagraphStart
	moveParagraphEnd
	moveParagraphUp
	moveParagraphDown
	moveDocStart
	moveDocEnd
	deleteBackward
	deleteForward
	deleteWordBackward
	deleteWordForward
	deleteLineStart
	deleteLineEnd
	deleteParagraphEnd
)

// textAction reads a key as the platform's text fields do: ⌥ moves by
// words and paragraphs and ⌘ to line and document edges on macOS, with
// Emacs's Ctrl keys; Ctrl moves by words and paragraphs elsewhere, and Home
// and End go to the line's edges on both. Shift extends a move.
func textAction(mods ui.Modifiers, key ui.Key) (action, bool) {
	extend := mods&ui.Shift != 0
	if !macOS && mods == ui.Ctrl|ui.Shift && (key == ui.KeyBackspace || key == ui.KeyDelete) {
		if key == ui.KeyBackspace {
			return deleteLineStart, false
		}
		return deleteLineEnd, false
	}
	mods &^= ui.Shift
	if macOS {
		return macAction(mods, key), extend
	}
	switch mods {
	case 0:
		switch key {
		case ui.KeyLeft:
			return moveLeft, extend
		case ui.KeyRight:
			return moveRight, extend
		case ui.KeyUp:
			return moveUp, extend
		case ui.KeyDown:
			return moveDown, extend
		case ui.KeyHome:
			return moveLineStart, extend
		case ui.KeyEnd:
			return moveLineEnd, extend
		case ui.KeyPageUp:
			return movePageUp, extend
		case ui.KeyPageDown:
			return movePageDown, extend
		case ui.KeyBackspace:
			return deleteBackward, false
		case ui.KeyDelete:
			return deleteForward, false
		}
	case ui.Ctrl:
		switch key {
		case ui.KeyLeft:
			return moveWordLeft, extend
		case ui.KeyRight:
			return moveWordRight, extend
		case ui.KeyUp:
			return moveParagraphUp, extend
		case ui.KeyDown:
			return moveParagraphDown, extend
		case ui.KeyHome:
			return moveDocStart, extend
		case ui.KeyEnd:
			return moveDocEnd, extend
		case ui.KeyBackspace:
			return deleteWordBackward, false
		case ui.KeyDelete:
			return deleteWordForward, false
		}
	}
	return noAction, false
}

func macAction(mods ui.Modifiers, key ui.Key) action {
	switch mods {
	case 0:
		switch key {
		case ui.KeyLeft:
			return moveLeft
		case ui.KeyRight:
			return moveRight
		case ui.KeyUp:
			return moveUp
		case ui.KeyDown:
			return moveDown
		case ui.KeyHome:
			return moveLineStart
		case ui.KeyEnd:
			return moveLineEnd
		case ui.KeyPageUp:
			return movePageUp
		case ui.KeyPageDown:
			return movePageDown
		case ui.KeyBackspace:
			return deleteBackward
		case ui.KeyDelete:
			return deleteForward
		}
	case ui.Alt:
		switch key {
		case ui.KeyLeft:
			return moveWordLeft
		case ui.KeyRight:
			return moveWordRight
		case ui.KeyUp:
			return moveParagraphUp
		case ui.KeyDown:
			return moveParagraphDown
		case ui.KeyBackspace:
			return deleteWordBackward
		case ui.KeyDelete:
			return deleteWordForward
		case ui.KeyPageUp:
			return movePageUp
		case ui.KeyPageDown:
			return movePageDown
		}
	case ui.Super:
		switch key {
		case ui.KeyLeft:
			return moveLineStart
		case ui.KeyRight:
			return moveLineEnd
		case ui.KeyUp:
			return moveDocStart
		case ui.KeyDown:
			return moveDocEnd
		case ui.KeyBackspace:
			return deleteLineStart
		case ui.KeyDelete:
			return deleteLineEnd
		}
	case ui.Ctrl:
		switch key {
		case ui.KeyA:
			return moveParagraphStart
		case ui.KeyE:
			return moveParagraphEnd
		case ui.KeyB:
			return moveLeft
		case ui.KeyF:
			return moveRight
		case ui.KeyP:
			return moveUp
		case ui.KeyN:
			return moveDown
		case ui.KeyK:
			return deleteParagraphEnd
		case ui.KeyH:
			return deleteBackward
		case ui.KeyD:
			return deleteForward
		case ui.KeyHome:
			return moveDocStart
		case ui.KeyEnd:
			return moveDocEnd
		}
	}
	return noAction
}

// textAction runs the platform's standard caret and deletion keys:
// ⌥ and ⌘ arrows, Home, End, Page Up and Down, word and line deletion on
// macOS, and their Ctrl equivalents on Windows. It returns false for the
// actions the page handles elsewhere, such as Enter, copy and undo.
func (v *View) textAction(action action, extend bool) bool {
	e := v.Engine
	head := e.Selection().Head
	moveTo := func(at int) {
		anchor := at
		if extend {
			anchor = e.Selection().Anchor
		}
		e.Select(anchor, at)
	}
	if action != moveUp && action != moveDown && action != movePageUp && action != movePageDown {
		v.vertical = false
	}
	if !e.Rules.Words {
		switch action {
		case moveParagraphUp:
			action = moveLeft
		case moveParagraphDown:
			action = moveRight
		}
	}
	switch action {
	case moveLeft:
		e.Move(-1, extend)
	case moveRight:
		e.Move(1, extend)
	case moveWordLeft:
		e.MoveWord(-1, extend)
	case moveWordRight:
		e.MoveWord(1, extend)
	case moveUp, moveDown:
		v.moveVertically(action == moveDown, 0, extend)
	case movePageUp, movePageDown:
		travel := max(v.height-2*v.top, v.height/2)
		down := action == movePageDown
		v.moveVertically(down, travel, extend)
		if down {
			v.goal += travel
		} else {
			v.goal -= travel
		}
	case moveLineStart:
		moveTo(v.visualLineEdge(head, false))
	case moveLineEnd:
		moveTo(v.visualLineEdge(head, true))
	case moveParagraphStart, moveParagraphUp:
		at := v.sourceLineEdge(head, false)
		if at == head && action == moveParagraphUp && at > 0 {
			at = v.sourceLineEdge(at-1, false)
		}
		moveTo(at)
	case moveParagraphEnd, moveParagraphDown:
		at := v.sourceLineEdge(head, true)
		if at == head && action == moveParagraphDown && at < e.Len() {
			at = v.sourceLineEdge(e.WordStep(at, 1), true)
		}
		moveTo(at)
	case moveDocStart:
		moveTo(0)
	case moveDocEnd:
		moveTo(e.Len())
	case deleteBackward:
		e.Backspace()
	case deleteForward:
		e.Delete()
	case deleteWordBackward:
		e.Erase(e.WordStep(head, -1))
	case deleteWordForward:
		e.Erase(e.WordStep(head, 1))
	case deleteLineStart:
		at := v.visualLineEdge(head, false)
		if at == head {
			// At the start of a line it joins the line above, as macOS does.
			e.Backspace()
			break
		}
		e.Erase(at)
	case deleteLineEnd:
		e.Erase(v.visualLineEdge(head, true))
	case deleteParagraphEnd:
		at := v.sourceLineEdge(head, true)
		if at == head {
			e.Delete()
			break
		}
		e.Erase(at)
	default:
		return false
	}
	return true
}

// moveVertically keeps the x of the first ↑ or ↓ in a run, so passing a
// short line does not pull the caret left. extra adds a page of travel.
func (v *View) moveVertically(down bool, extra float32, extend bool) {
	e := v.Engine
	v.shape(v.width)
	at := v.visual(v.Selection().Caret())
	caret := v.layout.caret(at)
	if !v.vertical || v.goalHead != e.Selection().Head {
		v.goalX = caret.X + v.layout.rows[v.layout.rowAt(at)].across()
		v.vertical = true
	}
	defer func() { v.goalHead = e.Selection().Head }()
	y := caret.Y - 1 - extra
	if down {
		y = caret.Y + caret.H + 1 + extra
	}
	switch {
	case y < 0:
		e.Select(v.anchorFor(0, extend), 0)
		return
	case y >= v.layout.height:
		e.Select(v.anchorFor(e.Len(), extend), e.Len())
		return
	}
	x := v.goalX - v.layout.rows[v.layout.rowUnder(y)].across()
	at = e.ByteOffset(v.logical(v.layout.indexAt(ui.Point{X: x, Y: y})))
	// Within a picture's row the only step is to its other side.
	if l := e.LineHeader(e.RowAt(e.Selection().Head)); l.Kind == editor.ImageLine && at >= l.Start && at <= l.Start+len(l.Text) {
		at = l.Start
		if down {
			at += len(l.Text)
		}
	}
	e.Select(v.anchorFor(at, extend), at)
}

func (v *View) anchorFor(head int, extend bool) int {
	if extend {
		return v.Engine.Selection().Anchor
	}
	return head
}

// visualLineEdge finds where the wrapped line holding off begins or ends,
// as a byte offset. The page keeps no caret affinity, so the end of a line
// that wraps stops before its trailing space rather than at the next
// line's start, where the caret would be drawn.
func (v *View) visualLineEdge(off int, end bool) int {
	e := v.Engine
	v.shape(v.width)
	at := v.visual(e.UTF16Offset(off))
	row := v.layout.rows[v.layout.rowAt(at)]
	local := at - row.start
	lines := row.lines()
	for i, l := range lines {
		last := i == len(lines)-1
		start, stop := row.unit(l.start), row.unit(l.end)
		if local < start || local > stop || local == stop && !last && !end {
			continue
		}
		if !end {
			return e.ByteOffset(v.logical(row.start + start))
		}
		if last {
			return row.line.Start + len(row.line.Text)
		}
		edge := e.ByteOffset(v.logical(row.start + stop))
		if r, n := utf8.DecodeLastRuneInString(row.line.Text[:max(0, edge-row.line.Start)]); n > 0 && unicode.IsSpace(r) {
			edge -= n
		}
		return edge
	}
	return off
}

// sourceLineEdge returns the start or end of the Markdown line holding off.
func (v *View) sourceLineEdge(off int, end bool) int {
	v.shape(v.width)
	row := v.layout.rows[v.layout.rowAt(v.visual(v.Engine.UTF16Offset(off)))]
	if end {
		return row.line.Start + len(row.line.Text)
	}
	return row.line.Start
}
