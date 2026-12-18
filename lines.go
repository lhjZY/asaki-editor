package editor

// lineEdit records the lines one change replaced: old lines at first
// became now lines, counting those whose syntax a fence changed.
type lineEdit struct {
	version         uint64
	first, old, now int
}

// keptLineEdits bounds the log LinesSince reads; a view a few hundred
// changes behind lays out everything again.
const keptLineEdits = 256

type lineLog struct {
	edits []lineEdit
	// known is the earliest version LinesSince can start from.
	known uint64
}

func (e *Editor) lineEdit(first, old, now int) {
	// Full, the older half goes at once, so an edit seldom moves the log.
	if len(e.lineLog.edits) == keptLineEdits {
		half := keptLineEdits / 2
		e.lineLog.known = e.lineLog.edits[half-1].version
		e.lineLog.edits = append(e.lineLog.edits[:0], e.lineLog.edits[half:]...)
	}
	e.lineLog.edits = append(e.lineLog.edits, lineEdit{e.version, first, old, now})
}

// forgetLines marks every line changed, as Load does.
func (e *Editor) forgetLines() {
	e.lineLog.edits = e.lineLog.edits[:0]
	e.lineLog.known = e.version
}

// LinesSince tells which lines changed after version, for a view that
// lays out only those: lines [first, first+old) of the text at version
// are lines [first, first+now) of the text now, and every other line is
// as it was then, its ID, text and syntax. Lines after the range moved by
// now-old. ok is false when the editor cannot tell, as across a Load or
// a long run of changes; then any line may have changed.
func (e *Editor) LinesSince(version uint64) (first, old, now int, ok bool) {
	if version > e.version || version < e.lineLog.known {
		return 0, 0, 0, false
	}
	have := false
	for _, x := range e.lineLog.edits {
		if x.version <= version {
			continue
		}
		if !have {
			first, old, now, have = x.first, x.old, x.now, true
			continue
		}
		// Lines before both ranges kept their place; lines after both
		// moved by what each change added.
		start := min(first, x.first)
		end := max(first+now, x.first+x.old) // in the text before x
		old = end - (now - old) - start
		now = end + x.now - x.old - start
		first = start
	}
	return first, old, now, true
}
