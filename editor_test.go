package editor_test

import (
	"fmt"
	"math/rand/v2"
	"reflect"
	"strings"
	"testing"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/lhjZY/asaki-editor"
)

func TestDocumentRoundTripAndUndo(t *testing.T) {
	const input = "# 标题\r\n\r\n今天写计划  \n[[未知语法]]"
	e := editor.New(input)
	a := strings.Index(input, "计划")
	e.Select(a+len("计划"), a)
	sel := e.Selection()
	if !e.Toggle(editor.Strong) || e.Text() != strings.Replace(input, "计划", "**计划**", 1) || e.Selected() != "计划" {
		t.Fatal(e.Text())
	}
	if !e.Undo() || e.Text() != input || e.Selection() != sel {
		t.Fatal("undo")
	}
	if !e.Redo() || !e.Toggle(editor.Strong) || e.Text() != input {
		t.Fatal("toggle off")
	}
	if e.Version() != 4 {
		t.Fatal(e.Version())
	}
	e.Undo()
	e.Paste("替换")
	if e.Redo() {
		t.Fatal("stale redo")
	}
}

func TestGraphemeNavigation(t *testing.T) {
	const mixed = "中👩🏽‍💻e\u0301🇨🇳\r\n"
	e := editor.New(mixed)
	for _, n := range []int{-1, 1, 7, len(mixed) - 1, len(mixed) + 1} {
		if e.Select(n, n) {
			t.Errorf("invalid offset %d", n)
		}
	}
	for _, g := range []string{"中", "👩🏽‍💻", "e\u0301", "🇨🇳", "\r\n"} {
		e.Move(1, true)
		if e.Selected() != g {
			t.Fatalf("got %q want %q", e.Selected(), g)
		}
		e.Move(1, false)
	}
	for _, want := range []string{"中👩🏽‍💻e\u0301🇨🇳", "中👩🏽‍💻e\u0301", "中👩🏽‍💻", "中", ""} {
		if !e.Backspace() || e.Text() != want {
			t.Fatalf("%q, want %q", e.Text(), want)
		}
	}
	if e.Delete() || e.Backspace() {
		t.Fatal("empty document changed")
	}
}

func TestCorrections(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{"今天用Go写代码,很开心", "今天用 Go 写代码，很开心"},
		{"中文123", "中文 123"}, {"中文3.14", "中文 3.14"}, {"中文,English", "中文，English"},
		{"日本語Go", "日本語 Go"}, {"한글Go", "한글 Go"}, {"...", "…"}, {"a--b", "a—b"}, {"can't", "can’t"},
		{"Hello,world", "Hello, world"}, {"https://a.io/a--b", "https://a.io/a--b"},
		{"`中文Go,hello...`", "`中文Go,hello...`"},
	} {
		for _, one := range []bool{true, false} {
			e := editor.New("")
			if one {
				e.Type(tc.input)
			} else {
				for _, r := range tc.input {
					e.Type(string(r))
				}
			}
			if e.Text() != tc.want {
				t.Errorf("single=%v: %q => %q, want %q", one, tc.input, e.Text(), tc.want)
			}
			e = editor.New("")
			e.Paste(tc.input)
			if e.Text() != tc.input || e.UndoCorrection() {
				t.Fatalf("paste changed %q", tc.input)
			}
		}
	}
}

func TestUndoOnlyCorrection(t *testing.T) {
	e := editor.New("今天")
	e.Select(e.Len(), e.Len())
	e.Drain()
	e.Type(",")
	if e.Text() != "今天，" || !e.UndoCorrection() || e.Text() != "今天," || e.UndoCorrection() {
		t.Fatal(e.Text())
	}
	if !e.Undo() || e.Text() != "今天" || !e.Redo() || e.Text() != "今天," || !e.Redo() || e.Text() != "今天，" {
		t.Fatal(e.Text())
	}
	e.Undo()
	e.Rules.CJK = false
	e.Type("Go,hello")
	if e.Text() != "今天, Go, hello" {
		t.Fatal(e.Text())
	}
}

func TestTasksCopyAndLinks(t *testing.T) {
	e := editor.New("- [ ] 代码\r\n- [X] 示例\n文档")
	if !e.ToggleTask(0) || !e.Line(0).Checked || !e.Line(1).Checked || e.ToggleTask(2) {
		t.Fatal(e.Text())
	}
	if !e.Undo() || !e.Redo() {
		t.Fatal("task history")
	}
	e.Select(e.Line(2).Start, e.Len())
	const url = "https://example.org/a_b?v=1"
	e.Paste(url)
	if e.Text() != "- [x] 代码\r\n- [X] 示例\n[文档]("+url+")" {
		t.Fatal(e.Text())
	}
	e.Drain()
	if !e.RequestLink(e.Line(2).Start + 1) {
		t.Fatal("link")
	}
	e.RequestSave()
	v := e.Drain()
	if len(v) != 2 || v[0].URL != url || v[1].Kind != editor.SaveRequested || v[0].Version != v[1].Version {
		t.Fatal(v)
	}
	e.Undo()
	if e.Selected() != "文档" {
		t.Fatal(e.Selected())
	}
}

