package mygoeditor

import (
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lhjZY/asaki-editor"
	"github.com/lhjZY/asaki-editor/motion"
	"github.com/lhjZY/asaki-editor/theme"
)

// A hidden delimiter collapses to one position. A click there belongs
// to the adjacent word, after its opening marker or before its closing one.
type gap struct {
	start, end int
	opening    bool
	before     int // total UTF-16 units hidden before this gap
}

type projection struct {
	gaps                      []gap
	head                      int
	version                   uint64
	mark                      preedit
	highlightCode, detectCode bool
	shapedTheme               theme.Theme
	moving                    bool
	typeset                   typography // what the layout was shaped with
	settings                  motion.Settings
	lastFrame                 time.Time
}

func (m *projection) visual(index int) int {
	i := sort.Search(len(m.gaps), func(i int) bool { return m.gaps[i].start >= index })
	if i == 0 {
		return index
	}
	g := m.gaps[i-1]
	return index - g.before - (min(index, g.end) - g.start)
}

func (m *projection) logical(index int) int {
	i := sort.Search(len(m.gaps), func(i int) bool {
		g := m.gaps[i]
		at := g.start - g.before
		return at >= index
	})
	// Adjacent closing and opening markers can share one visible edge.
	for i < len(m.gaps) && m.gaps[i].opening && m.gaps[i].start-m.gaps[i].before == index {
		i++
	}
	if i == 0 {
		return index
	}
	g := m.gaps[i-1]
	return index + g.before + g.end - g.start
}

type preedit struct {
	from, to int
	text     string
	active   bool
	// armed has the text show in formats of its own, those Toggle set for
	// what is typed at the caret, and not in the ones around it.
	armed   bool
	formats [4]editor.Kind
}

