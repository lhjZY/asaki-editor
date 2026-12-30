package mygoeditor

import (
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lhjZY/asaki-editor"
)

// Drags extend by the unit of the click that began them: characters,
// words after a double click, sentences after a triple click, as in
// Incipit; with Rules.Words off, characters and lines.
const (
	unitChar = iota
	unitWord
	unitSentence
	unitLine
	unitObject // a picture: text by characters, pictures whole
)

// Pointer within edgeZone of the top or bottom scrolls the page while
// dragging, faster the further it goes, up to edgeSpeed.
const (
	edgeZone  = 32
	edgeRate  = 14   // px/s for each px into the zone or past the edge
	edgeSpeed = 1800 // px/s
)

// clickUnit is the unit of a press that is the clicks-th in a row.
func (v *View) clickUnit(clicks int) int {
	switch {
	case clicks <= 1, clicks == 2 && !v.Engine.Rules.Words:
		return unitChar
	case clicks == 2:
		return unitWord
	case !v.Engine.Rules.Words:
		return unitLine
	}
	return unitSentence
}

func (v *View) unitAt(off int) (int, int) {
	if v.dragUnit == unitSentence {
		return v.Engine.SentenceAt(off)
	}
	if v.dragUnit == unitLine {
		return v.Engine.LineAt(off)
	}
	if v.dragUnit == unitObject && v.Engine.LineHeader(v.Engine.RowAt(off)).Kind != editor.ImageLine {
		return off, off
	}
	return v.Engine.WordAt(off)
}

// dragTo extends the selection to the point. Word and sentence drags keep the
// whole unit first clicked and grow by whole units in either direction.
func (v *View) dragTo(p ui.Point, extend bool) {
	e := v.Engine
	at, ok := v.hit(p)
	if !ok {
		return
	}
	if v.dragUnit == unitWord || v.dragUnit == unitSentence {
		at = v.under(p)
	}
	off := e.ByteOffset(at)
	if v.dragUnit == unitChar {
		anchor := off
		if extend {
			anchor = e.Selection().Anchor
		}
		e.Select(anchor, off)
		return
	}
	a, b := v.unitAt(off)
	if a < v.dragOrigin[0] {
		e.Select(v.dragOrigin[1], a)
	} else {
		e.Select(v.dragOrigin[0], max(b, v.dragOrigin[1]))
	}
}

// edgeScroll runs once a frame while dragging. It scrolls when the pointer
// rests near or past the top or bottom, or past the side of a wide code
// block, and extends the selection to the text now under it. It reports whether another frame is needed.
func (v *View) edgeScroll(now time.Time) bool {
	if !v.dragging || v.layout == nil {
		v.edgeTick = time.Time{}
		return false
	}
	var over float32
	switch y := v.dragPoint.Y; {
	case y < edgeZone:
		over = y - edgeZone
	case y > v.height-edgeZone:
		over = y - (v.height - edgeZone)
	}
	limit := max(0, v.layout.height+2*v.top-v.height)
	if over < 0 && v.scroll <= 0 || over > 0 && v.scroll >= limit {
		over = 0
	}
	block, aside := v.edgeAcross()
	if over == 0 && block == nil {
		v.edgeTick = time.Time{}
		return false
	}
	if !v.edgeTick.IsZero() {
		dt := min(float32(now.Sub(v.edgeTick).Seconds()), 0.05)
		if over != 0 {
			speed := max(-edgeSpeed, min(edgeSpeed, over*edgeRate))
			v.stopGlide()
			v.goal = max(0, min(limit, v.scroll+speed*dt))
			v.wheel.Step(v.goal, now, 0, false)
			v.scroll = v.goal
			v.manualScroll = true
		}
		if block != nil {
			v.dragAcross(block, aside, dt)
		}
		v.dragTo(v.dragPoint, true)
	}
	v.edgeTick = now
	return true
}

// secondaryClick places the caret under a right click that falls outside
// the selection. A click inside keeps the selection for Copy and Cut.
func (v *View) secondaryClick(x, y float32) {
	v.closeToolbar()
	at, ok := v.hit(ui.Point{X: x, Y: y})
	if !ok {
		return
	}
	r := v.Selection().Range
	if r.Start != r.End && at >= r.Start && at <= r.End {
		return
	}
	v.glanced = true
	if row := v.imageAt(x, y); row != nil {
		v.Engine.Select(row.line.Start, row.line.Start+len(row.line.Text))
		return
	}
	off := v.Engine.ByteOffset(at)
	v.Engine.Select(off, off)
}

// contextMenu lists editing commands and the toolbar's formats. Items that
// cannot apply are disabled rather than hidden, so the menu keeps its shape.
func (v *View) contextMenu(m *ui.Menu) {
	e := v.Engine
	// The menu acts on the text and selection it was opened on, or not at
	// all: the host may load another document while it shows.
	at := v.offer()
	run := func(fn func()) func() {
		return func() {
			if !v.holds(at) {
				return
			}
			fn()
			v.follow = true
			v.changed()
		}
	}
	selected := e.Selected() != ""
	m.Item(say("cut")).Shortcut(ui.Cmd, ui.KeyX).Disabled(!selected || e.ReadOnly).OnClick(run(func() { v.command("cut") }))
	m.Item(say("copyMenu")).Shortcut(ui.Cmd, ui.KeyC).Disabled(!selected).OnClick(run(func() { v.command("copy") }))
	m.Item(say("paste")).Shortcut(ui.Cmd, ui.KeyV).Disabled(e.ReadOnly).OnClick(run(func() { v.command("paste") }))
	m.Separator()
	for _, f := range []struct {
		name string
		kind editor.Kind
		key  ui.Key
	}{{"bold", editor.Strong, ui.KeyB}, {"italic", editor.Emphasis, ui.KeyI}, {"strikethrough", editor.Strike, 0}, {"inlineCode", editor.InlineCode, ui.KeyE}} {
		item := m.Item(say(f.name)).Disabled(!e.CanToggle(f.kind)).OnClick(run(func() { e.Toggle(f.kind) }))
		if f.key != 0 {
			item.Shortcut(ui.Cmd, f.key)
		}
	}
	_, linkable := e.LinkDraft()
	m.Item(say("linkMenu")).Shortcut(ui.Cmd, ui.KeyK).Disabled(!linkable).OnClick(run(func() { v.editLink() }))
	m.Separator()
	m.Item(say("selectAll")).Shortcut(ui.Cmd, ui.KeyA).OnClick(run(func() { v.Engine.Select(0, v.Engine.Len()) }))
}
