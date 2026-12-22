package editor

// GuideCommand names what a key would do where a Guide stands.
type GuideCommand string

const (
	GuideLeave       GuideCommand = "leave"   // Leave, on Tab
	GuideReturn      GuideCommand = "return"  // Return, on Shift+Tab
	GuideNest        GuideCommand = "nest"    // Nest(false), on Tab
	GuideOutdent     GuideCommand = "outdent" // Nest(true), on Shift+Tab
	GuideSelectScope GuideCommand = "selectScope"
)

// Guide is a key hint: a command that would do something now, and where a
// view shows its key.
type Guide struct {
	Command GuideCommand
	// At is where the caret would go; for a list item, the edge its marker
	// stands at now (GuideNest) or would move out to (GuideOutdent).
	At int
	// Range is what GuideSelectScope would select.
	Range Selection
}

// Guides previews the keys whose effect depends on where the caret is. It
// changes nothing. A caret shows where Tab and Shift+Tab act, each key
// once, for the first command that would take it; a selection shows the
// wider scope SelectScope would take. Text that cannot be edited shows
// none.
func (e *Editor) Guides() []Guide {
	if e.ReadOnly {
		return nil
	}
	if e.sel.Anchor != e.sel.Head {
		if s, ok := e.wider(); ok {
			return []Guide{{Command: GuideSelectScope, At: s.Head, Range: s}}
		}
		return nil
	}
	var out []Guide
	row, _ := e.doc.locate(e.sel.Head)
	nest := func(command GuideCommand, outdent bool) {
		p := e.doc.parsed[row]
		if !listItem(p) {
			return
		}
		if target, ok := e.nestTarget(row, outdent); ok {
			out = append(out, Guide{Command: command, At: e.doc.start(row) + min(target, p.indent)})
		}
	}
	if at, ok := e.exit(); ok {
		out = append(out, Guide{Command: GuideLeave, At: at})
	} else {
		nest(GuideNest, false)
	}
	if at, ok := e.entry(); ok {
		out = append(out, Guide{Command: GuideReturn, At: at})
	} else {
		nest(GuideOutdent, true)
	}
	return out
}