func (v *View) shape(width float32) {
	from, to, preview, composing := v.Preedit()
	mark := preedit{from: from, to: to, text: preview, active: composing}
	if composing {
		var kinds []editor.Kind
		kinds, mark.armed = v.Engine.Pending()
		copy(mark.formats[:], kinds)
	}
	head := v.Engine.Selection().Head
	if v.dragging {
		head = v.dragHead
	}
	fx := v.effective
	if composing || v.dragging {
		fx.Markers = false
		fx.Headings = false
	}
	version := v.Engine.Version()
	edited := version != v.version
	// The lines an edit changed, when the engine can tell them and nothing
	// else asks for every row: those rows alone are built again.
	first, old, now, known := 0, 0, 0, false
	if edited && v.layout != nil && !composing && !v.mark.active {
		first, old, now, known = v.Engine.LinesSince(v.version)
		known = known && first+old <= len(v.layout.rows) && len(v.layout.rows)-old+now == v.Engine.LineCount()
	}
	codeChanged := v.layout == nil || v.recode || v.highlightCode != v.writing.highlight || v.detectCode != v.writing.detect || v.highlighter.arrived()
	// An edit away from code leaves every block and its tokens as they
	// were.
	if edited && !codeChanged && (!known || v.touchesCode(first, old, now)) {
		codeChanged = true
	}
	if codeChanged {
		v.recode = false
		v.updateCode()
		v.highlightCode, v.detectCode = v.writing.highlight, v.writing.detect
	}
	// A theme is only paint: the rows keep their layouts, which hold no
	// colour, and take its inks. A fade draws a new theme every frame.
	themeChanged := v.shapedTheme != v.th
	v.shapedTheme = v.th
	// A font, size or leading change reshapes every row at once, without
	// the heading transition, so the column settles in a single frame.
	typeChanged := v.typeset != v.typo
	v.typeset = v.typo
	rebuild := edited || codeChanged || typeChanged || mark != v.mark
	splice := known && !codeChanged && !typeChanged && mark == v.mark
	// A line written by hand turned into a picture as the caret left it.
	drafted := v.draft != v.Engine.Draft()
	v.draft = v.Engine.Draft()
	if drafted {
		rebuild, splice = true, false
	}
	resize := v.width != width || typeChanged
	restale := len(v.pictures.stale) > 0
	if !rebuild && !themeChanged && !resize && !restale && v.head == head && v.settings == fx && (!v.moving || v.lastFrame.Equal(v.now)) {
		return
	}
	v.left = v.typo.margin(width, v.Embedded)
	v.top = v.topMargin()
	v.width = width
	wrap := max(1, width-2*v.left)
	if v.layout == nil {
		v.layout = &sheet{}
	}
	// The caret's line keeps its place on screen while lines above it
	// change height with no edit, as a line the caret left hides its
	// markers and wraps one row shorter (anchor), or an edit of the host's
	// puts a picture above. With the caret's line out of view, the first
	// line in view keeps its place instead. A picture being resized stays
	// under the hand, and what is below it moves.
	var anchor *paragraph
	var anchorTop float32
	if rows := v.layout.rows; (!rebuild && !themeChanged || drafted && !edited || v.steady) && !resize && !v.resettled && len(rows) > 0 {
		at := head
		if edited {
			at = v.head // the rows are still where the last layout had them
		} else if drafted {
			at = v.Engine.Selection().Head // the line just clicked, in a press too
		}
		i := sort.Search(len(rows), func(i int) bool { return rows[i].line.Start > at }) - 1
		anchor = rows[max(0, i)]
		if from, to := v.scroll-v.top, v.scroll-v.top+v.height; anchor.top+anchor.height < from || anchor.top > to {
			anchor = rows[min(len(rows)-1, sort.Search(len(rows), func(i int) bool { return rows[i].top+rows[i].height >= from }))]
		}
		anchorTop = anchor.top
	}
	v.steady = false
	if rebuild && splice {
		v.splice(first, old, now)
	} else if rebuild {
		oldRows := v.layout.rows
		var byID map[uint64]*paragraph
		if len(oldRows) != v.Engine.LineCount() || composing || v.mark.active {
			byID = make(map[uint64]*paragraph, len(oldRows))
			for _, row := range oldRows {
				byID[row.line.ID] = row
			}
		}
		rows := make([]*paragraph, 0, v.Engine.LineCount())
		rowOf := func(id uint64) *paragraph {
			if row := byID[id]; row != nil {
				return row
			}
			return &paragraph{}
		}
		push := func(row *paragraph, l editor.Line, reshape, provisional bool) {
			v.take(row, l, typeChanged, reshape)
			row.provisional = provisional
			rows = append(rows, row)
		}
		for i := 0; i < v.Engine.LineCount(); i++ {
			l := v.Engine.LineHeader(i)
			var row *paragraph
			if byID != nil {
				row = byID[l.ID]
			} else if oldRows[i].line.ID == l.ID {
				row = oldRows[i]
			}
			if row == nil {
				row = &paragraph{}
			}
			if row.line.Text == l.Text && row.line.Kind == l.Kind {
				l.Spans = row.line.Spans
			} else {
				l = v.Engine.Line(i)
			}
			// A multi-line replacement forms a single temporary paragraph.
			// Keep the surrounding paragraphs and never parse the IME preview.
			if composing && l.Kind == editor.ImageLine {
				end := l.Start + len(l.Text)
				switch {
				case from == end:
					// Composed after the picture: on the line it will take.
					above := l
					above.Ending = ""
					push(row, above, false, false)
					l = editor.Line{ID: ^l.ID, Start: end, Ending: l.Ending, Kind: editor.Paragraph}
					row = rowOf(l.ID)
				case from == l.Start && to == from:
					push(rowOf(^l.ID), editor.Line{ID: ^l.ID, Start: from, Kind: editor.Paragraph}, true, true)
				case from == l.Start && to == end:
					l.Kind, l.Spans = editor.Paragraph, nil
				}
			}
			var below *editor.Line
			if composing && from >= l.Start && from <= l.Start+len(l.Text) && to > l.Start+len(l.Text) {
				end := l
				for i+1 < v.Engine.LineCount() && to > end.Start+len(end.Text) {
					i++
					end = v.Engine.Line(i)
				}
				l.Text = v.Engine.Text()[l.Start : end.Start+len(end.Text)]
				l.Ending = end.Ending
				l.Kind, l.Level, l.Spans = editor.Paragraph, 0, nil
				if end.Kind == editor.ImageLine && to == end.Start {
					// Up to a picture, which stays.
					l.Text, l.Ending = v.Engine.Text()[l.Start:to], ""
					below = &end
				}
			}

			prev := row.line
			push(row, l, v.mark.active && v.mark.from >= prev.Start && v.mark.from <= prev.Start+len(prev.Text) ||
				composing && from >= l.Start && from <= l.Start+len(l.Text), below != nil)
			if below != nil {
				push(rowOf(below.ID), *below, false, false)
			}
		}
		v.layout.rows = rows
	}
	v.version, v.head, v.mark, v.settings, v.lastFrame = version, head, mark, fx, v.now
	v.moving = false
	v.gaps = v.gaps[:0]
	// A line of unchanged text that wraps shorter closes the room it
	// leaves rather than pulling what follows up a row in one frame.
	settle := fx.Markers && !resize && !typeChanged
	var y float32
	var start, removed int
	var steps listSteps
	for i, row := range v.layout.rows {
		l := row.line
		col := head - l.Start
		on := col >= 0 && col <= len(l.Text)
		active := (l.Kind == editor.Heading || l.Kind == editor.Quote) && on
		var reveal []int
		if on {
			// Nested formats show the markers of every span holding the caret.
			for _, span := range l.Spans {
				if span.Reveal(col) {
					reveal = append(reveal, span.From)
				}
			}
		}
		if restale && l.Kind == editor.ImageLine && v.pictures.stale[row.picture.Address] || themeChanged && row.partway {
			row.text = nil
		}
		if v.typo.listSteps {
			in, level := steps.next(l, v.typo.size, wrap)
			if in != row.in {
				row.in, row.text = in, nil
			}
			row.level = level
		} else {
			row.in, row.level = 0, 0
		}
		if row.text == nil || resize || themeChanged || row.moving || !slices.Equal(row.reveal, reveal) || row.active != active {
			row.reveal, row.active = reveal, active
			if l.Kind == editor.ImageLine {
				v.shapeImage(row, wrap)
			} else {
				row.shape(wrap, v.now, fx, mark, &v.th, v.typo, typeChanged)
			}
		}
		if row.in > 0 {
			steps.text(row.x1)
		}
		v.moving = v.moving || row.moving
		if i > 0 {
			y += row.above(v.typo)
		}
		row.start, row.top = start, y
		// A whole row lost closes; a heading's last fraction of a step does not.
		closing := row.room.Moving() || row.height < row.room.Value()-1
		if !settle || !row.roomed || row.sizing || !closing || row.height >= row.room.Value() {
			row.room, row.roomed = motion.NewSpring(row.height, v.now), true
		} else {
			row.room.Step(row.height, v.now, motion.Frequency(motion.ReflowDuration))
			v.moving = v.moving || row.room.Moving()
		}
		y += max(row.height, row.room.Value())
		base := start + removed
		for _, g := range row.gaps {
			g.before = removed
			g.start += base
			g.end += base
			v.gaps = append(v.gaps, g)
			removed += g.end - g.start
		}
		start += row.length + len(l.Ending)
	}
	v.pictures.stale = nil
	v.layout.height = y
	v.findPans(wrap)
	if anchor != nil && anchor.top != anchorTop {
		v.anchor(anchor.top - anchorTop)
	}
}

