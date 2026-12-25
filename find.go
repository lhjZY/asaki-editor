package editor

import (
	"bytes"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
	"golang.org/x/text/width"
)

// Match is a place the find found, in bytes of its line.
type Match struct{ Row, From, To int }

// Found is what the find under way found: the match that is selected,
// counted from 1, or 0 for none of them, and how many there are. Steps
// counts the times the find went to one, for a view to bring it in view.
type Found struct {
	Current, Total int
	Steps          uint64
}

type finder struct {
	query string
	words []string // the query's, folded as folded says
	steps uint64
	list  []Match

	// What list was read from.
	read    bool
	version uint64
	folded  Rules // only the find's own rules
	draft   uint64
	images  bool
	line    foldedLine
}

// Find looks for query in the text as read, without the markers, and
// selects the first match from the selection's start on, round the end.
// The query's words are found each on its own, one in quotes as a phrase;
// letters match whatever their case, width and accents, but for
// Rules.MatchCase. The matches follow the text until EndFind, which a
// blank query is as good as. Without Rules.Find it finds nothing.
func (e *Editor) Find(query string) {
	if strings.TrimSpace(query) == "" {
		e.EndFind()
		return
	}
	if !e.Rules.Find {
		return
	}
	f := &e.finder
	if f.query != query {
		f.query, f.read = query, false
	}
	from, _ := e.sel.Bounds()
	if !e.goToMatch(from, 1) {
		e.emit(Event{Kind: FindChanged})
	}
}

// EndFind ends the find; the selection stays where it went.
func (e *Editor) EndFind() {
	if e.finder.query == "" {
		return
	}
	e.finder = finder{steps: e.finder.steps}
	e.emit(Event{Kind: FindChanged})
}

// FindNext selects the match after the selection, or the one before it
// with a negative direction, round the text's ends.
func (e *Editor) FindNext(direction int) bool {
	from, to := e.sel.Bounds()
	if direction < 0 {
		return e.goToMatch(from, -1)
	}
	return e.goToMatch(to, 1)
}

// goToMatch selects the first match starting at or after at, or the last
// one before it.
func (e *Editor) goToMatch(at, direction int) bool {
	list := e.Matches()
	if len(list) == 0 {
		return false
	}
	i := e.matchFrom(at)
	if direction < 0 {
		i += len(list) - 1
	}
	m := list[i%len(list)]
	start := e.doc.start(m.Row)
	e.Select(start+m.From, start+m.To)
	e.finder.steps++
	e.emit(Event{Kind: FindChanged})
	return true
}

// matchFrom is the index of the first match starting at or after at.
func (e *Editor) matchFrom(at int) int {
	row, col := e.doc.locate(at)
	i, _ := slices.BinarySearchFunc(e.finder.list, Match{Row: row, From: col}, func(a, b Match) int {
		if a.Row != b.Row {
			return a.Row - b.Row
		}
		return a.From - b.From
	})
	return i
}

// Found tells what the find found, for the text and selection as they are.
func (e *Editor) Found() Found {
	list := e.Matches()
	out := Found{Total: len(list), Steps: e.finder.steps}
	from, to := e.sel.Bounds()
	if i := e.matchFrom(from); from < to && i < len(list) {
		if start := e.doc.start(list[i].Row); from == start+list[i].From && to == start+list[i].To {
			out.Current = i + 1
		}
	}
	return out
}

// Matches lists the find's matches, in order. Only the lines changed since
// the last call are read again, so it may be asked for at each frame. The
// slice is the Editor's: it holds until the text or the find changes.
func (e *Editor) Matches() []Match {
	f := &e.finder
	if f.query == "" || !e.Rules.Find {
		return nil
	}
	rules := Rules{Find: true, MatchCase: e.Rules.MatchCase, WholeWords: e.Rules.WholeWords}
	same := f.read && f.folded == rules && f.draft == e.doc.draft && f.images == e.doc.images
	if same && f.version == e.version {
		return f.list
	}
	first, old, now, ok := 0, 0, 0, false
	if same {
		first, old, now, ok = e.LinesSince(f.version)
	}
	if !ok {
		first, old, now = 0, len(e.doc.lines), len(e.doc.lines)
		f.list = f.list[:0]
		f.words = findWords(f.query, rules.MatchCase)
	}
	byRow := func(m Match, row int) int { return m.Row - row }
	from, _ := slices.BinarySearchFunc(f.list, first, byRow)
	to, _ := slices.BinarySearchFunc(f.list, first+old, byRow)
	var changed []Match
	for row := first; row < first+now; row++ {
		changed = e.matchesIn(row, changed)
	}
	f.list = slices.Replace(f.list, from, to, changed...)
	if now != old {
		for i := from + len(changed); i < len(f.list); i++ {
			f.list[i].Row += now - old
		}
	}
	f.version, f.folded, f.draft, f.images, f.read = e.version, rules, e.doc.draft, e.doc.images, true
	return f.list
}

