package editor

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode"
)

// caretAt splits text at its | marks: the caret, or the selection's ends.
func caretAt(t *testing.T, text string) *Editor {
	t.Helper()
	parts := strings.Split(text, "|")
	e := New(strings.Join(parts, ""))
	a := len(parts[0])
	b := a
	if len(parts) == 3 {
		b += len(parts[1])
	}
	if a == b && a == 0 {
		return e
	}
	if !e.Select(a, b) {
		t.Fatalf("%q: selection", text)
	}
	return e
}

func shown(e *Editor) string {
	a, b := e.Selection().Bounds()
	s := e.Text()
	if a == b {
		return s[:a] + "|" + s[a:]
	}
	return s[:a] + "|" + s[a:b] + "|" + s[b:]
}

// play runs steps: ^b ^i ^e ^s toggle, ^< is Backspace, ^z undoes, and
// anything else is typed a character at a time.
func play(e *Editor, steps string) {
	kinds := map[rune]Kind{'b': Strong, 'i': Emphasis, 'e': InlineCode, 's': Strike}
	key := false
	for _, r := range steps {
		switch {
		case key && r == '<':
			e.Backspace()
		case key && r == 'z':
			e.Undo()
		case key:
			e.Toggle(kinds[r])
		case r == '^':
		default:
			e.Type(string(r))
		}
		key = !key && r == '^'
	}
}

func TestFormatAtCaret(t *testing.T) {
	for _, c := range []struct{ text, steps, want string }{
		{"|", "^b粗体", "**粗体|**"},
		{"今日|安排", "^b计划^b的", "今日**计划**的|安排"},
		{"|", "^b粗^i斜", "**粗*斜|***"},
		{"|", "^b^i都", "***都|***"},
		{"|", "^e^b码", "**`码|`**"},
		{"|", "^s删", "~~删|~~"},
		// Twice is nothing.
		{"文|字", "^b^b中", "文中|字"},
		{"文|字", "^b", "文|字"},
		// Spaces wait outside the marker and are taken in.
		{"|", "^bhello world", "**hello world|**"},
		{"|", "^bhello ", "**hello** |"},
		{"|", "^bhello ^bworld", "**hello** world|"},
		{"**hello|**", "  you", "**hello  you|**"},
		{"***hello|***", " you", "***hello you|***"},
		{"`a|`", " b", "`a b|`"},
		{"a| b", "^b x", "a **x|** b"},
		// Inside a format it goes without: at its end, start and middle.
		{"**粗体|**", "^b字", "**粗体**字|"},
		{"**|粗体**", "^b字", "字|**粗体**"},
		{"**粗|体**", "^b字", "**粗**字|**体**"},
		{"**hello |world**", "^bx", "**hello** x|**world**"},
		{"`ab|cd`", "^ex", "`ab`x|`cd`"},
		{"文**|粗体**", " 很", "文 **很|粗体**"},
		{"**粗体**|", "^b字", "**粗体字|**"},
		// Brackets go in with it, or plain where markers would not read.
		{"文|", "^b（", "文**（|）**"},
		{"abc|", "^b(x", "abc(**x|**)"},
		{"# 标|题", "^b大", "# 标**大|**题"},
		{"[链|接](u)", "^b粗", "[链**粗|**接](u)"},
		// Backspace keeps the format for what is typed next, and leaves no
		// markers behind.
		{"|", "^b字^<", "|"},
		{"|", "^b字^<词", "**词|**"},
		{"|", "^bhi ^<", "**hi|**"},
		{"文|", "^b^<粗", "**粗|**"},
		{"**计划**|", "^<", "**计划*|"},
		// One step back is one format.
		{"文|", "^b粗体^z", "文|"},
	} {
		e := caretAt(t, c.text)
		play(e, c.steps)
		if got := shown(e); got != c.want {
			t.Errorf("%q %s: %q, want %q", c.text, c.steps, got, c.want)
		}
	}
}

