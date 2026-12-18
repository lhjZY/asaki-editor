package editor

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Characters are classified by what they mean to the typing rules, not by
// script alone. Korean is CJK for spacing but keeps Western punctuation.

// lastRune is the rune before the end of s, or 0 for an empty string.
func lastRune(s string) rune {
	if s == "" {
		return 0
	}
	r, _ := utf8.DecodeLastRuneInString(s)
	return r
}

// firstRune is the rune at the start of s, or 0 for an empty string.
func firstRune(s string) rune {
	if s == "" {
		return 0
	}
	r, _ := utf8.DecodeRuneInString(s)
	return r
}

// hanKana reports scripts that take full-width punctuation.
func hanKana(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana) || r == 'ー' || r == '々'
}

// cjkPunct covers CJK symbols and punctuation and full-width forms.
func cjkPunct(r rune) bool {
	return r >= 0x3000 && r <= 0x303F || r >= 0xFF00 && r <= 0xFF65 || r == '…' || r == '—'
}

// closer is punctuation that ends a quotation or aside; context checks look
// past it, so "“好”," still counts as following Chinese.
func closer(r rune) bool { return strings.ContainsRune("”’」』）】》〉〕］｝", r) }

func opener(r rune) bool { return strings.ContainsRune("([{“‘«「『（【《〈〔［｛", r) }

// widthContext reports whether ASCII punctuation typed between before and
// next belongs to Chinese or Japanese prose.
func widthContext(before string, next rune) bool {
	for before != "" {
		r, n := utf8.DecodeLastRuneInString(before)
		if !closer(r) {
			if hanKana(r) || cjkPunct(r) && !opener(r) {
				return true
			}
			break
		}
		before = before[:len(before)-n]
	}
	return hanKana(next)
}

var fullwidth = map[rune]rune{',': '，', '.': '。', '!': '！', '?': '？', ';': '；', ':': '：'}

// toFullwidth converts one punctuation mark in CJK context. Digits on both
// sides, or a digit before the end of the line, keep the mark: "3.14",
// "第 1." and "12:30" are numbers or list markers in progress.
func toFullwidth(r rune, before string, next rune) rune {
	want, ok := fullwidth[r]
	if !ok {
		return r
	}
	prev := lastRune(before)
	if unicode.IsDigit(prev) && (unicode.IsDigit(next) || next == 0) {
		return r
	}
	if !widthContext(before, next) {
		return r
	}
	return want
}

// openParen returns the innermost unclosed parenthesis of the line before
// the caret, half-width or full-width.
func openParen(before string) rune {
	depth := 0
	for before != "" {
		r, n := utf8.DecodeLastRuneInString(before)
		before = before[:len(before)-n]
		switch r {
		case ')', '）':
			depth++
		case '(', '（':
			if depth == 0 {
				return r
			}
			depth--
		}
	}
	return 0
}

// shape converts a single typed character before pairing, so the pair
// and the skip-over rules see the character that will actually appear.
func (rules Rules) shape(r rune, before, after string) rune {
	next := firstRune(after)
	switch r {
	case '(':
		prev := lastRune(before)
		if rules.CJK && rules.FullWidth && (hanKana(prev) || cjkPunct(prev) && !opener(prev) || hanKana(next)) {
			return '（'
		}
	case ')':
		if rules.CJK && rules.FullWidth && openParen(before) == '（' {
			return '）'
		}
	}
	return r
}

// twin is the other width of a closing parenthesis, so typing ")" steps
// over an existing "）".
func twin(r rune) rune {
	switch r {
	case ')':
		return '）'
	case '）':
		return ')'
	}
	return r
}

// dashLine reports Markdown that uses runs of hyphens: thematic breaks,
// front matter, setext underlines, list bullets and table delimiters.
func dashLine(before string) bool {
	return strings.Trim(before, "- \t") == "" || strings.HasPrefix(strings.TrimSpace(before), "|")
}

// literalToken reports text whose punctuation must stay as typed: email
// addresses, file paths and inline math. token is the run of non-space,
// non-CJK characters before the caret.
func literalToken(before string) bool {
	start := strings.LastIndexFunc(before, func(r rune) bool { return unicode.IsSpace(r) || hanKana(r) || cjkPunct(r) })
	token := before
	if start >= 0 {
		_, n := utf8.DecodeRuneInString(before[start:])
		token = before[start+n:]
	}
	switch {
	case strings.Contains(token, "://"), strings.HasPrefix(token, "www."), strings.Contains(token, "@"):
		return true
	case strings.HasPrefix(token, "/") && len(token) > 1, strings.HasPrefix(token, "./"), strings.HasPrefix(token, "~/"), strings.HasPrefix(token, "../"):
		return true
	case strings.Contains(token, `\`) && !strings.HasPrefix(token, `\`):
		return true
	}
	return inMath(before)
}

// inMath reports an unclosed $…$ whose dollar is followed by a non-space,
// non-digit character, so prices such as "$5" are not math.
func inMath(before string) bool {
	open := -1
	for i := 0; i < len(before); i++ {
		switch before[i] {
		case '\\':
			i++
		case '$':
			if open >= 0 {
				open = -1
			} else if i+1 < len(before) && before[i+1] != ' ' && (before[i+1] < '0' || before[i+1] > '9') {
				open = i
			}
		}
	}
	return open >= 0
}
