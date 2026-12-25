package editor

import (
	"net/url"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Rules affect future input only. New initializes all rules from DefaultRules.
type Rules struct {
	CJK, FullWidth, Spacing                             bool
	Western, Symbols, Punctuation, Quotes               bool
	Pairs, Brackets, QuotePairs, SkipCloser, DeletePair bool
	DeletionProtection, ProtectEmptyPair                bool
	Renumber                                            bool
	// Leave lets Leave and Return go out of and back into pairs, formats
	// and links. GrowSelection has SelectScope take one scope at a time.
	Leave, GrowSelection bool
	// Words has the pointer select by word and sentence, and the keys move
	// and delete by word and paragraph. Without it, as in Incipit, those
	// keys go by one character, a double click only places the caret and a
	// triple click takes the line.
	Words bool
	// Find lets Find look for words in the text; MatchCase and WholeWords
	// narrow what it takes for one.
	Find, MatchCase, WholeWords bool
	// MergeWindow is the longest pause in typing or deleting that keeps to
	// one undo step; 0 makes every edit a step of its own.
	MergeWindow time.Duration
}

func DefaultRules() Rules {
	return Rules{
		CJK: true, FullWidth: true, Spacing: true,
		Western: true, Symbols: true, Punctuation: true, Quotes: true,
		Pairs: true, Brackets: true, QuotePairs: true, SkipCloser: true, DeletePair: true,
		DeletionProtection: true, Renumber: true,
		Leave: true, GrowSelection: true, Words: true, Find: true,
		MergeWindow: DefaultMergeWindow,
	}
}

var mates = map[rune]rune{
	'(': ')', '[': ']', '{': '}', '（': '）', '【': '】', '「': '」', '『': '』',
	'“': '”', '‘': '’', '"': '"', '\'': '\'',
}

func cjk(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul)
}
func latin(r rune) bool { return unicode.Is(unicode.Latin, r) || r >= '0' && r <= '9' }

func (e *Editor) literalAt(i, x int) bool {
	p := e.doc.parsed[i]
	if p.inFence || p.outFence {
		return true
	}
	for _, s := range p.spans {
		if s.Kind == InlineCode && x >= s.Content && x <= s.End || s.Kind == Link && x > s.End && x < s.To {
			return true
		}
	}
	before := e.doc.lines[i].raw[:x]
	// Also protect unfinished code and links while their closing markers are absent.
	if strings.Count(before, "`")%2 != 0 || strings.HasSuffix(before, "``") {
		return true
	}
	if j := strings.LastIndex(before, "]("); j >= 0 && !strings.Contains(before[j+2:], ")") {
		return true
	}
	return literalToken(before)
}

// Type handles committed input. Composition previews live in the adapter.
// Paste, Replace, Undo and Redo bypass this path.
func (e *Editor) Type(input string) bool {
	if input == "" {
		return false
	}
	a, b := e.sel.Bounds()
	return e.Commit(a, b, input)
}

