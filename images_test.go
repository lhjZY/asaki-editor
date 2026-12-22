package editor

import (
	"math/rand"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const pic = "![猫](media/cat.png)"

func withImages(markdown string) *Editor {
	e := New(markdown)
	e.SetImages(true)
	return e
}

// at puts the caret, or the selection between two |, where s marks it.
func at(t *testing.T, s string) *Editor {
	t.Helper()
	parts := strings.Split(s, "|")
	e := withImages(strings.Join(parts, ""))
	a := len(parts[0])
	b := a
	if len(parts) == 3 {
		b += len(parts[1])
	}
	if !e.Select(a, b) {
		t.Fatalf("no caret in %q", s)
	}
	return e
}

func marked(e *Editor) string {
	s := e.Text()
	a, b := e.sel.Bounds()
	if a == b {
		return s[:a] + "|" + s[a:]
	}
	return s[:a] + "|" + s[a:b] + "|" + s[b:]
}

func TestImageLines(t *testing.T) {
	for _, c := range []struct {
		text string
		want Image
		ok   bool
	}{
		{pic, Image{Alt: "猫", Address: "media/cat.png"}, true},
		{"  " + pic + " \t", Image{Alt: "猫", Address: "media/cat.png"}, true},
		{"![](asaki-image://01J)", Image{Address: "asaki-image://01J"}, true},
		{"![a [b] c](x_(1).png)", Image{Alt: "a [b] c", Address: "x_(1).png"}, true},
		{`![a \] b](x)`, Image{Alt: "a ] b", Address: "x"}, true},
		{"![猫|360](a)", Image{"猫", "a", 360}, true},
		{"![|360](a)", Image{"", "a", 360}, true},
		{"![猫|360x240](a)", Image{"猫", "a", 360}, true},
		{"![a|b|360](a)", Image{"a|b", "a", 360}, true},
		{`![a\\|360](a)`, Image{`a\`, "a", 360}, true},
		{`![a\|360](a)`, Image{"a|360", "a", 0}, true},
		{"![360](a)", Image{"360", "a", 0}, true},
		{"![a|](a)", Image{"a|", "a", 0}, true},
		{"![a|0](a)", Image{"a|0", "a", 0}, true},
		{"![a|036](a)", Image{"a|036", "a", 0}, true},
		{"![a|-36](a)", Image{"a|-36", "a", 0}, true},
		{"![a|36%](a)", Image{"a|36%", "a", 0}, true},
		{"![a|36 ](a)", Image{"a|36 ", "a", 0}, true},
		{"![a|36x](a)", Image{"a|36x", "a", 0}, true},
		{"![a|100000](a)", Image{"a|100000", "a", 0}, true},
		{"![a|99999999999999999999](a)", Image{"a|99999999999999999999", "a", 0}, true},
		{"看" + pic, Image{}, false},
		{pic + "。", Image{}, false},
		{pic + pic, Image{}, false},
		{"![a]()", Image{}, false},
		{"![a](b c)", Image{}, false},
		{`![a](b "t")`, Image{}, false},
		{"![a](b", Image{}, false},
		{"![a]", Image{}, false},
		{"!", Image{}, false},
		{"[a](b)", Image{}, false},
		{"- " + pic, Image{}, false},
		{"> " + pic, Image{}, false},
	} {
		e := withImages(c.text)
		got, ok := e.Line(0).Image()
		if ok != c.ok || got != c.want {
			t.Errorf("%q: %+v %v", c.text, got, ok)
		}
		e.SetImages(false)
		plain := New(c.text)
		if e.Line(0).Kind != plain.Line(0).Kind || !slices.Equal(e.Line(0).Spans, plain.Line(0).Spans) {
			t.Errorf("%q: not as without images", c.text)
		}
	}
	e := withImages("```\n" + pic + "\n```\n" + pic)
	if e.Line(1).Kind != CodeBlock || e.Line(3).Kind != ImageLine {
		t.Fatal("a fence keeps its text")
	}
}

func TestImageMarkdownReadsBack(t *testing.T) {
	for _, img := range []Image{
		{Address: "a"}, {"截图 [1]\n二", "m/1.png", 0}, {`a\`, "x", 0}, {`\[`, "x", 0}, {"](", "x(1)", 0},
		{"", "a", 1}, {"猫", "a", 360}, {"猫", "a", 99999}, {`a\`, "a", 360}, {"a|b", "a", 0}, {"a|b", "a", 360},
		{"a|200", "a", 0}, {"a|200", "a", 360}, {"|200", "a", 0}, {`a\|200`, "a", 0}, {"a|200x100", "a", 0}, {"a|200 ", "a", 0},
	} {
		if !img.Valid() {
			t.Fatal(img)
		}
		got, ok := withImages(img.Markdown()).Line(0).Image()
		want := Image{strings.Join(strings.Fields(img.Alt), " "), img.Address, img.Width}
		if !ok || got != want {
			t.Errorf("%q: %+v %v", img.Markdown(), got, ok)
		}
	}
	for _, address := range []string{"", "a b", "a\nb", "a)", "(", "\x00", "\xff"} {
		if (Image{Address: address}).Valid() {
			t.Errorf("%q is no address", address)
		}
	}
	for _, width := range []int{-1, 100000} {
		if (Image{Address: "a", Width: width}).Valid() {
			t.Errorf("%d is no width", width)
		}
	}
}

// A picture's width is one step of its own, whatever was typed before and
// after it, and moves no selection.
func TestSetImageWidth(t *testing.T) {
	for _, c := range []struct {
		from  string
		row   int
		width int
		want  string
	}{
		{"上|\n![猫](a)\n下", 1, 360, "上|\n![猫|360](a)\n下"},
		{"上\n![猫](a)\n下|", 1, 360, "上\n![猫|360](a)\n下|"},
		{"|![](a)|", 0, 48, "|![|48](a)|"},
		{"上|文\n![](a)\n下|文", 1, 48, "上|文\n![|48](a)\n下|文"},
		{"![](a)|", 0, 48, "![|48](a)|"},
		{"|![](a)", 0, 48, "|![|48](a)"},
		{"  ![](a)  |\r\n下", 0, 48, "  ![|48](a)  |\r\n下"},
		{`![a\]b](a_(1))|`, 0, 48, `![a\]b|48](a_(1))|`},
	} {
		e := at(t, c.from)
		was := e.Text()
		id := e.Line(c.row).ID
		if !e.SetImageWidth(c.row, c.width) || marked(e) != c.want || e.Line(c.row).ID != id {
			t.Errorf("%q: %q", c.from, marked(e))
		}
		if !e.Undo() || e.Text() != was || marked(e) != c.from {
			t.Errorf("%q: undone %q", c.from, marked(e))
		}
		if !e.Redo() || marked(e) != c.want {
			t.Errorf("%q: redone %q", c.from, marked(e))
		}
	}
	// A width given again takes the place of the one before, and 0 of any.
	const said = "上\n![a|b|360x240](a)\n下"
	e := withImages(said)
	e.Select(0, 0)
	for _, c := range []struct {
		width int
		want  string
	}{{200, "![a|b|200](a)"}, {0, "![a|b](a)"}, {99999, "![a|b|99999](a)"}} {
		if !e.SetImageWidth(1, c.width) || e.Line(1).Text != c.want {
			t.Errorf("%d: %q", c.width, e.Line(1).Text)
		}
	}
	// Each is a step of its own, apart from the typing around it.
	e.Select(e.Len(), e.Len())
	e.Type("好")
	e.SetImageWidth(1, 100)
	e.SetImageWidth(1, 120)
	e.Type("吗")
	for _, want := range []string{"![a|b|120](a)\n下好", "![a|b|100](a)\n下好", "![a|b|99999](a)\n下好", "![a|b|99999](a)\n下", "![a|b](a)\n下", "![a|b|200](a)\n下", "![a|b|360x240](a)\n下"} {
		if e.Undo(); e.Text() != "上\n"+want {
			t.Fatalf("%q, not %q", e.Text(), want)
		}
	}
	// Nothing to do, or nowhere to.
	version := e.Version()
	for _, c := range [][2]int{{0, 48}, {2, 48}, {-1, 48}, {3, 48}, {1, 360}, {1, -1}, {1, 100000}} {
		if e.SetImageWidth(c[0], c[1]) {
			t.Errorf("row %d to %d", c[0], c[1])
		}
	}
	e.ReadOnly = true
	if e.SetImageWidth(1, 48) {
		t.Error("written while read-only")
	}
	e.ReadOnly = false
	e.SetImages(false)
	if e.SetImageWidth(1, 48) || e.Version() != version || e.Text() != said {
		t.Errorf("%q", e.Text())
	}
}

// A picture stored while another is resized still goes where it was
// pasted.
func TestPlaceBesideResizedImage(t *testing.T) {
	e := at(t, "上\n![](a)|\n下")
	p := e.Place()
	e.SetImageWidth(1, 300)
	if !e.InsertImagesAt(p, Image{Address: "b"}) || marked(e) != "上\n![|300](a)\n![](b)|\n下" {
		t.Fatalf("%q", marked(e))
	}
}

// Every edit beside a picture leaves the picture whole, on its own line.
func TestEditsBesideImage(t *testing.T) {
	typed := func(s string) func(*Editor) { return func(e *Editor) { e.Type(s) } }
	for _, c := range []struct {
		name, from string
		do         func(*Editor)
		want       string
	}{
		{"type before", "|" + pic, typed("好"), "好|\n" + pic},
		{"type after", pic + "|", typed("好"), pic + "\n好|"},
		{"type after, line below", pic + "|\n下", typed("好"), pic + "\n好|\n下"},
		{"type after, CRLF", pic + "|\r\n下", typed("a"), pic + "\r\na|\r\n下"},
		{"a pair after", pic + "|", typed("("), pic + "\n(|)"},
		{"a pair before", "|" + pic, typed("("), "(|)\n" + pic},
		{"type over", "|" + pic + "|", typed("("), "(|"},
		{"type over text up to it", "上|文\n|" + pic, typed("好"), "上好|\n" + pic},
		{"paste lines after", pic + "|", func(e *Editor) { e.Paste("一\n二") }, pic + "\n一\n二|"},
		{"paste a picture before", "|" + pic, func(e *Editor) { e.Paste("![](b)") }, "![](b)|\n" + pic},
		{"paste an address over", "|" + pic + "|", func(e *Editor) { e.Paste("https://a.b/c") }, "https://a.b/c|"},
		{"enter before", "|" + pic, func(e *Editor) { e.Enter() }, "\n|" + pic},
		{"enter after", pic + "|", func(e *Editor) { e.Enter() }, pic + "\n|"},
		{"enter selected", "|" + pic + "|\n下", func(e *Editor) { e.Enter() }, pic + "\n|\n下"},
		{"backspace after", "上\n" + pic + "|", func(e *Editor) { e.Backspace() }, "上\n|"},
		{"delete before", "|" + pic + "\n下", func(e *Editor) { e.Delete() }, "|\n下"},
		{"backspace selected", "|" + pic + "|\n下", func(e *Editor) { e.Backspace() }, "|\n下"},
		{"backspace below", pic + "\n|下", func(e *Editor) { e.Backspace() }, pic + "|\n下"},
		{"backspace on an empty line below", pic + "\n|", func(e *Editor) { e.Backspace() }, pic + "|"},
		{"backspace before", "上\n|" + pic, func(e *Editor) { e.Backspace() }, "上|\n" + pic},
		{"backspace before, empty above", "\n|" + pic, func(e *Editor) { e.Backspace() }, "|" + pic},
		{"backspace between two", pic + "\n|" + pic, func(e *Editor) { e.Backspace() }, pic + "|\n" + pic},
		{"delete above", "上|\n" + pic, func(e *Editor) { e.Delete() }, "上\n|" + pic},
		{"delete after", pic + "|\n下", func(e *Editor) { e.Delete() }, pic + "\n|下"},
		{"word delete", pic + "|", func(e *Editor) { e.Erase(e.WordStep(e.Selection().Head, -1)) }, "|"},
		{"word delete above", "上|\n" + pic, func(e *Editor) { e.Erase(e.WordStep(e.Selection().Head, 1)) }, "上\n|" + pic},
		{"delete a range into the line below", pic + "|\n一|二", func(e *Editor) { e.Delete() }, pic + "|\n二"},
		{"bold", "|" + pic + "|", func(e *Editor) { e.Toggle(Strong) }, "|" + pic + "|"},
		{"link", "|" + pic + "|", func(e *Editor) { e.SetLink("a", "b") }, "|" + pic + "|"},
		{"heading", "|" + pic + "|", func(e *Editor) { e.SetBlock(Heading, 1) }, "|" + pic + "|"},
		{"nest", "|" + pic + "|", func(e *Editor) { e.Nest(false) }, "|" + pic + "|"},
		{"list around it", "|一\n" + pic + "\n二|", func(e *Editor) { e.SetBlock(Ordered, 0) }, "1. |一\n" + pic + "\n2. 二|"},
		{"code around it", "|一\n" + pic + "|", func(e *Editor) { e.SetBlock(CodeBlock, 0) }, "|一\n" + pic + "|"},
	} {
		e := at(t, c.from)
		before, was := e.Text(), e.Selection()
		undo := len(e.undo)
		c.do(e)
		if got := marked(e); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
			continue
		}
		if len(e.undo) > undo+1 {
			t.Errorf("%s: %d steps", c.name, len(e.undo)-undo)
		}
		if after := e.Text(); after != before {
			e.Undo()
			if e.Text() != before || e.Selection() != was {
				t.Errorf("%s: undone to %q", c.name, marked(e))
			}
			e.Redo()
			if e.Text() != after {
				t.Errorf("%s: redone to %q", c.name, e.Text())
			}
		}
	}
}

func TestCaretStepsOverImage(t *testing.T) {
	text := "上\n" + pic + "\n下"
	e := withImages(text)
	from := len("上\n")
	to := from + len(pic)
	for _, off := range []int{from, to} {
		if !e.Select(off, off) {
			t.Fatal("no caret at", off)
		}
	}
	for off := from + 1; off < to; off++ {
		if e.Select(off, off) {
			t.Fatal("a caret inside at", off)
		}
	}
	e.Select(from, from)
	e.Move(1, false)
	if e.Selection().Head != to {
		t.Fatal(e.Selection())
	}
	e.Move(-1, true)
	if e.Selected() != pic {
		t.Fatal(e.Selected())
	}
	if a, b := e.WordAt(from); a != from || b != to {
		t.Fatal(a, b)
	}
	e.Select(to, to)
	if e.MoveWord(-1, false); e.Selection().Head != from {
		t.Fatal(e.Selection())
	}
	if k, _, ok := e.Block(); ok {
		t.Fatal("a picture has no style", k)
	}
	if _, ok := e.LinkDraft(); ok || len(e.Formats()) != 0 {
		t.Fatal("a picture holds no link")
	}
}

// Brackets that close themselves make the line read as a picture while
// its address is still being written: it stays text until the caret goes.
func TestTypingImageByHand(t *testing.T) {
	e := withImages("")
	for _, r := range "![猫](cat" {
		e.Type(string(r))
	}
	if e.Text() != "![猫](cat)" || e.Line(0).Kind != Paragraph || e.Draft() != e.Line(0).ID {
		t.Fatalf("%q %s", e.Text(), e.Line(0).Kind)
	}
	e.Move(-1, false)
	if e.Line(0).Kind != Paragraph {
		t.Fatal("still inside")
	}
	e.Move(1, false)
	e.Type(")")
	if e.Text() != "![猫](cat)" || e.Line(0).Kind != ImageLine || e.Draft() != 0 || e.Selection().Head != e.Len() {
		t.Fatalf("%q %s", e.Text(), e.Line(0).Kind)
	}
	// Undo goes back inside it, and leaving by the caret ends the draft.
	e.Undo()
	if e.Text() == "![猫](cat)" {
		t.Fatal(e.Text())
	}
	e.Redo()
	e.Select(0, 0)
	if e.Line(0).Kind != ImageLine {
		t.Fatal(e.Line(0).Kind)
	}
}

func TestInsertImages(t *testing.T) {
	one := []Image{{Address: "a"}}
	for _, c := range []struct {
		name, from string
		images     []Image
		want       string
	}{
		{"empty", "|", one, "![](a)|"},
		{"two on an empty line", "上\n|\n下", []Image{{Address: "a"}, {Alt: "乙", Address: "b"}}, "上\n![](a)\n![乙](b)|\n下"},
		{"line start", "|文", one, "![](a)|\n文"},
		{"line end", "文|", one, "文\n![](a)|"},
		{"inside a paragraph", "一|二", one, "一\n![](a)|\n二"},
		{"inside bold", "**一|二**三", one, "**一二**三\n![](a)|"},
		{"in a heading", "# 一|二", one, "# 一二\n![](a)|"},
		{"in a list", "- 一|二\n- 三", one, "- 一二\n![](a)|\n- 三"},
		{"empty item", "- 一\n- |", one, "- 一\n![](a)|"},
		{"over a selection", "一|二|三", one, "一\n![](a)|\n三"},
		{"over a picture", "|" + pic + "|", one, "![](a)|"},
		{"before a picture", "|" + pic, one, "![](a)|\n" + pic},
		{"after a picture", pic + "|", one, pic + "\n![](a)|"},
		{"in code", "```\n一|\n二\n```\n下", one, "```\n一\n二\n```\n![](a)|\n下"},
		{"in open code", "上\n```\n一|", one, "上\n![](a)|\n```\n一"},
		{"above code", "|```\n一\n```", one, "![](a)|\n```\n一\n```"},
		{"CRLF", "一|二\r\n三", one, "一\r\n![](a)|\r\n二\r\n三"},
	} {
		e := at(t, c.from)
		e.Drain()
		before, was := e.Text(), e.Selection()
		if !e.InsertImages(c.images...) || marked(e) != c.want {
			t.Errorf("%s: %q, want %q", c.name, marked(e), c.want)
			continue
		}
		if evs := e.Drain(); evs[0].Source != "image" {
			t.Errorf("%s: source %q", c.name, evs[0].Source)
		}
		e.Type("字")
		e.Undo()
		if marked(e) != c.want {
			t.Errorf("%s: typing joined the step", c.name)
		}
		e.Undo()
		if e.Text() != before || e.Selection() != was {
			t.Errorf("%s: undone to %q", c.name, marked(e))
		}
	}
	e := at(t, "一|")
	if e.InsertImages() || e.InsertImages(Image{Address: "a b"}) || New("").InsertImages(one...) {
		t.Fatal("inserted what it cannot")
	}
	e.ReadOnly = true
	if e.InsertImages(one...) || e.Text() != "一" {
		t.Fatal("read-only")
	}
}

// A picture stored late lands where it was pasted, whatever was typed
// meanwhile, and the caret stays with the typing.
func TestInsertImagesLate(t *testing.T) {
	e := at(t, "上\n正文|\n下")
	p := e.Place()
	e.Type("继续")
	e.Select(0, 0)
	e.Type("题")
	if !e.InsertImagesAt(p, Image{Address: "a"}) || marked(e) != "题|上\n正文继续\n![](a)\n下" {
		t.Fatalf("%q", marked(e))
	}
	// The next one stored goes below the first.
	e.Select(e.Len(), e.Len())
	if !e.InsertImagesAt(p, Image{Address: "b"}) || marked(e) != "题上\n正文继续\n![](a)\n![](b)\n下|" {
		t.Fatalf("%q", marked(e))
	}
	// Typed on the empty line it was pasted on: above what was typed.
	e = at(t, "|")
	p = e.Place()
	e.Type("字")
	if !e.InsertImagesAt(p, Image{Address: "a"}) || marked(e) != "![](a)\n字|" {
		t.Fatalf("%q", marked(e))
	}
	// The selection it was pasted over is replaced only as it was then.
	e = at(t, "一|二三|四")
	p = e.Place()
	e.Select(len("一二"), len("一二"))
	e.Type("新")
	if !e.InsertImagesAt(p, Image{Address: "a"}) || marked(e) != "一二新|三四\n![](a)" {
		t.Fatalf("%q", marked(e))
	}
	// The line it was on is gone.
	e = at(t, "一\n二|\n三")
	p = e.Place()
	e.Select(0, len("一\n二\n"))
	e.Delete()
	if !e.InsertImagesAt(p, Image{Address: "a"}) || marked(e) != "![](a)|\n三" {
		t.Fatalf("%q", marked(e))
	}
}

func TestPlaceAcrossLoad(t *testing.T) {
	e := at(t, "一\n二|\n三")
	e.Document = "甲"
	p := e.Place()
	// The same document from disk again, with a line more above.
	e.Load("零\n一\n二\n三")
	if !e.InsertImagesAt(p, Image{Address: "a"}) || e.Text() != "零\n一\n二\n![](a)\n三" {
		t.Fatalf("%q", e.Text())
	}
	p = e.Place()
	e.Document = "乙"
	e.Load("别的文稿")
	if e.InsertImagesAt(p, Image{Address: "a"}) || e.Text() != "别的文稿" || e.CanUndo() {
		t.Fatalf("%q", e.Text())
	}
	if _, ok := p.Offset(); ok {
		t.Fatal("a place in a document gone")
	}
	e.Document = "甲"
	e.Load("一")
	if e.InsertImagesAt(p, Image{Address: "a"}) || e.InsertImagesAt(nil, Image{Address: "a"}) || e.InsertImagesAt(New("").Place(), Image{Address: "a"}) {
		t.Fatal("a place in another text")
	}
	// Without a name no one can tell the document is the same.
	e = at(t, "一|")
	p = e.Place()
	e.Load("一")
	if e.InsertImagesAt(p, Image{Address: "a"}) {
		t.Fatal("placed in an unnamed document")
	}
}

var sized = regexp.MustCompile(`\|[12]00\]\(media`)

// Random edits keep what images promise: the kinds are those of the text
// read afresh, the caret is never inside a picture, no edit but the
// removal of one changes how many there are, and undo restores it all.
func TestImagesUnderRandomEdits(t *testing.T) {
	for seed := range int64(60) {
		r := rand.New(rand.NewSource(seed))
		start := "# 题\n" + pic + "\n一段**文字**\n\n" + pic + "\n![](b)\n- 项\n```\n代码\n```\n" + pic
		e := withImages(start)
		fenced := false // an edit put a picture into a code block, as text
		for step := range 120 {
			for !e.Select(r.Intn(e.Len()+1), e.sel.Head) {
			}
			if r.Intn(4) > 0 {
				e.Select(e.sel.Anchor, e.sel.Anchor)
			}
			switch r.Intn(14) {
			case 0:
				e.Type("a")
			case 1:
				e.Type("中")
			case 2:
				e.Type("(")
			case 3:
				e.Enter()
			case 4:
				e.Backspace()
			case 5:
				e.Delete()
			case 6:
				e.Paste("甲\n乙")
			case 7:
				e.SetBlock([]Kind{Heading, Quote, Bullet, Ordered, Paragraph, CodeBlock}[r.Intn(6)], 2)
			case 8:
				e.InsertImages(Image{Alt: "新", Address: "n"})
			case 9:
				e.Undo()
			case 10:
				e.Redo()
			case 11:
				e.Erase(e.WordStep(e.sel.Head, 1-2*r.Intn(2)))
			case 12:
				e.Nest(r.Intn(2) == 0)
			case 13:
				e.SetImageWidth(r.Intn(e.LineCount()), 100*r.Intn(3))
			}
			fresh := withImages(e.Text())
			for i := range e.LineCount() {
				l, f := e.Line(i), fresh.Line(i)
				if l.Kind != f.Kind && l.ID != e.Draft() {
					t.Fatalf("seed %d step %d line %d: %s, afresh %s\n%s", seed, step, i, l.Kind, f.Kind, e.Text())
				}
			}
			if !e.doc.boundary(e.sel.Anchor) || !e.doc.boundary(e.sel.Head) {
				t.Fatalf("seed %d step %d: caret inside", seed, step)
			}
			// A line that starts as a picture and goes on was broken.
			for i := range e.LineCount() {
				l := e.Line(i)
				l.Text = sized.ReplaceAllString(l.Text, "](media")
				fenced = fenced || l.Text == pic && l.Kind == CodeBlock
				if l := l.Text; !fenced && l != pic && strings.Contains(strings.TrimLeft(l, " >-#0123456789."), pic) {
					t.Fatalf("seed %d step %d: joined %q", seed, step, l)
				}
			}
		}
		for e.Undo() {
		}
		if e.Text() != start {
			t.Fatalf("seed %d: undone to %q", seed, e.Text())
		}
	}
}
