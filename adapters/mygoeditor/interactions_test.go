package mygoeditor

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lhjZY/asaki-editor"
	"github.com/lhjZY/asaki-editor/motion"
)

func pointAt(t *testing.T, v *testView, offset int) ui.Point {
	t.Helper()
	index := v.Engine.UTF16Offset(offset)
	rect, _, ok := v.BoundsForRange(ui.TextInputRange{Start: index, End: index})
	if !ok {
		t.Fatalf("offset %d outside viewport", offset)
	}
	return ui.Point{X: rect.X, Y: rect.Y + rect.H/2}
}

func TestTaskCheckbox(t *testing.T) {
	const source = "  + [X] 第一项\r\n- [ ] 计划\r\n```\n- [ ] 示例\n```"
	v := newPage(source)
	tt := ui.NewTester(v.host, 760, 520)
	tt.Frame()
	sel := v.Engine.Selection()
	if v.layout.rows[3].task.W != 0 {
		t.Fatal("task inside code")
	}
	for i := 0; i < 2; i++ {
		row := v.layout.rows[i]
		if row.task.W <= 0 {
			t.Fatalf("no checkbox in %d", i)
		}
		x, y := v.left+row.task.X+8, v.top+row.top+row.task.Y+8
		tt.Press(ui.Point{X: x, Y: y}, 0)
		tt.Release(ui.Point{X: x + 50, Y: y})
		if v.Engine.Text() != source {
			t.Fatal("drag toggled task")
		}
		tt.ClickAt(ui.Point{X: x, Y: y})
		want := strings.Replace(source, "[X]", "[ ]", 1)
		if i == 1 {
			want = strings.Replace(source, "[ ]", "[x]", 1)
		}
		if v.Engine.Text() != want || v.Engine.Selection() != sel {
			t.Fatal(i, v.Engine.Text(), v.Engine.Selection())
		}
		tt.Command("undo")
		if v.Engine.Text() != source {
			t.Fatal("undo")
		}
	}
	target := strings.Index(source, "划")
	p := pointAt(t, v, target)
	tt.ClickAt(ui.Point{X: p.X, Y: p.Y})
	if v.Engine.Selection().Head != target || v.Engine.Text() != source {
		t.Fatal(v.Engine.Selection(), v.Engine.Text())
	}
	// First the item, then its list, then all there is.
	for range 3 {
		tt.Command("selectAll")
	}
	tt.Command("copy")
	if tt.Clipboard() != source {
		t.Fatal(tt.Clipboard())
	}
}