// Commit replaces an explicit range from a text service in one transaction.
// It keeps the pre-composition selection for undo, including its direction.
func (e *Editor) Commit(a, b int, input string) bool {
	if b < a || !utf8.ValidString(input) || !e.doc.boundary(a) || !e.doc.boundary(b) {
		return false
	}
	e.CancelProtection()
	if input == "" {
		return e.replace(a, b, "", "type", Selection{a, a}, nil)
	}
	e.shaping = e.formatsFor(a, b, input)
	defer func() { e.shaping = nil }()
	i, x := e.doc.locate(a)
	j, y := e.doc.locate(b)
	if input == ")" && a == b && e.Rules.Pairs && e.Rules.SkipCloser {
		for _, span := range e.doc.parsed[i].spans {
			if span.Kind == Link && x == span.To-1 {
				return e.Select(a+1, a+1)
			}
		}
		// The parenthesis that ends a picture written by hand.
		if span, ok := parseImage(e.doc.lines[i].body()); ok && e.doc.lines[i].id == e.doc.draft && x == span.To-1 {
			return e.Select(a+1, a+1)
		}
	}
	// Beside a picture, or over one, the text starts a line of its own.
	image := e.doc.image(i)
	if i != j || strings.ContainsAny(input, "\r\n") || !image && e.literalAt(i, x) {
		pos := a + len(input)
		return e.enter(a, b, input, "type", Selection{pos, pos}, nil)
	}
	text := e.doc.lines[i].body()
	before, rest, after := text[:x], text[x:], text[y:]
	if image {
		before, rest, after = "", "", ""
	}
	rules := e.Rules
	typed := input
	if utf8.RuneCountInString(input) == 1 {
		r, _ := utf8.DecodeRuneInString(input)
		// A wrapped selection is the context a bracket opens onto.
		shaped := rules.shape(r, before, rest)
		input = string(shaped)
		if rules.Pairs && (!image || a == b) {
			if done, ok := e.pair(a, b, typed, shaped, before, after); ok {
				return done
			}
		}
	}
	raw := typed
	if rules.Western && rules.Symbols {
		// A symbol can span multiple keystrokes. Keep the replaced prefix
		// in the uncorrected layer so UndoCorrection restores the literal.
		switch {
		case input == "." && rules.CJK && strings.HasSuffix(before, "。。"):
			a -= len("。。")
			before, raw, input = before[:len(before)-len("。。")], "。。.", "……"
		case input == "." && strings.HasSuffix(before, ".."):
			a -= 2
			before, raw, input = before[:len(before)-2], "...", "…"
		case input == "-" && strings.HasSuffix(before, "—") && !strings.HasSuffix(before, "——"):
			// A third hyphen is absorbed into the dash it continues.
			return e.Select(a, a)
		case input == "-" && strings.HasSuffix(before, "-") && !dashLine(before):
			a--
			before = before[:len(before)-1]
			prev := lastRune(before)
			raw, input = "--", "—"
			if rules.CJK && hanKana(prev) {
				input = "——"
			}
		}
		if utf8.RuneCountInString(typed) > 1 && !strings.Contains(input, "://") && !strings.Contains(input, "`") {
			input = strings.ReplaceAll(input, "...", "…")
			if !strings.HasPrefix(input, "--") {
				input = strings.ReplaceAll(input, "--", "—")
			}
		}
	}
	if rules.Western && rules.Quotes && (input == "." || input == ",") {
		// American style moves a period or comma typed after a closing
		// quote inside it: "word". becomes "word."
		q, n := utf8.DecodeLastRuneInString(before)
		w := lastRune(before[:len(before)-n])
		nx := firstRune(after)
		if (q == '”' || q == '"') && n > 0 && (unicode.Is(unicode.Latin, w) || unicode.IsDigit(w)) && (nx == 0 || unicode.IsSpace(nx)) {
			a -= n
			before, raw, input = before[:len(before)-n], string(q)+input, input+string(q)
		}
	}
	// Typing Chinese or Japanese right after ASCII punctuation completes
	// its context, so that mark turns full-width too: "Go,很" → "Go，很".
	if first, _ := utf8.DecodeRuneInString(input); rules.CJK && rules.FullWidth && hanKana(first) {
		p, n := utf8.DecodeLastRuneInString(before)
		w := lastRune(before[:len(before)-n])
		if want, ok := fullwidth[p]; ok && !(p == '.' && (latin(w) || w == 0)) && !literalToken(before[:len(before)-n]) {
			a -= n
			before, raw, input = before[:len(before)-n], string(p)+raw, string(want)+input
		}
	}
	var out strings.Builder
	prev := lastRune(before)
	ctx := before
	for at, r := range input {
		if r == '`' || strings.HasPrefix(input[at:], "http://") || strings.HasPrefix(input[at:], "https://") || strings.HasPrefix(input[at:], "](") {
			out.WriteString(input[at:])
			prev = 0
			break
		}
		next := firstRune(input[at+utf8.RuneLen(r):])
		if next == 0 {
			next = firstRune(after)
		}
		if rules.CJK && rules.FullWidth {
			r = toFullwidth(r, ctx, next)
		}
		if rules.Western && rules.Quotes && r == '\'' && unicode.Is(unicode.Latin, prev) {
			r = '’'
		}
		space := rules.CJK && rules.Spacing && (cjk(prev) && latin(r) || latin(prev) && cjk(r))
		if rules.Western && rules.Punctuation && strings.ContainsRune(",;:", prev) && unicode.Is(unicode.Latin, r) {
			space = true
		}
		if space {
			out.WriteByte(' ')
		}
		out.WriteRune(r)
		ctx = before + out.String()
		prev = r
	}
	pos := a + out.Len()
	next, _ := utf8.DecodeRuneInString(after)
	if rules.CJK && rules.Spacing && (cjk(prev) && latin(next) || latin(prev) && cjk(next)) {
		out.WriteByte(' ')
	}
	return e.enter(a, b, out.String(), "type", Selection{pos, pos}, &typedText{raw, a + len(raw)})
}

