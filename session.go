package editor

import "slices"

// session tracks what the host needs around the text: which content the
// last save wrote, so Modified holds across undo and redo.
//
// Every distinct content gets a state number. An edit makes a new one;
// undo and redo return to the state they restore, so undoing back to the
// saved text reads as unmodified even though the version moved on.
type session struct {
	state, next, saved uint64
	versions           []versionState // recent versions, oldest first
	told               bool           // Modified as ModifiedChanged last told it
}

type versionState struct{ version, state uint64 }

// versionMemory bounds how far back Saved can confirm a version.
const versionMemory = 512

func (e *Editor) newState() uint64 { e.next++; return e.next }

// reached records that the current version shows content state s.
func (e *Editor) reached(s uint64) {
	e.state = s
	e.versions = append(e.versions, versionState{e.version, s})
	if len(e.versions) > versionMemory {
		e.versions = slices.Delete(e.versions, 0, len(e.versions)-versionMemory)
	}
}

// Modified reports whether the text differs from what the host last
// confirmed with Saved or gave to New or Load.
func (e *Editor) Modified() bool { return e.state != e.saved }

// tellModified sends ModifiedChanged when Modified has turned since it
// was last told, after the events of the change that turned it.
func (e *Editor) tellModified() {
	if m := e.Modified(); m != e.told {
		e.told = m
		e.emit(Event{Kind: ModifiedChanged, Modified: m})
	}
}

// Saved tells the editor the host wrote the text of version. A save that
// finishes after more typing confirms only what it wrote: the text stays
// modified. It reports false for a version it no longer remembers.
func (e *Editor) Saved(version uint64) bool {
	if version == 0 && len(e.versions) == 0 {
		e.saved = 0
		e.tellModified()
		return true
	}
	for i := len(e.versions) - 1; i >= 0; i-- {
		if e.versions[i].version == version {
			e.saved = e.versions[i].state
			e.tellModified()
			return true
		}
	}
	return false
}

// Load replaces the whole text with markdown from outside, as a file
// reloaded from disk. It clears the undo history, counts as saved, makes
// a later Saved of any earlier version report false, and sends one
// Changed with source "load". The selection keeps its offsets where they
// still fit. Read-only editors load too.
func (e *Editor) Load(markdown string) {
	old := e.Len()
	if len(e.places) > 0 {
		e.loadPlaces(e.Text(), markdown)
	}
	e.doc.draft = 0
	e.CancelProtection()
	e.closeStep()
	e.doc.install(0, len(e.doc.lines), e.doc.split(markdown))
	prev := e.sel
	for _, p := range []*int{&e.sel.Anchor, &e.sel.Head} {
		*p = min(*p, e.Len())
		for !e.doc.boundary(*p) {
			*p--
		}
	}
	e.undo, e.redo, e.fix = nil, nil, correction{}
	e.version++
	// A save of what was there before confirms nothing about this text:
	// its version is forgotten, so Saved reports false for it.
	e.versions = nil
	e.forgetLines()
	e.reached(e.newState())
	e.saved = e.state
	e.emit(Event{Kind: Changed, Source: "load", Start: 0, End: old, Insert: markdown})
	if prev != e.sel {
		e.emit(Event{Kind: SelectionChanged})
	}
	e.tellModified()
}

// SetFocused tells the editor its view gained or lost focus. A change
// sends FocusChanged, after any edit of the same input, and leaving ends
// the open undo step and any pending deletion.
func (e *Editor) SetFocused(focused bool) {
	if focused == e.focused {
		return
	}
	e.focused = focused
	if !focused {
		e.CancelProtection()
		e.closeStep()
	}
	e.emit(Event{Kind: FocusChanged, Focused: focused})
}

// Focused is the focus last given to SetFocused.
func (e *Editor) Focused() bool { return e.focused }

// Formats lists the inline formats around the selection, outermost first:
// those whose text holds the whole selection, or the caret, on one line.
// A toolbar shows these as on.
func (e *Editor) Formats() []Kind {
	a, b := e.sel.Bounds()
	i, x := e.doc.locate(a)
	j, y := e.doc.locate(b)
	if i != j {
		return nil
	}
	var out []Kind
	for _, s := range e.doc.parsed[i].spans {
		switch s.Kind {
		case Strong, Emphasis, InlineCode, Strike, Link:
			if x >= s.Content && y <= s.End {
				out = append(out, s.Kind)
			}
		}
	}
	return out
}