// anchor moves the page, and what glides over it, by d with the text under
// the caret, so that line stays where it is on screen.
func (v *View) anchor(d float32) {
	v.scroll += d
	v.goal += d
	v.wheel.Shift(d)
	v.glide.Shift(d)
	v.caret.Shift(d)
	v.highlight.Shift(d)
	v.shiftGuides(d)
}

// take brings row to line l: its spans, its code tokens, and its shape,
// dropped when the text, its kind or what it is set in changed.
func (v *View) take(row *paragraph, l editor.Line, restyled, reshape bool) {
	prev := row.line
	code := v.tokens[l.ID]
	if l.Kind != editor.CodeBlock {
		code = codeLine{}
	}
	if restyled || code != row.code {
		row.text = nil
	}
	row.code = code
	if reshape || prev.Text != l.Text || prev.Kind != l.Kind || prev.Level != l.Level {
		row.text = nil
		row.markers = nil
		// An edited line takes its new height at once.
		row.roomed = false
	}
	row.line = l
}

// header is line i with its spans: the row's own when its text and kind
// are as they were, parsed again otherwise.
func (v *View) header(i int, row *paragraph) editor.Line {
	l := v.Engine.LineHeader(i)
	if row.line.Text == l.Text && row.line.Kind == l.Kind {
		l.Spans = row.line.Spans
		return l
	}
	return v.Engine.Line(i)
}

