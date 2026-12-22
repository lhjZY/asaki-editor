package editor

import (
	"slices"
	"time"
	"unicode/utf8"
)

// Consecutive typing or deletion, each edit within Rules.MergeWindow of
// the last, forms one undo step. A longer pause, a caret move, a different
// kind of edit, an automatic correction or a non-adjacent edit starts the
// next step.
const (
	DefaultMergeWindow = 750 * time.Millisecond
	MaxMergeWindow     = 5 * time.Second
	HistoryLimit       = 1000
)

// merges lists sources whose consecutive edits may share one undo step.
var merges = map[string]bool{"type": true, "backspace": true, "delete": true}

func (e *Editor) now() time.Time {
	if e.Clock != nil {
		return e.Clock()
	}
	return time.Now()
}

// record files a finished change. It either extends the open step or
// starts a new one, and trims the oldest steps past HistoryLimit.
func (e *Editor) record(c change, source string) {
	now := e.now()
	n := len(e.undo)
	if n > 0 && e.open == source && merges[source] && e.Rules.MergeWindow > 0 && now.Sub(e.lastEdit) <= e.Rules.MergeWindow &&
		c.raw == nil && e.undo[n-1].raw == nil && c.oldSel == e.undo[n-1].newSel && c.oldSel.Anchor == c.oldSel.Head {
		if m, ok := merge(e.undo[n-1], c); ok {
			e.undo[n-1] = m
			e.lastEdit = now
			return
		}
	}
	e.undo = append(e.undo, c)
	if len(e.undo) > HistoryLimit {
		e.undo = slices.Delete(e.undo, 0, len(e.undo)-HistoryLimit)
	}
	e.open, e.lastEdit = source, now
}

// merge combines b, applied right after a, when b only touches rows that
// a produced. Rows outside a's range would need their pre-a text.
func merge(a, b change) (change, bool) {
	off := b.first - a.first
	if off < 0 || off+len(b.before) > len(a.after) {
		return change{}, false
	}
	m := a
	m.after = slices.Concat(a.after[:off], b.after, a.after[off+len(b.before):])
	if off == 0 {
		m.prefix = min(a.prefix, b.prefix)
	}
	if off+len(b.before) == len(a.after) {
		m.suffix = min(a.suffix, b.suffix)
	}
	m.newSel, m.to = b.newSel, b.to
	return m, true
}

// closeStep ends the open undo step, so the next edit starts a new one.
func (e *Editor) closeStep() { e.open = "" }

// CanUndo, CanRedo and CanUndoCorrection let hosts enable menu items.
func (e *Editor) CanUndo() bool { return len(e.undo) > 0 }
func (e *Editor) CanRedo() bool { return len(e.redo) > 0 }
func (e *Editor) CanUndoCorrection() bool {
	return len(e.undo) > 0 && e.undo[len(e.undo)-1].raw != nil
}

// Correction returns the text an automatic correction changed in the
// current version, for brief visual feedback. ok is false once any later
// edit, undo or redo has run.
func (e *Editor) Correction() (start, end int, ok bool) {
	if e.fix.version != e.version || e.fix.version == 0 {
		return 0, 0, false
	}
	return e.fix.start, e.fix.end, true
}

type correction struct {
	start, end int
	version    uint64
}

// corrected locates the bytes where a correction differs from the typed
// text, trimmed to whole runes. Inserted spaces and replaced symbols both
// yield a nonempty range in the corrected text.
func corrected(at int, raw, text string) (int, int) {
	p := 0
	for p < len(raw) && p < len(text) && raw[p] == text[p] {
		p++
	}
	for p > 0 && !utf8.RuneStart(text[p]) {
		p--
	}
	s := 0
	for s < len(raw)-p && s < len(text)-p && raw[len(raw)-1-s] == text[len(text)-1-s] {
		s++
	}
	for s > 0 && !utf8.RuneStart(text[len(text)-s]) {
		s--
	}
	return at + p, at + len(text) - s
}