func TestFormatsAtCaretTell(t *testing.T) {
	e := caretAt(t, "文|字")
	e.Drain()
	e.Toggle(Strong)
	if got := e.Formats(); !slices.Equal(got, []Kind{Strong}) || e.Version() != 0 || e.CanUndo() {
		t.Fatal(got)
	}
	if ev := e.Drain(); len(ev) != 1 || ev[0].Kind != SelectionChanged {
		t.Fatal(ev)
	}
	if got, ok := e.Pending(); !ok || !slices.Equal(got, []Kind{Strong}) {
		t.Fatal(got, ok)
	}
	// Moving away forgets it.
	e.Move(1, false)
	e.Move(-1, false)
	if _, ok := e.Pending(); ok || len(e.Formats()) != 0 {
		t.Fatal("kept after a move")
	}
	e.Toggle(Strong)
	e.Load("文字")
	if _, ok := e.Pending(); ok {
		t.Fatal("kept after a load")
	}
	// A composition's commit takes it in one edit, corrections included.
	e = caretAt(t, "Go|")
	e.Toggle(Strong)
	e.Drain()
	a := e.Selection().Head
	e.Commit(a, a, "语言")
	if shown(e) != "Go **语言|**" {
		t.Fatal(shown(e))
	}
	changes := 0
	for _, ev := range e.Drain() {
		if ev.Kind == Changed {
			changes++
		}
	}
	if changes != 1 || !e.UndoCorrection() || e.Text() != "Go**语言**" || !e.Undo() || e.Text() != "Go" {
		t.Fatal(changes, e.Text())
	}
	for _, c := range []string{"```\nco|de\n```", "*|*粗**", "[链接](u|rl)", "#| 题", "`a|b`"} {
		if e := caretAt(t, c); e.CanToggle(Strong) || e.Toggle(Strong) {
			t.Error("taken at", c)
		}
	}
	e = caretAt(t, "a|")
	e.ReadOnly = true
	if e.CanToggle(Strong) || e.Toggle(Strong) {
		t.Error("read-only")
	}
}

func TestFormatSelection(t *testing.T) {
	for _, c := range []struct {
		text string
		kind Kind
		want string
	}{
		{"| 文字 |", Strong, " **|文字|** "},
		{"|一\n二|", Strong, "|**一**\n**二**|"},
		{"|**一**\n**二**|", Strong, "|一\n二|"},
		{"|**一**\n二|", Strong, "|**一**\n**二**|"},
		{"一|二\n\n- 三\n四|五", Emphasis, "一|*二*\n\n- *三*\n*四*|五"},
		{"|一\n```\n二\n```\n三|", Strike, "|~~一~~\n```\n二\n```\n~~三~~|"},
		// Part of a format, across its end, and beside it.
		{"**一|二|三**", Strong, "**一**|二|**三**"},
		{"**一|二**三|", Strong, "**一|二三|**"},
		{"**一**|二|", Strong, "**一|二|**"},
		{"**|一二**三|", Emphasis, "*|**一二**三|*"},
		{"a **b|b** c|", Strike, "a **b~~|b~~** ~~c|~~"},
		{"|`码`字|", Strong, "**|`码`字|**"},
		{"|a **b** c|", InlineCode, "`|a` **`b`** `c|`"},
		{"[一|二](u)三|", Strong, "[一**|二**](u)**三|**"},
		{"abc|(def)|", Strong, "abc(**|def|**)"},
	} {
		e := caretAt(t, c.text)
		before := shown(e)
		was := slices.Contains(e.Formats(), c.kind)
		if !e.CanToggle(c.kind) || !e.Toggle(c.kind) {
			t.Errorf("%q: refused", c.text)
			continue
		}
		if got := shown(e); got != c.want {
			t.Errorf("%q %s: %q, want %q", c.text, c.kind, got, c.want)
		}
		if slices.Contains(e.Formats(), c.kind) == was && c.text != "abc|(def)|" {
			t.Errorf("%q %s: still %v", c.text, c.kind, was)
		}
		if e.Undo(); shown(e) != before {
			t.Errorf("%q: undo %q", c.text, shown(e))
		}
	}
}