// splice replaces the old rows at first with rows for the now lines the
// engine reports changed there; the rest keep their shape and only move.
func (v *View) splice(first, old, now int) {
	rows := v.layout.rows
	gone := rows[first : first+old]
	fresh := make([]*paragraph, now)
	for k := range fresh {
		i := first + k
		id := v.Engine.LineHeader(i).ID
		var row *paragraph
		for j, r := range gone {
			if r != nil && r.line.ID == id {
				row, gone[j] = r, nil
				break
			}
		}
		if row == nil {
			row = &paragraph{}
		}
		v.take(row, v.header(i, row), false, false)
		fresh[k] = row
	}
	// The lines after moved by what the edit added or removed.
	if tail := rows[first+old:]; len(tail) > 0 {
		shift := v.Engine.LineHeader(first+now).Start - tail[0].line.Start
		if shift != 0 {
			for _, row := range tail {
				row.line.Start += shift
			}
		}
	}
	v.layout.rows = slices.Replace(rows, first, first+old, fresh...)
}

// touchesCode reports an edit whose lines were or are code: the blocks and
// their tokens are built again.
func (v *View) touchesCode(first, old, now int) bool {
	code := func(k editor.Kind) bool { return k == editor.CodeBlock || k == editor.Fence }
	for _, row := range v.layout.rows[first : first+old] {
		if code(row.line.Kind) {
			return true
		}
	}
	for i := first; i < first+now; i++ {
		if code(v.Engine.LineHeader(i).Kind) {
			return true
		}
	}
	return false
}

// look is how a run is set: what shapes it and how it is painted.
type look struct {
	family                string
	weight                int
	italic                bool
	letterSpacing         float32
	ink                   style.Color
	background, underline bool
	strike                bool
	// An inline object, the task box, takes this room.
	objectWidth, objectHeight, objectDescent float32
}

// span is the run as MyGo shapes it.
func (k look) span(text string) ui.Span {
	sp := ui.Span{Text: text, ObjectWidth: k.objectWidth, ObjectHeight: k.objectHeight, ObjectDescent: k.objectDescent}
	var attrs []style.Attr
	if k.family != "" {
		attrs = append(attrs, style.Font(k.family))
	}
	if k.weight != 0 {
		attrs = append(attrs, style.FontWeight(k.weight))
	}
	if k.italic {
		attrs = append(attrs, style.Italic(true))
	}
	if k.letterSpacing != 0 {
		attrs = append(attrs, style.LetterSpacing(k.letterSpacing))
	}
	if len(attrs) > 0 {
		sp.Style = style.Of(attrs...)
	}
	return sp
}