func TestInlineAndFencePropagation(t *testing.T) {
	e := editor.New("## **计划** 和 *回顾* user_id\n- [ ] literal\n```\n## heading")
	l := e.Line(0)
	if l.Level != 2 || len(l.Spans) != 2 || !l.Spans[0].Reveal(5) || l.Spans[1].Reveal(5) {
		t.Fatal(l)
	}
	e.Select(0, len(l.Text))
	e.Replace("```go")
	if e.Line(0).Language != "go" || e.ToggleTask(1) || e.Line(1).Kind != editor.CodeBlock || e.Line(3).Kind != editor.Heading {
		t.Fatal(e.Text())
	}
	e.Select(e.Line(1).Start, e.Line(1).Start)
	e.Type("中文Go,hello...")
	if !strings.HasPrefix(e.Line(1).Text, "中文Go,hello...") {
		t.Fatal(e.Text())
	}
	e.Undo()
	e.Undo()
	if e.Line(1).Kind != editor.Task || e.Line(3).Kind != editor.CodeBlock {
		t.Fatal("stale fence state")
	}
	e = editor.New("**计划**")
	e.Select(e.Len(), e.Len())
	e.Backspace()
	if e.Text() != "**计划*" || len(e.Line(0).Spans) != 0 {
		t.Fatal(e.Line(0))
	}
}

func TestListRenumber(t *testing.T) {
	const src = "5. first\r\n6. next\r\n   1. sub\r\n7. last\r\n\r\n1. new"
	e := editor.New(src)
	at := len("5. first")
	e.Select(at, at)
	e.Enter()
	const want = "5. first\r\n6. \r\n7. next\r\n   1. sub\r\n8. last\r\n\r\n1. new"
	if e.Text() != want {
		t.Fatal(e.Text())
	}
	e.Undo()
	if e.Text() != src || e.Selection().Head != at {
		t.Fatal(e.Text())
	}
	e.Rules.Renumber = false
	e.Redo()
	if e.Text() != want {
		t.Fatal(e.Text())
	}
	e.Undo()
	e.Enter()
	if e.Text() != strings.Replace(src, "first", "first\r\n6. ", 1) {
		t.Fatal(e.Text())
	}
}

func TestCodeHighlight(t *testing.T) {
	code := "package main\nfunc main(){println(42)}"
	name, tokens := editor.Highlight(code, "go", false)
	if name != "go" || len(tokens) == 0 {
		t.Fatal(tokens)
	}
	for _, s := range tokens {
		if s.From < 0 || s.To > len(code) || s.To <= s.From {
			t.Fatal(s)
		}
	}
	if _, tok := editor.Highlight(code, "not-a-language", true); len(tok) != 0 {
		t.Fatal(tok)
	}
	if _, tok := editor.Highlight(code, "", false); len(tok) != 0 {
		t.Fatal(tok)
	}
}

func TestRandomEditingAgainstSource(t *testing.T) {
	const seed = "abc\r\n今天\n\n**test**"
	rng := rand.New(rand.NewPCG(4, 81))
	e := editor.New(seed)
	src := seed
	for step := 0; step < 3000; step++ {
		a, b := rng.IntN(e.Len()+1), rng.IntN(e.Len()+1)
		if !e.Select(a, b) {
			continue
		}
		switch rng.IntN(8) {
		case 0:
			e.Backspace()
		case 1:
			e.Delete()
		case 2:
			e.Enter()
		case 3:
			e.Undo()
		case 4:
			e.Redo()
		default:
			txt := []string{"🙂", "你", "\n", "\r\n", "```", "a", "\u0301", "**", "\r", ""}[rng.IntN(10)]
			start, end := e.Selection().Bounds()
			want := src[:start] + txt + src[end:]
			e.Replace(txt)
			if e.Text() != want {
				t.Fatalf("step %d %q != %q", step, e.Text(), want)
			}
		}
		for _, evt := range e.Drain() {
			if evt.Kind == editor.Changed {
				src = src[:evt.Start] + evt.Insert + src[evt.End:]
			}
		}
		if e.Text() != src || e.Len() != len(src) {
			t.Fatalf("event replay at step %d", step)
		}
		fresh := editor.New(src)
		if fresh.LineCount() != e.LineCount() {
			t.Fatal(step)
		}
		for i := 0; i < fresh.LineCount(); i++ {
			x, y := fresh.Line(i), e.Line(i)
			x.ID = y.ID
			if !reflect.DeepEqual(x, y) {
				t.Fatalf("step %d, row %d: %+v != %+v", step, i, x, y)
			}
		}
	}
}