// matchesIn adds the matches in a line to out, those that overlap joined.
func (e *Editor) matchesIn(row int, out []Match) []Match {
	f := &e.finder
	if len(f.words) == 0 || e.doc.parsed[row].kind == ImageLine {
		return out
	}
	text := e.doc.lines[row].body()
	l := &f.line
	l.read(text, e.hidden(row), e.Rules.MatchCase)
	first := len(out)
	for _, word := range f.words {
		for at := 0; ; {
			i := bytes.Index(l.text[at:], []byte(word))
			if i < 0 {
				break
			}
			from, to := at+i, at+i+len(word)
			if e.Rules.WholeWords && !l.whole(from, to) {
				_, n := utf8.DecodeRune(l.text[from:])
				at = from + n
				continue
			}
			out = append(out, Match{row, l.from[from], l.to[to-1]})
			at = to
		}
	}
	found := out[first:]
	if !l.plain {
		// A match may end within what reads as one character.
		start := e.doc.start(row)
		for i, m := range found {
			if at := start + m.From; !e.doc.boundary(at) {
				found[i].From = e.doc.step(at, -1) - start
			}
			if at := start + m.To; !e.doc.boundary(at) {
				found[i].To = e.doc.step(at, 1) - start
			}
		}
	}
	if len(f.words) == 1 && l.plain {
		return out
	}
	slices.SortFunc(found, func(a, b Match) int { return a.From - b.From })
	kept := first
	for _, m := range found {
		if kept > first && m.From < out[kept-1].To {
			out[kept-1].To = max(out[kept-1].To, m.To)
			continue
		}
		out[kept] = m
		kept++
	}
	return out[:kept]
}

// hidden marks the bytes of a line that reading does not show: its prefix
// and the inline markers. It is nil where there are none.
func (e *Editor) hidden(row int) []bool {
	p := &e.doc.parsed[row]
	if p.prefix <= 0 && len(p.spans) == 0 {
		return nil
	}
	hidden := make([]bool, len(e.doc.lines[row].body()))
	hide := func(from, to int) {
		for i := max(0, from); i < min(to, len(hidden)); i++ {
			hidden[i] = true
		}
	}
	hide(0, p.prefix)
	for _, s := range p.spans {
		hide(s.From, s.Content)
		hide(s.End, s.To)
	}
	return hidden
}

// foldedLine is a line as it is matched: folded, and for each byte where
// the character it came from starts and ends in the line.
type foldedLine struct {
	text     []byte
	from, to []int
	plain    bool // each character is one rune
}

func (l *foldedLine) read(s string, hidden []bool, matchCase bool) {
	l.text, l.from, l.to, l.plain = l.text[:0], l.from[:0], l.to[:0], true
	for i, r := range s {
		if hidden != nil && hidden[i] {
			continue
		}
		n := len(l.text)
		l.text = appendFolded(l.text, r, matchCase)
		end := i + utf8.RuneLen(r)
		if r == utf8.RuneError {
			_, size := utf8.DecodeRuneInString(s[i:])
			end = i + size
		}
		if len(l.text) == n && n > 0 {
			l.to[n-1] = end // an accent goes with its letter
		}
		for range len(l.text) - n {
			l.from, l.to = append(l.from, i), append(l.to, end)
		}
		l.plain = l.plain && plain(r)
	}
}