// font is the paragraph's own setting, under its runs.
func font(family string, size, leading float32) style.Attr {
	attrs := []style.Attr{style.FontSize(size), style.LineHeight(leading)}
	if family != "" {
		attrs = append(attrs, style.Font(family))
	}
	return style.Of(attrs...)
}

// Style only committed Markdown. Each marker owns an interruptible opacity;
// when fading out it stays in the layout until completely transparent.
func (row *paragraph) shape(wrap float32, now time.Time, fx motion.Settings, mark preedit, th *theme.Theme, t typography, jump bool) {
	l := row.line
	level := 0
	if l.Kind == editor.Heading {
		level = l.Level
	}
	target := t.headingSize(level)
	previous := row.size
	row.size, row.moving = row.heading.Step(target, now, motion.HeadingDuration, fx.Headings && !jump)
	row.sizing = row.moving
	reshape := row.text == nil || row.width != wrap || previous != row.size
	family := t.prose()
	base := look{}
	if l.Kind == editor.Heading {
		base.weight = 650
		if l.Level == 5 {
			base.weight = 500
		}
		if l.Level == 6 {
			base.weight = 500
			base.ink = color(th.Secondary)
		}
	}
	if l.Kind == editor.Fence || l.Kind == editor.CodeBlock {
		base.family = t.mono()
	}
	if l.Kind == editor.Quote {
		base.ink = color(th.Secondary)
	}
	scale := row.size / defaultSize
	var spans []ui.Span
	var text strings.Builder
	row.runs = row.runs[:0]
	row.gaps = row.gaps[:0]
	row.length = 0
	runes := 0
	units, offset := 0, l.Start
	emit := func(t string, k look, hide, opening bool) {
		if t == "" {
			return
		}
		count := ui.UTF16Len(t)
		if hide {
			row.gaps = append(row.gaps, gap{start: units, end: units + count, opening: opening})
		} else {
			if k.objectWidth > 0 {
				t = "￼"
			}
			spans = append(spans, k.span(t))
			text.WriteString(t)
			n := utf8.RuneCountInString(t)
			row.runs = append(row.runs, run{start: runes, end: runes + n, ink: k.ink, background: k.background, underline: k.underline, strike: k.strike})
			runes += n
			row.length += count
		}
		units += count
	}
	typo := t
	add := func(t string, k look, hide, opening bool) {
		start := offset
		offset += len(t)
		if !mark.active || start > mark.to || offset < mark.from {
			emit(t, k, hide, opening)
			return
		}
		a, b := max(0, mark.from-start), min(len(t), mark.to-start)
		emit(t[:a], k, hide, opening)
		if start <= mark.from && mark.text != "" {
			if k.objectWidth > 0 || mark.armed {
				k = base
			}
			for _, kind := range mark.formats {
				k = styled(k, kind, th, typo)
			}
			k.ink = style.Color{}
			emit(mark.text, k, false, false)
			mark.text = ""
		}
		emit(t[b:], k, hide, opening)
	}
	partway := false
	marker := func(t string, key int, opening, visible bool) {
		if row.markers == nil {
			row.markers = map[int]*markerState{}
		}
		tween := row.markers[key]
		if tween == nil {
			tween = &markerState{}
			row.markers[key] = tween
		}
		var target float32
		if visible {
			target = 1
		}
		alpha, moving := tween.Step(target, now, motion.MarkerDuration, fx.Markers && !jump)
		row.moving = row.moving || moving
		hidden := !visible && !moving
		if tween.hidden != hidden {
			reshape = true
			tween.hidden = hidden
		}
		k := base
		// A marker narrows as it fades and widens as it shows, so the text
		// after it slides instead of jumping when it leaves the line. A
		// quote's marker keeps its width: it sits in the margin.
		if moving && l.Kind != editor.Quote {
			if n := utf8.RuneCountInString(t); n > 0 {
				k.letterSpacing = -(1 - alpha) * markerWidth(t, family, row.size, markerLook(base)) / float32(n)
				reshape, partway = true, true
			}
		}
		k.ink = color(th.Secondary).Alpha(alpha)
		add(t, k, hidden, opening)
	}
	off, lead, leadWidth := 0, 0, float32(0)
	if row.in > 0 {
		// The level sets the line in, so its spaces only keep room for a
		// caret among them.
		lead = indentOf(l.Text)
		leadWidth = min(spaceWidth*t.size*float32(lead), firstStep*t.size, row.in)
		for ; off < lead; off++ {
			add(l.Text[off:off+1], look{objectWidth: leadWidth / float32(lead), objectHeight: 1}, false, false)
		}
	}
	first := len(spans) // the prefix's first span
	row.prefix = row.length
	switch l.Kind {
	case editor.Task:
		if !(mark.active && mark.from >= l.Start && mark.from < l.Start+l.Prefix) {
			indent := indentOf(l.Text)
			add(l.Text[off:indent], base, false, false)
			add(l.Text[indent:indent+1], look{objectWidth: 24 * scale, objectHeight: 13 * scale, objectDescent: 3 * scale}, false, false)
			add(l.Text[indent+1:l.Prefix], base, true, true)
			off = l.Prefix
		}
	case editor.Bullet, editor.Ordered:
		add(l.Text[off:l.Prefix], base, false, false)
		off = l.Prefix
	case editor.Quote:
		// The prefix shows while the caret is on the line, in the margin
		// the quote is indented by, so the text does not move.
		marker(l.Text[:l.Prefix], 0, true, row.active)
		off = l.Prefix
	}
	row.prefix = row.length
	last := len(spans)
	if row.code.block != nil {
		for _, tok := range row.code.block.lines[row.code.index] {
			add(l.Text[off:tok.From], base, false, false)
			add(l.Text[tok.From:tok.To], syntaxLook(base, tok.Category, th), false, false)
			off = tok.To
		}
	}
	if l.Kind == editor.Heading {
		marker(l.Text[:l.Prefix], 0, true, row.active || t.headingMarks)
		off = l.Prefix
	}
	// Spans come parents first; a span's children lie within its text.
	var walk func(from, to int, k look, spans []editor.Span)
	walk = func(from, to int, k look, spans []editor.Span) {
		at := from
		for i := 0; i < len(spans); {
			span := spans[i]
			n := i + 1
			for n < len(spans) && spans[n].From >= span.Content && spans[n].To <= span.End {
				n++
			}
			add(l.Text[at:span.From], k, false, false)
			show := slices.Contains(row.reveal, span.From)
			marker(l.Text[span.From:span.Content], span.From, true, show)
			walk(span.Content, span.End, styled(k, span.Kind, th, t), spans[i+1:n])
			if span.End < span.To {
				marker(l.Text[span.End:span.To], span.End, false, show)
			}
			at = span.To
			i = n
		}
		add(l.Text[at:to], k, false, false)
	}
	walk(off, len(l.Text), base, l.Spans)
	// Opacity-only frames reuse the shaped runs and only update their colors.
	if !reshape {
		return
	}
	if len(spans) == 0 {
		spans = append(spans, ui.Span{Text: "​"})
		text.WriteString("​")
	}
	row.units = nil
	if shown := text.String(); ui.UTF16Len(shown) != utf8.RuneCountInString(shown) {
		row.units = make([]int, 0, utf8.RuneCountInString(shown)+1)
		u := 0
		for _, r := range shown {
			row.units = append(row.units, u)
			u += utf16.RuneLen(r)
		}
		row.units = append(row.units, u)
	}
	row.width, row.partway = wrap, partway
	attrs := font(family, row.size, t.leading)
	// List text hangs past its marker. A quote indents, its marker in the
	// margin; while the marker hides, a first-line indent keeps its room,
	// so revealing it never rewraps the quote. The prefix's width is known
	// once shaped, so a row whose prefix changes width shapes again.
	var quoteMark float32
	if l.Kind == editor.Quote {
		quoteMark = ui.ShapeRichText([]ui.Span{{Text: l.Text[:l.Prefix]}}, attrs, 0).Width
	}
	var hang float32 // the prefix's own width, where the level sets it in
	if row.in > 0 && last > first {
		hang = ui.ShapeRichText(spans[first:last], attrs, 0).Width
	}
	for range 2 {
		shape := ui.TextShape{Width: max(1, wrap-row.x1)}
		if l.Kind == editor.CodeBlock {
			shape.Width = 0 // its lines stay whole
		}
		if l.Kind == editor.Quote && row.prefix == 0 {
			shape.Indent = quoteMark
		}
		row.text = ui.ShapeRichTextWith(spans, attrs, shape)
		x0, x1 := float32(0), float32(0)
		switch l.Kind {
		case editor.Bullet, editor.Ordered, editor.Task:
			x1, _, _ = row.text.Caret(row.rune(row.prefix))
		case editor.Quote:
			x1 = quoteIndent * scale
			x0 = x1 - quoteMark
		}
		if row.in > 0 {
			x0, x1 = row.in-leadWidth, row.in+hang
		}
		same := x1 == row.x1
		row.x0, row.x1 = x0, x1
		if same {
			break
		}
	}
	row.height = row.text.Height
	row.wide = 0
	if l.Kind == editor.CodeBlock {
		row.wide, _, _ = row.text.Caret(row.rune(row.length))
	}
	row.firstBottom = row.height
	if lines := row.text.Lines; len(lines) > 0 {
		row.firstBottom = lines[0].Y + lines[0].Height
	}
	row.task = ui.Rect{}
	if l.Kind == editor.Task && len(row.runs) > 0 {
		// The box is the object's run: drawn 16 wide on the baseline, its
		// descent below.
		for _, r := range row.runs {
			if r.start >= lead && r.end-r.start == 1 && []rune(text.String())[r.start] == '￼' {
				x, y, h := row.text.Caret(r.start)
				baseline := y + h
				if line, ok := row.lineAt(y + h/2); ok {
					baseline = line.baseline
				}
				row.task = ui.Rect{X: x + row.x0, Y: baseline - 13*scale, W: 16 * scale, H: 16 * scale}
				break
			}
		}
	}
}