func BenchmarkEditNearStart(b *testing.B) {
	for _, lines := range []int{10, 10000} {
		e := editor.New(strings.Repeat("今天写 **计划**\n", lines))
		b.Run(map[int]string{10: "10", 10000: "10000"}[lines], func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				e.Type("A")
				e.Undo()
				e.Drain()
			}
		})
	}
}

func TestPairRulesAndProtection(t *testing.T) {
	for _, pair := range []string{"()", "（）", "「」", "‘’", "[]", "{}", "【】", "“”", "''", "\"\""} {
		e := editor.New("")
		open := string([]rune(pair)[0])
		if !e.Type(open) || e.Text() != pair || e.Selection().Head != len(open) {
			t.Fatal(e.Text(), pair)
		}
		e.Rules.ProtectEmptyPair = true
		e.Drain()
		if !e.Backspace() || e.Version() != 1 || len(e.Drain()) != 0 {
			t.Fatal("first backspace changed source")
		}
		if p, ok := e.PendingDeletion(); !ok || p.Anchor != 0 || p.Head != len(pair) {
			t.Fatal(p)
		}
		e.Move(-1, false)
		e.Move(1, false)
		if _, ok := e.PendingDeletion(); ok {
			t.Fatal("stale protection")
		}
		e.Backspace()
		if !e.Backspace() || e.Text() != "" || !e.Undo() || e.Text() != pair || e.Selection().Head != len(open) {
			t.Fatal(e.Text())
		}
		e.Rules.DeletePair = false
		e.Backspace()
		if e.Text() != pair[len(open):] {
			t.Fatal(e.Text())
		}
	}
	e := editor.New("计划")
	e.Select(e.Len(), 0)
	e.Type("(")
	if e.Selected() != "计划" || e.Selection().Head != len("（") {
		t.Fatal(e.Selection())
	}
	e.Move(1, false)
	e.Type(")")
	if e.Text() != "（计划）" || e.Selection().Head != e.Len() {
		t.Fatal(e.Text())
	}
}

func TestLineIdentityAndContinuation(t *testing.T) {
	e := editor.New("- [x] 已完成\r\n后文")
	after := e.Line(1).ID
	pos := len(e.Line(0).Text)
	e.Select(pos, pos)
	e.Enter()
	if e.Line(1).Text != "- [ ] " || e.Line(2).ID != after {
		t.Fatal(e.Text())
	}
	e.Enter()
	if e.Line(1).Text != "" || e.Line(2).ID != after {
		t.Fatal(e.Text())
	}
	e.Undo()
	e.Undo()
	if e.Line(1).ID != after || e.LineCount() != 2 {
		t.Fatal(e.Text())
	}
}

func TestEventRangeAndLinkTyping(t *testing.T) {
	e := editor.New("aaaa")
	e.Select(1, 1)
	e.Drain()
	e.Type("a")
	e.Undo()
	ev := e.Drain()
	// Each edit is followed by Modified turning: on, then off as undo
	// returns to the text New gave.
	if len(ev) != 6 || ev[0].Start != 1 || ev[0].End != 1 || ev[0].Insert != "a" || ev[3].Start != 1 || ev[3].End != 2 ||
		ev[2].Kind != editor.ModifiedChanged || !ev[2].Modified || ev[5].Kind != editor.ModifiedChanged || ev[5].Modified {
		t.Fatal(ev)
	}
	e = editor.New("")
	const source = "[文字](https://example.org/a--b)"
	for _, r := range source {
		e.Type(string(r))
	}
	if e.Text() != source || e.Selection().Head != e.Len() {
		t.Fatal(e.Text(), e.Selection())
	}
}

