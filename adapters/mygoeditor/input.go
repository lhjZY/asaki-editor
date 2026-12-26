package mygoeditor

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lhjZY/asaki-editor"
)

// The view is the element's text input client: the input method's edits
// go through the bridge, then the view passes events on and paints.

func (v *View) ReplaceText(r *ui.TextInputRange, text string) {
	v.acted()
	v.closeToolbar()
	v.Client.ReplaceText(r, text)
	v.follow = true
	v.changed()
}

func (v *View) SetMarkedText(r *ui.TextInputRange, text string, selected ui.TextInputRange) {
	v.acted()
	v.closeToolbar()
	v.Client.SetMarkedText(r, text, selected)
	v.changed()
}

func (v *View) UnmarkText() {
	v.Client.UnmarkText()
	v.changed()
}

// ReadOnly and NoInputMethod tell the system how the field takes text.
func (v *View) ReadOnly() bool      { return v.Engine.ReadOnly }
func (v *View) NoInputMethod() bool { return false }

// PointerCursor is a hand over links and task boxes, arrows over a
// picture's grip, a text cursor elsewhere.
func (v *View) PointerCursor(x, y float32) style.CursorShape {
	if v.resizing != nil || v.gripAt(x, y) != nil {
		return style.CursorResizeEW
	}
	if v.imageAt(x, y) != nil {
		return style.CursorDefault
	}
	if _, link, task := v.target(x, y); task || link >= 0 {
		return style.CursorPointer
	}
	return style.CursorText
}

// Command runs the Edit menu's commands, and reports whether one applies.
func (v *View) Command(name string, run bool) bool {
	if !run {
		switch name {
		case "copy":
			return v.Engine.Selected() != ""
		case "cut":
			return v.Engine.Selected() != "" && !v.Engine.ReadOnly
		case "selectAll":
			return true
		case "paste", "pasteAndMatchStyle", "undo", "redo", "undoCorrection":
			return !v.Engine.ReadOnly
		}
		return false
	}
	v.closeToolbar()
	ok := v.command(name)
	v.acted()
	v.follow = true
	v.changed()
	return ok
}

func (v *View) closeToolbar() { v.toolbarOpen, v.moreOpen = false, false }

// composing reports an input method composition, whose keys are its own.
func (v *View) composing() bool {
	_, ok := v.MarkedRange()
	return ok
}

func (v *View) scrollBy(ev ui.ScrollEvent) bool {
	if v.layout == nil {
		return false
	}
	v.now = v.ctx.Now()
	v.closeToolbar()
	if v.wheelAcross(ev) {
		v.syncOverlay()
		v.repaint()
		return true
	}
	v.stopGlide()
	v.manualScroll = true
	direct := ev.Precise || ev.Momentum || !v.effective.Scroll || v.mark.active
	if direct {
		v.goal = v.scroll + ev.DY
	} else {
		if (v.goal-v.scroll)*ev.DY < 0 {
			v.goal = v.scroll
		}
		v.goal += ev.DY
	}
	limit := max(0, v.layout.height+2*v.top-v.height)
	v.goal = max(0, min(v.goal, limit))
	// A page outside its range, as typewriter mode turned off leaves it,
	// eases back into it.
	if direct && v.scroll >= 0 && v.scroll <= limit {
		v.wheel.Step(v.goal, v.now, 0, false)
	}
	v.syncOverlay()
	v.repaint()
	return true
}

// hover follows the pointer over the view for the link preview and the
// code controls.
func (v *View) hover(x, y float32) {
	v.pointerAt, v.pointerIn = ui.Point{X: x, Y: y}, true
	v.syncOverlay()
	v.repaint()
}

func (v *View) pointer(ev ui.PointerEvent) {
	v.now = v.ctx.Now()
	if v.composing() {
		return
	}
	if v.pointerEvent(ev) {
		v.changed()
	}
}