// markerLook is the part of a look that sets a marker's width.
func markerLook(k look) look { return look{family: k.family, weight: k.weight} }

// quoteIndent is how far quotes are set in, at the default size.
const quoteIndent = 24

// styled is the look of a span's text within the look around it.
func styled(k look, kind editor.Kind, th *theme.Theme, t typography) look {
	switch kind {
	case editor.Strong:
		k.weight = 700
	case editor.Emphasis:
		k.italic = true
	case editor.Link:
		k.underline = true
		k.ink = color(th.Link)
	case editor.InlineCode:
		k.family = t.mono()
		k.background = true
	case editor.Strike:
		// As Incipit sets it: a line through muted text.
		k.strike = true
		k.ink = color(th.Secondary)
	}
	return k
}

// above is the room a heading takes before it, growing with its size, so
// it sits closer to the text it introduces.
func (row *paragraph) above(t typography) float32 {
	return max(0, row.size-t.size) * 0.8
}

// markerWidths caches how wide each marker is set, by its text and font.
var markerWidths sync.Map

type markerKey struct {
	text, family, face string
	size               float32
	weight             int
}

func markerWidth(text, family string, size float32, k look) float32 {
	key := markerKey{text, family, k.family, size, k.weight}
	if w, ok := markerWidths.Load(key); ok {
		return w.(float32)
	}
	w := ui.ShapeRichText([]ui.Span{k.span(text)}, font(family, size, 1), 0).Width
	markerWidths.Store(key, w)
	return w
}