func TestEncodingIndexSurvivesEdits(t *testing.T) {
	e := editor.New("开头\r\n🇨🇳\ne\u0301\n中👩🏽‍💻\n")
	check := func() {
		t.Helper()
		s := e.Text()
		units := 0
		for b, r := range s {
			for n := range utf16.RuneLen(r) {
				if got := e.ByteOffset(units + n); got != b {
					t.Fatalf("unit %d mapped to %d, expected %d in %q", units+n, got, b, s)
				}
			}
			for n := range utf8.RuneLen(r) {
				if got := e.UTF16Offset(b + n); got != units {
					t.Fatalf("byte %d mapped to %d, expected %d in %q", b+n, got, units, s)
				}
			}
			units += utf16.RuneLen(r)
		}
		if e.UTF16Offset(-100) != 0 || e.ByteOffset(-100) != 0 || e.ByteOffset(units+1) != len(s) || e.UTF16Offset(len(s)+1) != units {
			t.Fatal("out-of-bounds offset")
		}
	}
	check()
	e.Select(0, len("开头"))
	e.Replace("😀abc")
	check()
	e.Select(0, e.Line(3).Start)
	e.Replace("一\r\n二\n")
	check()
	e.Undo()
	check()
	e.Undo()
	check()
	e.Redo()
	check()
}

func TestLinkCommandsAndProtectedRanges(t *testing.T) {
	const doc = "前 [示例](https://a.org) 后\n`代码`\n正文"
	e := editor.New(doc)
	e.Select(len("前 [示例"), len("前 ["))
	before := e.Selection()
	d, ok := e.LinkDraft()
	if !ok || d.Label != "示例" || d.URL != "https://a.org" {
		t.Fatal(d)
	}
	if !e.RemoveLink() || e.Text() != "前 示例 后\n`代码`\n正文" || e.Selected() != "示例" {
		t.Fatal(e.Text())
	}
	e.Undo()
	if e.Selection() != before || e.Text() != doc {
		t.Fatal("unlink undo")
	}
	for _, s := range []editor.Selection{{e.Line(1).Start + 1, e.Line(1).Start + len("`代")}} {
		e.Select(s.Anchor, s.Head)
		if e.CanToggle(editor.Strong) || e.SetLink("无效", "url") || e.Text() != doc {
			t.Fatal("protected selection")
		}
	}
}

func TestCodeIndentIsOneEdit(t *testing.T) {
	const src = "```\r\n\ta\r\n  b\r\n```"
	e := editor.New(src)
	e.Select(e.Line(1).Start, e.Line(3).Start)
	before := e.Selection()
	if !e.IndentCode(true) || e.Text() != "```\r\na\r\nb\r\n```" {
		t.Fatal(e.Text())
	}
	if !e.Undo() || e.Selection() != before || e.Text() != src {
		t.Fatal("undo indent")
	}
	e.Select(0, e.Len())
	if e.IndentCode(false) || e.Version() != 2 {
		t.Fatal("modified mixed selection")
	}
}

func spansOf(t *testing.T, text string) string {
	t.Helper()
	l := editor.New(text).Line(0)
	var out []string
	for _, s := range l.Spans {
		out = append(out, fmt.Sprintf("%s:%s", s.Kind, l.Text[s.Content:s.End]))
	}
	return strings.Join(out, " ")
}

func TestNestedInline(t *testing.T) {
	for _, tc := range []struct{ text, want string }{
		{"**粗体中的 *斜体***", "strong:粗体中的 *斜体* emphasis:斜体"},
		{"***粗斜体***", "emphasis:**粗斜体** strong:粗斜体"},
		{"*斜体里 **粗体** 文字*", "emphasis:斜体里 **粗体** 文字 strong:粗体"},
		{"[包含 **粗体** 的链接](https://example.com)", "link:包含 **粗体** 的链接 strong:粗体"},
		{`这是一个 \*普通星号\*`, `escape:* escape:*`},
		{"这是**“引号”**文字", "strong:“引号”"},
		{"**计划*", ""},
		{"*a**", ""},
		{"2 * 3 * 4", ""},
		{"snake_case_name", ""},
		{"`**不解析**` **解析**", "inlineCode:**不解析** strong:解析"},
		{`\a\\`, `escape:\`},
	} {
		if got := spansOf(t, tc.text); got != tc.want {
			t.Errorf("%q: %q, want %q", tc.text, got, tc.want)
		}
	}
}

func TestToggleNests(t *testing.T) {
	const s = "**粗体中的斜体**"
	e := editor.New(s)
	at := strings.Index(s, "斜体")
	e.Select(at, at+len("斜体"))
	if !e.Toggle(editor.Emphasis) || e.Text() != "**粗体中的*斜体***" {
		t.Fatalf("%q", e.Text())
	}
	if got := spansOf(t, e.Text()); got != "strong:粗体中的*斜体* emphasis:斜体" {
		t.Fatal(got)
	}
	if !e.Toggle(editor.Emphasis) || e.Text() != s {
		t.Fatalf("toggle off: %q", e.Text())
	}
	// A selection from a marker on covers the text after it.
	e.Select(0, len("**粗体"))
	if !e.Toggle(editor.Emphasis) || e.Text() != "***粗体*中的斜体**" {
		t.Fatalf("across a marker: %q", e.Text())
	}
}