func (v *View) pointerEvent(ev ui.PointerEvent) bool {
	e := v.Engine
	shift := ev.Mods&ui.Shift != 0
	if v.resizing != nil {
		switch ev.Kind {
		case ui.PointerMove:
			v.pointerAt = ui.Point{X: ev.X, Y: ev.Y}
			v.resizeTo(ev.X)
		case ui.PointerRelease, ui.PointerCancel:
			v.endResize(ev.Kind == ui.PointerRelease)
			return true
		}
		return false
	}
	switch ev.Kind {
	case ui.PointerPress, ui.PointerMove:
		// What the pointer does is a glance, as in Incipit: it moves no
		// view, and a glide under way from typing goes on as it was.
		if ev.Kind == ui.PointerPress && ev.Button == 0 {
			v.glanced = true
		}
		v.vertical = false
		if ev.Kind == ui.PointerPress {
			if ev.Button != 0 {
				return false // the context menu's, see OnMenuPress
			}
			v.closeToolbar()
			if v.specialClick {
				ev.Clicks = 1
				v.specialClick = false
			}
			v.taskPress, v.linkPress = 0, 0
			v.prepare(v.width, v.height)
			if row := v.gripAt(ev.X, ev.Y); row != nil {
				v.startResize(row, ev.X)
				return true
			}
			i, link, task := v.target(ev.X, ev.Y)
			if task {
				v.taskPress = v.layout.rows[i].line.ID
				return true
			}
			if link >= 0 && ev.Mods&ui.Cmd != 0 {
				v.linkPress = link + 1
				return true
			}
			v.dragHead = e.Selection().Head
			v.dragging = true
			v.acted()
			v.dragUnit = v.clickUnit(ev.Clicks)
			if shift {
				v.dragUnit = 0
			} else if row := v.imageAt(ev.X, ev.Y); row != nil {
				// A click selects the picture, and a drag goes on from it.
				v.dragUnit = unitObject
				v.dragPoint = ui.Point{X: ev.X, Y: ev.Y}
				v.dragOrigin = [2]int{row.line.Start, row.line.Start + len(row.line.Text)}
				e.Select(v.dragOrigin[0], v.dragOrigin[1])
				return true
			}
		} else if !v.dragging {
			return false
		}
		v.dragPoint = ui.Point{X: ev.X, Y: ev.Y}
		if ev.Kind == ui.PointerPress && v.dragUnit > 0 {
			if _, ok := v.hit(v.dragPoint); ok {
				a, b := v.unitAt(e.ByteOffset(v.under(v.dragPoint)))
				v.dragOrigin = [2]int{a, b}
				e.Select(a, b)
			}
		} else {
			v.dragTo(v.dragPoint, shift || ev.Kind == ui.PointerMove)
		}
	case ui.PointerRelease, ui.PointerCancel:
		canceled := ev.Kind == ui.PointerCancel
		if v.taskPress != 0 || v.linkPress != 0 {
			i, link, task := v.target(ev.X, ev.Y)
			if !canceled && task && v.taskPress == v.layout.rows[i].line.ID {
				if e.ToggleTask(i) {
					// Clicking a task while reading must not scroll back to a distant caret.
					v.lastVersion = e.Version()
				}
			}
			if !canceled && link >= 0 && v.linkPress == link+1 {
				e.RequestLink(link)
			}
			v.specialClick = true
			v.taskPress, v.linkPress = 0, 0
			v.changed()
			return false
		}
		if !v.dragging {
			return false
		}
		v.dragging = false
		v.acted()
		v.across = e.Selection().Anchor != e.Selection().Head
		v.toolbarOpen = !canceled && v.writing.toolbar && e.Selection().Anchor != e.Selection().Head && !v.imageSelected()
		v.toolbarAt = v.offer()
		v.changed()
		return false
	default:
		return false
	}
	return true
}

func (v *View) key(ev ui.KeyEvent) bool {
	if v.OnKey != nil && v.OnKey(ev) {
		return true
	}
	v.now = v.ctx.Now()
	if v.composing() {
		return false
	}
	if ev.Key == ui.KeyEscape && v.resizing != nil {
		v.endResize(false)
		v.changed()
		return true
	}
	if ev.Key == ui.KeyEscape && v.toolbarOpen {
		if v.moreOpen {
			v.moreOpen = false
		} else {
			v.toolbarOpen = false
		}
		v.changed()
		return true
	}
	v.closeToolbar()
	took := v.keyDown(ev)
	if took {
		v.acted()
		v.follow = true
	}
	v.changed()
	return took
}

