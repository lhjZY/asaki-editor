// Package editor edits Markdown source without a window, renderer, or file system.
// An Editor belongs to one caller. Positions are UTF-8 byte offsets.
package editor

import (
	"slices"
	"strings"
	"time"
	"unicode/utf8"
	"weak"
)

// Selection retains direction. Bounds returns a half-open range.
type Selection struct{ Anchor, Head int }

func (s Selection) Bounds() (int, int) { return min(s.Anchor, s.Head), max(s.Anchor, s.Head) }

type EventKind string

const (
	Changed           EventKind = "changed"
	SelectionChanged  EventKind = "selection"
	SaveRequested     EventKind = "save"
	OpenLinkRequested EventKind = "openLink"
	FocusChanged      EventKind = "focus"
	// ModifiedChanged tells that Modified turned: an edit, undo or redo
	// away from or back to the saved text, a Saved receipt or a Load.
	ModifiedChanged EventKind = "modified"
	// FindChanged tells that a find began, went to a match or ended.
	FindChanged EventKind = "find"
)

// For Changed, replace [Start,End) in the previous revision with Insert.
// Each event carries the final selection of its version and the editor's
// Document, so a host with several editors knows which one spoke.
type Event struct {
	Kind        EventKind
	Document    string
	Version     uint64
	Selection   Selection
	Source      string
	Start, End  int
	Insert, URL string
	Focused     bool // for FocusChanged
	Modified    bool // for ModifiedChanged
	// Text is, for SaveRequested, the whole text of Version as the save
	// was asked for. A host writes it, not what Text() returns by the
	// time it gets to the event: the editor may have changed or loaded
	// another document since.
	Text string
}

type Editor struct {
	doc            document
	sel            Selection
	version        uint64
	events         []Event
	undo, redo     []change
	Rules          Rules
	protected      bool
	protectedRules Rules
	// Clock times undo grouping. Nil uses the wall clock.
	Clock func() time.Time
	// Segmenter splits a run of Han and kana characters into words for
	// double clicks and word movement. The pieces must join back into the
	// run. Nil takes each character as a word, as Unicode does.
	Segmenter func(run string) []string
	// Notify, when set, is called as each event is queued, however the
	// Editor changed: a view repaints from it. Hosts read the events.
	Notify   func()
	open     string // source of the undo step still accepting edits
	lastEdit time.Time
	fix      correction
	// Document is the host's name for the text, copied into every event.
	Document string
	// ReadOnly refuses every edit, undo and redo; selection, copying and
	// Load still work.
	ReadOnly bool
	focused  bool
	// armed is what the caret's next text takes, see formats.go; shaping
	// is that for the input being taken.
	armed   armed
	shaping *formatSet
	// climbed are the selections SelectScope and ExpandSelection grew the
	// present one from, for ShrinkSelection; see scopes.go.
	climbed climb
	session
	lineLog lineLog
	outline outline
	finder  finder
	// places are what hosts hold; a place let go of drops out.
	places []weak.Pointer[Place]
	loaded string // Document as the last event or place knew it
}

func New(markdown string) *Editor {
	e := &Editor{Rules: DefaultRules()}
	e.doc.install(0, 0, e.doc.split(markdown))
	return e
}

func (e *Editor) Text() string         { return e.doc.slice(0, e.Len()) }
func (e *Editor) Len() int             { return e.doc.start(len(e.doc.lines)) }
func (e *Editor) Version() uint64      { return e.version }
func (e *Editor) Selection() Selection { return e.sel }
func (e *Editor) Selected() string     { return e.doc.slice(e.sel.Bounds()) }
func (e *Editor) LineCount() int       { return len(e.doc.lines) }

// Select rejects offsets that would split a grapheme or CRLF.
func (e *Editor) Select(anchor, head int) bool {
	if !e.doc.boundary(anchor) || (head != anchor && !e.doc.boundary(head)) {
		return false
	}
	next := Selection{anchor, head}
	if next != e.sel {
		e.CancelProtection()
		e.closeStep()
		e.armed = armed{}
		e.climbed = climb{}
		e.sel = next
		e.settleDraft(false)
		e.emit(Event{Kind: SelectionChanged})
	}
	return true
}

func (e *Editor) Move(direction int, extend bool) {
	if direction == 0 {
		return
	}
	a, b := e.sel.Bounds()
	head := e.sel.Head
	if !extend && a != b {
		head = a
		if direction > 0 {
			head = b
		}
	} else {
		head = e.doc.step(head, direction)
	}
	anchor := head
	if extend {
		anchor = e.sel.Anchor
	}
	e.Select(anchor, head)
}

func (e *Editor) emit(ev Event) {
	ev.Document, ev.Version, ev.Selection = e.Document, e.version, e.sel
	e.loaded = e.Document
	e.events = append(e.events, ev)
	if e.Notify != nil {
		e.Notify()
	}
}

// Drain returns queued events once. Hosts should drain after each input batch.
func (e *Editor) Drain() []Event { out := e.events; e.events = nil; return out }
func (e *Editor) RequestSave()   { e.emit(Event{Kind: SaveRequested, Text: e.Text()}) }

// A change keeps only the affected lines, not a full-document snapshot.
// raw is the intermediate state before an automatic correction.
type change struct {
	first          int
	prefix, suffix int // bytes outside the edit on the first and last row
	before, after  []line
	oldSel, newSel Selection
	raw            []line
	rawSel         Selection
	fixStart       int // corrected bytes in the final text, when raw is set
	fixEnd         int
	from, to       uint64 // content states before and after (session)
}

// Replace inserts literal text over the selection. Use Type for typing rules.
func (e *Editor) Replace(text string) bool {
	a, b := e.sel.Bounds()
	return e.replace(a, b, text, "replace", Selection{a + len(text), a + len(text)}, nil)
}