// pair inserts both halves of a bracket or quote, or steps over a closing
// mark already right of the caret. ok is false when neither applies.
func (e *Editor) pair(a, b int, typed string, r rune, before, after string) (done, ok bool) {
	rules := e.Rules
	prev := lastRune(before)
	apostrophe := r == '\'' && unicode.Is(unicode.Latin, prev)
	if rules.SkipCloser && a == b && strings.ContainsRune(")]}）】」』”’\"'", r) && !apostrophe {
		for _, c := range []rune{r, twin(r)} {
			if strings.HasPrefix(after, string(c)) {
				return e.Select(a+len(string(c)), a+len(string(c))), true
			}
		}
	}
	quote := strings.ContainsRune("「『“‘\"'", r)
	mate, found := mates[r]
	if !found || apostrophe || !(quote && rules.QuotePairs || !quote && rules.Brackets) {
		return false, false
	}
	inner := e.doc.slice(a, b)
	input := string(r)
	sel := Selection{a + len(input), b + len(input)}
	if e.sel.Anchor > e.sel.Head {
		sel.Anchor, sel.Head = sel.Head, sel.Anchor
	}
	var raw *typedText
	if input != typed {
		t := typed + inner
		if m, ok := mates[[]rune(typed)[0]]; ok {
			t += string(m)
		}
		raw = &typedText{t, a + len(typed)}
	}
	return e.enter(a, b, input+inner+string(mate), "pair", sel, raw), true
}

func (e *Editor) Paste(text string) bool {
	a, b := e.sel.Bounds()
	if a != b && !strings.ContainsAny(text, " \r\n\t") {
		if u, err := url.Parse(text); err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Hostname() != "" {
			i, x := e.doc.locate(a)
			j, y := e.doc.locate(b)
			plain := i == j && x >= e.doc.parsed[i].prefix && !e.literalAt(i, x)
			for _, s := range e.doc.parsed[i].spans {
				if x < s.To && y > s.From {
					plain = false
					break
				}
			}
			if plain && e.SetLink(e.Selected(), text) {
				return true
			}
		}
	}
	pos := a + len(text)
	return e.replace(a, b, text, "paste", Selection{pos, pos}, nil)
}

// Backspace removes one grapheme, or both sides of an empty pair.
func (e *Editor) Backspace() bool {
	a, b := e.sel.Bounds()
	if a == b {
		if a == 0 {
			return false
		}
		a = e.doc.step(a, -1)
		if e.Rules.Pairs && e.Rules.DeletePair && b < e.Len() {
			left := e.doc.slice(a, b)
			right := e.doc.step(b, 1)
			r, n := utf8.DecodeRuneInString(left)
			if mate, ok := mates[r]; ok && n == len(left) && e.doc.slice(b, right) == string(mate) {
				if e.Rules.DeletionProtection && e.Rules.ProtectEmptyPair && (!e.protected || e.protectedRules != e.Rules) {
					e.protected = true
					e.protectedRules = e.Rules
					return true
				}
				b = right
			}
		}
	}
	return e.erase(a, b)
}

func (e *Editor) Delete() bool {
	a, b := e.sel.Bounds()
	if a == b {
		b = e.doc.step(b, 1)
		if ok := e.replace(a, b, "", "delete", Selection{a, a}, nil); ok || e.ReadOnly {
			return ok
		}
		// Text and a picture never share a line: the caret goes over to
		// the picture, or from it to the text, as Backspace does the other
		// way.
		e.Select(b, b)
		return false
	}
	return e.replace(a, b, "", "delete", Selection{a, a}, nil)
}

// PendingDeletion returns the range a view should highlight before a second
// backspace. Configuration changes and selection moves dismiss the preview.
func (e *Editor) PendingDeletion() (Selection, bool) {
	if !e.protected || e.protectedRules != e.Rules {
		e.CancelProtection()
		return Selection{}, false
	}
	return Selection{e.doc.step(e.sel.Head, -1), e.doc.step(e.sel.Head, 1)}, true
}

// CancelProtection dismisses the pending highlight, e.g. on focus loss.
func (e *Editor) CancelProtection() { e.protected = false }