func (v *View) keyDown(ev ui.KeyEvent) bool {
	e := v.Engine
	shift := ev.Mods&ui.Shift != 0
	if ev.Mods == ui.Cmd|ui.Alt|ui.Shift && (ev.Key == ui.KeyRight || ev.Key == ui.KeyLeft) {
		v.vertical = false
		if ev.Key == ui.KeyRight {
			e.ExpandSelection()
		} else {
			e.ShrinkSelection()
		}
		return true
	}
	if action, extend := textAction(ev.Mods, ev.Key); v.textAction(action, extend) {
		return true
	}
	v.vertical = false
	if kind, level, ok := blockKey(ev.Mods, ev.Key); ok {
		// The key is the editor's whenever the style can apply, even if
		// the lines have it already, so ⌥⌘0 never falls through to ⌘0.
		can := e.CanSetBlock(kind, level)
		e.SetBlock(kind, level)
		return can
	}
	if ev.Mods&ui.Cmd != 0 {
		switch ev.Key {
		case ui.KeyS:
			e.RequestSave()
			return true
		case ui.KeyEqual:
			return v.zoom(1)
		case ui.KeyMinus:
			return v.zoom(-1)
		case ui.Key0:
			return v.zoom(0)
		case ui.KeyM:
			if !shift {
				return false
			}
			v.options.Enabled = !v.options.Enabled
			v.settingsChanged()
			return true
		case ui.KeyG:
			if shift {
				return e.FindNext(-1)
			}
			return e.FindNext(1)
		case ui.KeyK:
			return v.editLink()
		case ui.KeyB:
			return e.Toggle(editor.Strong)
		case ui.KeyI:
			return e.Toggle(editor.Emphasis)
		case ui.KeyE:
			return e.Toggle(editor.InlineCode)
		case ui.KeyA:
			return v.command("selectAll")
		case ui.KeyC:
			return v.command("copy")
		case ui.KeyV:
			return v.command("paste")
		case ui.KeyX:
			return v.command("cut")
		case ui.KeyZ:
			if shift {
				return e.Redo()
			}
			return e.Undo()
		default:
			return false
		}
	}
	switch ev.Key {
	case ui.KeyTab:
		// Tab goes out of what the caret stands in before it moves the item,
		// and Shift+Tab back into what it just left.
		over := e.Leave
		if shift {
			over = e.Return
		}
		if e.IndentCode(shift) || over() || e.Nest(shift) {
			return true
		}
		// In a list Tab stays in the text even when the item cannot
		// move, as the first item cannot go in.
		switch e.LineHeader(e.RowAt(e.Selection().Head)).Kind {
		case editor.Bullet, editor.Ordered, editor.Task:
			return true
		}
		return false
	case ui.KeyEnter:
		e.Enter()
		return true
	}
	return false
}

// blockKey reads the block style keys, as Incipit and word processors
// have them: ⌥⌘0 for a paragraph, ⌥⌘1 to ⌥⌘3 for headings, ⇧⌘8 for a
// bulleted list and ⇧⌘7 for a numbered one; Ctrl for ⌘ outside macOS.
func blockKey(mods ui.Modifiers, key ui.Key) (editor.Kind, int, bool) {
	switch mods {
	case ui.Cmd | ui.Alt:
		switch key {
		case ui.Key0:
			return editor.Paragraph, 0, true
		case ui.Key1, ui.Key2, ui.Key3:
			return editor.Heading, int(key - ui.Key0), true
		}
	case ui.Cmd | ui.Shift:
		switch key {
		case ui.Key8:
			return editor.Bullet, 0, true
		case ui.Key7:
			return editor.Ordered, 0, true
		}
	}
	return "", 0, false
}

// zoom steps the text size as ⌘+, ⌘− and ⌘0 do.
func (v *View) zoom(step float32) bool {
	if v.typo.zoom(step) {
		v.settingsChanged()
	}
	return true
}

// settingsChanged tells the host of a setting the view changed itself.
func (v *View) settingsChanged() {
	if v.OnSettingsChange != nil {
		v.OnSettingsChange(v.Settings())
	}
}

func (v *View) command(name string) bool {
	e := v.Engine
	switch name {
	case "selectAll":
		e.SelectScope()
	case "copy", "cut":
		if e.Selected() == "" {
			return false
		}
		v.ctx.Clipboard().SetText(e.Selected())
		if name == "cut" {
			e.Replace("")
		}
	case "paste", "pasteAndMatchStyle":
		if name == "paste" && v.pasteImages() {
			return true
		}
		if s := v.ctx.Clipboard().Text(); s != "" {
			e.Paste(s)
		}
	case "undo":
		return e.Undo()
	case "redo":
		return e.Redo()
	case "undoCorrection":
		return e.UndoCorrection()
	default:
		return false
	}
	return true
}