// typedText is what the user typed before automatic correction, with the
// caret it would have left.
type typedText struct {
	text  string
	caret int
}

func (e *Editor) replace(a, b int, text, source string, sel Selection, raw *typedText) bool {
	if e.ReadOnly || !utf8.ValidString(text) {
		return false
	}
	d := &e.doc
	i, x := d.locate(a)
	j, y := d.locate(b)
	// A picture beside the edit keeps its line to itself.
	if lead, trail := e.apart(i, x, j, y, text); lead != "" || trail != "" {
		if text != "" {
			sel.Anchor += len(lead)
			sel.Head += len(lead)
		}
		text = lead + text + trail
		if raw != nil {
			raw = &typedText{lead + raw.text + trail, raw.caret + len(lead)}
		}
	}
	if d.slice(a, b) == text {
		e.Select(sel.Anchor, sel.Head)
		return false
	}
	old := slices.Clone(d.lines[i : j+1])
	makeRows := func(insert string) []line {
		tail := d.lines[j]
		body := tail.body()
		rows := d.split(d.lines[i].raw[:x] + insert + body[y:])
		rows[len(rows)-1].raw += tail.raw[len(body):]
		// Preserve the original line ID when inserting whole lines above it.
		keep := 0
		if x == 0 && i == j && strings.HasSuffix(insert, "\n") {
			keep = len(rows) - 1
		}
		rows[keep].id = old[0].id
		return rows
	}
	c := change{first: i, prefix: x, suffix: len(d.lines[j].raw) - y, before: old, after: makeRows(text), oldSel: e.sel, newSel: sel, from: e.state, to: e.newState()}
	if raw != nil && raw.text != text {
		c.raw = makeRows(raw.text)
		c.rawSel = Selection{raw.caret, raw.caret}
		c.fixStart, c.fixEnd = corrected(a, raw.text, text)
	}
	e.apply(c, source)
	c.newSel = e.sel
	if c.raw != nil {
		e.fix = correction{c.fixStart, c.fixEnd, e.version}
	}
	e.record(c, source)
	e.redo = nil
	return true
}

func (e *Editor) apply(c change, source string) {
	e.CancelProtection()
	e.armed = armed{}
	start := e.doc.start(c.first) + c.prefix
	end := e.doc.start(c.first+len(c.before)) - c.suffix
	newText := join(c.after)
	insert := newText[c.prefix : len(newText)-c.suffix]
	e.movePlaces(start, end, len(insert), c.first, len(c.before))
	reparsed := e.doc.install(c.first, len(c.before), c.after)
	prev := e.sel
	e.sel = c.newSel
	e.settleDraft(true)
	// Edits can combine formerly separate characters into one grapheme.
	for _, p := range []*int{&e.sel.Anchor, &e.sel.Head} {
		if !e.doc.boundary(*p) {
			*p = e.doc.step(*p, 1)
		}
	}
	e.version++
	now := max(len(c.after), reparsed-c.first)
	e.lineEdit(c.first, now-len(c.after)+len(c.before), now)
	e.reached(c.to)
	// Preserve the actual edit coordinates even when adjacent text repeats.
	e.emit(Event{Kind: Changed, Source: source, Start: start, End: end, Insert: insert})
	if prev != e.sel {
		e.emit(Event{Kind: SelectionChanged})
	}
	e.tellModified()
}

func join(rows []line) string {
	if len(rows) == 1 {
		return rows[0].raw
	}
	var b strings.Builder
	for _, l := range rows {
		b.WriteString(l.raw)
	}
	return b.String()
}

func (e *Editor) Undo() bool {
	if e.ReadOnly || len(e.undo) == 0 {
		return false
	}
	n := len(e.undo) - 1
	c := e.undo[n]
	e.undo = slices.Delete(e.undo, n, n+1)
	e.closeStep()
	e.apply(change{first: c.first, prefix: c.prefix, suffix: c.suffix, before: c.after, after: c.before, newSel: c.oldSel, to: c.from}, "undo")
	e.redo = append(e.redo, c)
	return true
}
func (e *Editor) Redo() bool {
	if e.ReadOnly || len(e.redo) == 0 {
		return false
	}
	n := len(e.redo) - 1
	c := e.redo[n]
	e.redo = slices.Delete(e.redo, n, n+1)
	e.closeStep()
	e.apply(c, "redo")
	if c.raw != nil && c.fixEnd > c.fixStart {
		e.fix = correction{c.fixStart, c.fixEnd, e.version}
	}
	e.undo = append(e.undo, c)
	return true
}

// UndoCorrection retains the typed text and removes only its automatic rewrite.
func (e *Editor) UndoCorrection() bool {
	if e.ReadOnly || len(e.undo) == 0 {
		return false
	}
	last := &e.undo[len(e.undo)-1]
	if last.raw == nil {
		return false
	}
	e.closeStep()
	typed := e.newState()
	fix := change{first: last.first, prefix: last.prefix, suffix: last.suffix, before: last.raw, after: last.after, oldSel: last.rawSel, newSel: last.newSel, from: typed, to: last.to}
	e.apply(change{first: last.first, prefix: last.prefix, suffix: last.suffix, before: last.after, after: last.raw, newSel: last.rawSel, to: typed}, "undoCorrection")
	last.after, last.newSel, last.raw, last.to = last.raw, e.sel, nil, typed
	e.redo = append(e.redo, fix)
	return true
}

// SelectWordAt selects the word or the run of spaces or punctuation at
// offset, as a double click does.
func (e *Editor) SelectWordAt(offset int) bool {
	if !e.doc.boundary(offset) {
		return false
	}
	a, b := e.WordAt(offset)
	return e.Select(a, b)
}