// whole tells whether text from from to to is not part of a longer word.
// Han, kana and Hangul run on without spaces and are never.
func (l *foldedLine) whole(from, to int) bool {
	spaced := func(r rune) bool { return (unicode.IsLetter(r) || unicode.IsDigit(r)) && !cjk(r) }
	before, _ := utf8.DecodeLastRune(l.text[:from])
	first, _ := utf8.DecodeRune(l.text[from:])
	last, _ := utf8.DecodeLastRune(l.text[:to])
	after, _ := utf8.DecodeRune(l.text[to:])
	return !(spaced(before) && spaced(first)) && !(spaced(last) && spaced(after))
}

// plain tells the runes that are sure to be a character of their own.
func plain(r rune) bool {
	return r >= ' ' && r < 0x7f || r == '\t' || r >= 0xa1 && r < 0x250 && r != 0xad ||
		r >= 0x2010 && r <= 0x2027 || r >= 0x3000 && r <= 0x3029 || r >= 0x3041 && r <= 0x3096 ||
		r >= 0x30a0 && r <= 0x30ff || r >= 0x4e00 && r <= 0x9fff || r >= 0xff01 && r <= 0xff60
}

// appendFolded adds r as it is matched: half as wide, without accents,
// which add nothing where they are runes of their own, and small unless
// the case matters.
func appendFolded(b []byte, r rune, matchCase bool) []byte {
	switch {
	case r < utf8.RuneSelf:
		if !matchCase && r >= 'A' && r <= 'Z' {
			r += 'a' - 'A'
		}
		return append(b, byte(r))
	case r >= 0x4e00 && r <= 0x9fff:
		return utf8.AppendRune(b, r)
	case r >= 0x300 && r <= 0x36f:
		return b
	}
	if f := width.LookupRune(r).Folded(); f != 0 {
		r = f
	}
	if unicode.In(r, unicode.Latin, unicode.Greek, unicode.Cyrillic) {
		if d := norm.NFD.PropertiesString(string(r)).Decomposition(); len(d) > 0 {
			r, _ = utf8.DecodeRune(d)
		}
	}
	if !matchCase {
		r = unicode.ToLower(r)
	}
	return utf8.AppendRune(b, r)
}

func foldWord(s string, matchCase bool) string {
	var b []byte
	for _, r := range s {
		b = appendFolded(b, r, matchCase)
	}
	return string(b)
}

var phraseEnds = map[rune]rune{'"': '"', '“': '”', '＂': '＂'}

// findWords reads a query: words between spaces, and phrases in quotes. A
// phrase not closed yet goes on to the end.
func findWords(query string, matchCase bool) []string {
	var words []string
	add := func(s string) {
		if w := foldWord(s, matchCase); w != "" && !slices.Contains(words, w) {
			words = append(words, w)
		}
	}
	for query = strings.TrimSpace(query); query != ""; query = strings.TrimSpace(query) {
		open, n := utf8.DecodeRuneInString(query)
		if end, ok := phraseEnds[open]; ok {
			phrase, rest, _ := strings.Cut(query[n:], string(end))
			add(phrase)
			query = rest
			continue
		}
		i := strings.IndexFunc(query, unicode.IsSpace)
		if i < 0 {
			i = len(query)
		}
		add(query[:i])
		query = query[i:]
	}
	return words
}

// SelectedQuery is the query that finds what is selected, as it reads, or
// "" where that is nothing or runs over a line's end.
func (e *Editor) SelectedQuery() string {
	a, b := e.sel.Bounds()
	row, from := e.doc.locate(a)
	end, to := e.doc.locate(b)
	if row != end {
		return ""
	}
	text, hidden := e.doc.lines[row].raw[from:to], e.hidden(row)
	if hidden != nil {
		var read strings.Builder
		for i := range len(text) {
			if at := from + i; at >= len(hidden) || !hidden[at] {
				read.WriteByte(text[i])
			}
		}
		text = read.String()
	}
	return literalQuery(strings.TrimSpace(text))
}

// literalQuery finds text as it is written: in quotes where it has spaces
// or starts with one.
func literalQuery(text string) string {
	first, _ := utf8.DecodeRuneInString(text)
	if _, quoted := phraseEnds[first]; !quoted && !strings.ContainsFunc(text, unicode.IsSpace) {
		return text
	}
	if strings.Contains(text, `"`) {
		return "“" + text + "”"
	}
	return `"` + text + `"`
}