// Markdown has no way to write a few arrangements, as italics that begin
// within bold and go on past it: the toggle is refused and nothing changes.
func TestFormatSelectionRefused(t *testing.T) {
	for _, c := range []string{"**一|二**三|", "`一|二|三`", "|  |字", "```\n|一|\n```"} {
		e := caretAt(t, c)
		if e.CanToggle(Emphasis) || e.Toggle(Emphasis) || shown(e) != c {
			t.Errorf("%q: %q", c, shown(e))
		}
	}
}

// Whatever is typed and toggled, the text reads as typed: no marker shows
// and none is lost, and undo returns to the start.
func TestFormatsAtRandom(t *testing.T) {
	kinds := []Kind{Strong, Emphasis, InlineCode, Strike}
	read := func(e *Editor) string {
		var out strings.Builder
		for i := range e.LineCount() {
			for _, c := range cells(e.doc.lines[i].body(), e.doc.parsed[i]) {
				out.WriteRune(c.r)
			}
			out.WriteByte('\n')
		}
		return out.String()
	}
	for seed := range uint64(3000) {
		r := rand.New(rand.NewPCG(seed, 1))
		e := New("今日**计划**和*回顾*\n- `码` 与~~旧~~文")
		e.Rules = Rules{MergeWindow: time.Second}
		start := e.Text()
		var log []string
		for range 25 {
			before := read(e)
			switch r.IntN(5) {
			case 0:
				k := kinds[r.IntN(4)]
				log = append(log, shown(e)+" "+string(k))
				can := e.CanToggle(k)
				collapsed := e.sel.Anchor == e.sel.Head
				if did := e.Toggle(k); did != can && collapsed || read(e) != before {
					t.Fatalf("seed %d: toggled into %q\n%s", seed, e.Text(), strings.Join(log, "\n"))
				}
			case 1:
				var stops []int
				for i := range e.LineCount() {
					for _, c := range cells(e.doc.lines[i].body(), e.doc.parsed[i]) {
						stops = append(stops, e.doc.start(i)+c.at)
					}
				}
				a, b := stops[r.IntN(len(stops))], stops[r.IntN(len(stops))]
				if r.IntN(2) == 0 {
					b = a
				}
				e.Select(a, b)
			default:
				if e.sel.Anchor != e.sel.Head {
					continue
				}
				i, x := e.doc.locate(e.sel.Head)
				if insideMarker(e.doc.parsed[i], x) {
					continue
				}
				want, armed := e.pending()
				if !armed {
					want = formatsAt(e.doc.parsed[i], x)
				}
				ch := string([]rune("中文ab ")[r.IntN(5)])
				if ch == " " && outside(e.doc.parsed[i], x) == e.doc.parsed[i].prefix {
					continue // a list marker takes it in
				}
				log = append(log, shown(e)+" +"+ch)
				// Text typed plainly beside a marker can unmake it, as Markdown
				// has it; text typed in formats of its own may not.
				shaped := false
				if want := e.formatsFor(e.sel.Head, e.sel.Head, ch); want != nil {
					_, shaped = e.formatted(i, x, ch, *want)
				}
				e.Type(ch)
				if !shaped {
					continue
				}
				if len(read(e)) != len(before)+len(ch) {
					t.Fatalf("seed %d: typed into %q\n%s", seed, e.Text(), strings.Join(log, "\n"))
				}
				if after, _ := e.pending(); ch != " " && !unicode.IsSpace(rune(ch[0])) {
					i, x := e.doc.locate(e.sel.Head)
					if now := formatsAt(e.doc.parsed[i], x); now != want && after != want {
						t.Fatalf("seed %d: %v became %v in %q\n%s", seed, want.kinds(), now.kinds(), e.Text(), strings.Join(log, "\n"))
					}
				}
			}
		}
		for e.Undo() {
		}
		if e.Text() != start {
			t.Fatalf("seed %d: undo left %q", seed, e.Text())
		}
	}
}