func TestLinkHoverAndOpen(t *testing.T) {
	const url = "https://example.org/abc?q=1"
	const source = "参见 [文档](" + url + ")。"
	v := newPage(source)
	tt := ui.NewTester(v.host, 800, 440)
	tt.Frame()
	n := strings.Index(source, "档")
	p := pointAt(t, v, n)
	original := v.Engine.Selection()
	tt.MoveTo(ui.Point{X: p.X, Y: p.Y})
	tt.Frame()
	if !tt.HasText(url) {
		t.Fatal("no link hover", tt.Texts())
	}
	v.recent = nil // the focus the first frame gave
	clickWith(tt, ui.Cmd, ui.Point{X: p.X, Y: p.Y})
	if len(v.recent) != 1 || v.recent[0].Kind != editor.OpenLinkRequested || v.Engine.Selection() != original || v.Engine.Version() != 0 {
		t.Fatal(v.recent, v.Engine.Selection())
	}
	tt.MoveTo(ui.Point{X: p.X + 240, Y: p.Y})
	tt.Frame()
	if tt.HasText(url) {
		t.Fatal("hover beyond link")
	}
	tt.ClickAt(ui.Point{X: p.X, Y: p.Y})
	tt.Type("字")
	if v.Engine.Text() != "参见 [文字档]("+url+")。" {
		t.Fatal(v.Engine.Text())
	}
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	if v.linkURL.Peek() != url || v.linkLabel.Peek() != "文字档" {
		t.Fatal(v.link)
	}
	tt.Command("selectAll")
	tt.Type("https://other.org/a--b")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if v.Engine.Text() != "参见 [文字档](https://other.org/a--b)。" || !v.focused {
		t.Fatal(v.Engine.Text(), v.link, v.focused)
	}
	tt.Command("undo")
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	if err := tt.Click("移除链接"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if v.Engine.Text() != "参见 文字档。" || v.Engine.Selected() != "文字档" {
		t.Fatal(v.Engine.Text())
	}
}

func TestLinkCreationAndCancel(t *testing.T) {
	v := newPage("今天写计划")
	tt := ui.NewTester(v.host, 800, 420)
	tt.Frame()
	tt.Key(ui.Shift, ui.KeyLeft)
	tt.Key(ui.Shift, ui.KeyLeft)
	sel := v.Engine.Selection()
	if v.toolbarOpen {
		t.Fatal("keyboard opened toolbar")
	}
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	if !v.linkOpen.Peek() || v.linkLabel.Peek() != "计划" {
		t.Fatal(v.link)
	}
	tt.Type("https://example.org")
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if v.linkOpen.Peek() || !v.focused || v.Engine.Selection() != sel || v.Engine.Version() != 0 {
		t.Fatal(v.link, v.focused)
	}
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Type("https://example.org")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if v.Engine.Text() != "今天写[计划](https://example.org)" {
		t.Fatal(v.Engine.Text(), v.link)
	}
	tt.Command("undo")
	if v.Engine.Selection() != sel || v.Engine.Text() != "今天写计划" {
		t.Fatal(v.Engine.Text())
	}
}

func TestPointerFormatting(t *testing.T) {
	for _, tc := range []struct{ action, want string }{{"粗体", "今日**计划**"}, {"斜体", "今日*计划*"}, {"代码", "今日`计划`"}, {"链接", "今日[计划](https://example.org)"}} {
		t.Run(tc.action, func(t *testing.T) {
			v := newPage("今日计划")
			tt := ui.NewTester(v.host, 800, 440)
			tt.Frame()
			a, b := pointAt(t, v, len("今日")), pointAt(t, v, v.Engine.Len())
			tt.Press(ui.Point{X: b.X, Y: b.Y}, 0)
			tt.MoveTo(ui.Point{X: a.X, Y: a.Y})
			if v.toolbarOpen {
				t.Fatal("toolbar while dragging")
			}
			tt.Release(ui.Point{X: a.X, Y: a.Y})
			tt.Frame()
			if !v.toolbarOpen || v.Engine.Selected() != "计划" {
				t.Fatal(v.toolbarOpen, v.Engine.Selected(), tt.Texts())
			}
			if err := tt.Click(tc.action); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if tc.action == "链接" {
				tt.Type("https://example.org")
				tt.Key(0, ui.KeyEnter)
				tt.Frame()
			}
			if v.Engine.Text() != tc.want {
				t.Fatal(v.Engine.Text(), v.Engine.Selection(), tt.Texts())
			}
			tt.Command("undo")
			if v.Engine.Text() != "今日计划" || v.Engine.Selected() != "计划" {
				t.Fatal(v.Engine.Text(), v.Engine.Selected())
			}
		})
	}
}

func TestTypewriterReading(t *testing.T) {
	v := newPage(strings.Repeat("书写\n", 30))
	v.writing.typewriter = true
	tt := ui.NewTester(v.host, 720, 410)
	tt.Frame()
	tt.Scroll(ui.Point{X: 200, Y: 120}, 0, -66)
	before := v.scroll
	tt.Advance(time.Second)
	if v.scroll != before {
		t.Fatal("manual scroll snapped back")
	}
	tt.Type("记")
	// The page glides back to the caret as Incipit's does.
	tt.Advance(motion.ViewportGlide)
	tt.Frame()
	p := pointAt(t, v, v.Engine.Len())
	if p.Y < 204 || p.Y > 206 {
		t.Fatal("not centered", p)
	}
	v.options.Scroll = false
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	p = pointAt(t, v, v.Engine.Len())
	if p.Y < 204 || p.Y > 206 || v.scrolling {
		t.Fatal(p)
	}
}

func TestCodeBlockRenderingAndInvalidation(t *testing.T) {
	const source = "引言\r\n```go\r\npackage main\r\n/* 中文\r\n说明 */\r\nfunc main(){println(123)}\r\n```\r\n\r\n```\npackage main\nimport \"fmt\"\nfunc main(){fmt.Println(42)}\n```\n```unknown\npackage main\n```"
	v := newPage(source)
	tt := ui.NewTester(v.host, 800, 730)
	tt.Frame()
	code := v.layout.rows[2].code.block
	inferred := v.layout.rows[9].code.block
	unknown := v.layout.rows[14].code.block
	if code == nil || code.language != "go" || len(code.lines[0]) == 0 || len(code.lines[2]) == 0 || code.lines[2][0].Category != "cmnt" {
		t.Fatal(code)
	}
	if inferred == nil || inferred.language != "go" || len(inferred.lines[0]) == 0 {
		t.Fatal(inferred)
	}
	if unknown == nil || unknown.language != "unknown" || len(unknown.lines[0]) != 0 {
		t.Fatal(unknown)
	}
	color := v.layout.rows[2].runs[0].ink
	if color == (style.Color{}) {
		t.Fatal("missing color")
	}
	tt.Advance(time.Second)
	v.Engine.Select(0, 0)
	tt.Type("新")
	if v.layout.rows[2].code.block != code || v.layout.rows[9].code.block != inferred {
		t.Fatal("retokenized unchanged code")
	}
	pos := v.Engine.Line(5).Start
	v.Engine.Select(pos, pos)
	tt.Type(" ")
	if v.layout.rows[2].code.block == code || v.layout.rows[9].code.block != inferred {
		t.Fatal("wrong cache invalidation")
	}
	tt.Command("undo")
	tt.Command("undo")
	v.writing.detect = false
	tt.Frame()
	if v.layout.rows[9].code.block.language != "" || len(v.layout.rows[9].code.block.lines[0]) != 0 || v.layout.rows[2].runs[0].ink != color {
		t.Fatal("detect disabled")
	}
	v.writing.highlight = false
	tt.Frame()
	if len(v.blocks) != 0 || v.layout.rows[2].runs[0].ink != (style.Color{}) || v.Engine.Text() != source {
		t.Fatal("disabled highlight changed source")
	}
}

func TestMoreActionsAndCrossLineSelection(t *testing.T) {
	v := newPage("第一行\n第二行")
	tt := ui.NewTester(v.host, 700, 500)
	tt.Frame()
	a, b := pointAt(t, v, 0), pointAt(t, v, v.Engine.Len())
	drag := func() {
		tt.Press(ui.Point{X: a.X, Y: a.Y}, 0)
		tt.MoveTo(ui.Point{X: b.X, Y: b.Y})
		tt.Release(ui.Point{X: b.X, Y: b.Y})
		tt.Frame()
	}
	drag()
	if err := tt.Click("粗体"); err != nil {
		t.Fatal(err)
	}
	if v.Engine.Version() != 1 || v.Engine.Text() != "**第一行**\n**第二行**" {
		t.Fatal("format over lines", v.Engine.Text())
	}
	v.Engine.Undo()
	tt.Frame()
	drag()
	if err := tt.Click("更多"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("复制"); err != nil {
		t.Fatal(err)
	}
	if tt.Clipboard() != v.Engine.Text() {
		t.Fatal(tt.Clipboard())
	}
	v.writing.toolbar = false
	tt.Press(ui.Point{X: b.X, Y: b.Y}, 0)
	tt.MoveTo(ui.Point{X: a.X, Y: a.Y})
	tt.Release(ui.Point{X: a.X, Y: a.Y})
	tt.Frame()
	if tt.HasText("更多") || v.Engine.Selected() != v.Engine.Text() {
		t.Fatal(tt.Texts(), v.Engine.Selected())
	}
}

func TestCodeActions(t *testing.T) {
	const src = "```go\r\na()\r\nb()\r\n```"
	for _, on := range []bool{true, false} {
		v := newPage(src)
		v.writing.highlight = on
		tt := ui.NewTester(v.host, 740, 480)
		tt.Frame()
		p := pointAt(t, v, len("```go\r\n"))
		tt.MoveTo(ui.Point{X: p.X + 2, Y: p.Y})
		if err := tt.Click("复制代码"); err != nil {
			t.Fatal(err, tt.Texts())
		}
		if tt.Clipboard() != "a()\r\nb()\r\n" || !v.focused {
			t.Fatal(tt.Clipboard(), v.focused)
		}
		v.Engine.Select(v.Engine.Line(3).Start, v.Engine.Line(1).Start)
		before := v.Engine.Selection()
		tt.Key(0, ui.KeyTab)
		if v.Engine.Text() != "```go\r\n    a()\r\n    b()\r\n```" {
			t.Fatal(v.Engine.Text())
		}
		tt.Key(ui.Shift, ui.KeyTab)
		if v.Engine.Text() != src || v.Engine.Selection() != before {
			t.Fatal(v.Engine.Text(), v.Engine.Selection())
		}
		tt.Command("undo")
		tt.Command("undo")
		if v.Engine.Text() != src || v.Engine.Selection() != before {
			t.Fatal("indent undo")
		}
	}
}

func TestNewLinkCompositionAndShortcuts(t *testing.T) {
	v := newPage("")
	tt := ui.NewTester(v.host, 650, 460)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Compose("wen", 3)
	if !v.linkOpen.Peek() || v.Engine.Text() != "" || v.Engine.Version() != 0 {
		t.Fatal("preedit reached source", v.link)
	}
	tt.Type("文档")
	tt.Key(0, ui.KeyTab)
	tt.Type("https://example.org/zh--cn")
	if v.Engine.Version() != 0 || !v.linkOpen.Peek() {
		t.Fatal("draft committed before confirmation")
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if v.Engine.Text() != "[文档](https://example.org/zh--cn)" || v.Engine.Version() != 1 {
		t.Fatal(v.Engine.Text(), v.link)
	}
	tt.Command("undo")
	if v.Engine.Text() != "" {
		t.Fatal("not a single undo")
	}
}

func TestCodeThemeAndUnclosedFence(t *testing.T) {
	const s = "```go\npackage main\n```"
	v := newPage(s)
	tt := ui.NewTester(v.host, 740, 400)
	tt.Frame()
	row := v.layout.rows[1]
	first, block := row.runs[0].ink, row.code.block
	tt.SetDark(true)
	tt.Frame()
	if first == row.runs[0].ink || row.code.block != block || v.Engine.Text() != s {
		t.Fatal("theme did not update independently")
	}
	v.Engine.Select(v.Engine.Line(2).Start, v.Engine.Len())
	v.Engine.Replace("")
	tt.Frame()
	if v.layout.rows[2].line.Kind != editor.CodeBlock || len(v.layout.rows[2].code.block.lines) != 2 {
		t.Fatal("unclosed fence")
	}
	tt.Command("undo")
	if v.Engine.Text() != s || v.layout.rows[2].line.Kind != editor.Fence {
		t.Fatal("stale fence")
	}
}

func TestWordSelectionToolbar(t *testing.T) {
	v := newPage("hello world")
	tt := ui.NewTester(v.host, 680, 400)
	tt.Frame()
	p := pointAt(t, v, 2)
	tt.ClickCount(ui.Point{X: p.X, Y: p.Y}, 2)
	tt.Frame()
	if !v.toolbarOpen || v.Engine.Selected() != "hello" {
		t.Fatal(v.Engine.Selected(), v.toolbarOpen)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if v.toolbarOpen || v.Engine.Selected() != "hello" {
		t.Fatal("escape changed selection")
	}
	tt.Key(ui.Cmd, ui.KeyB)
	if v.Engine.Text() != "**hello** world" {
		t.Fatal(v.Engine.Text())
	}
}
