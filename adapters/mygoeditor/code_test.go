package mygoeditor

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/ekesti/limn/lang"
	"github.com/lhjZY/asaki-editor"
)

func TestShortURL(t *testing.T) {
	long := "https://example.com/" + strings.Repeat("a", 80) + "/report.pdf"
	got := shortURL(long, 64)
	if !strings.HasPrefix(got, "https://example.com/") || !strings.HasSuffix(got, "report.pdf") || len([]rune(got)) != 64 {
		t.Fatalf("%q", got)
	}
	if shortURL("./a.md", 64) != "./a.md" {
		t.Fatal("short address changed")
	}
	if got := shortURL(strings.Repeat("长", 100), 20); len([]rune(got)) != 20 {
		t.Fatalf("%q", got)
	}
	for url, want := range map[string]string{
		"https://a.com/(x)":   "",
		"https://a.com/(x":    "地址中的括号需要成对",
		"a b":                 "地址不能包含空格",
		"javascript:alert(1)": "不支持会运行脚本的地址",
	} {
		if got := addressProblem(url); got != want {
			t.Errorf("%q: %q", url, got)
		}
	}
}

func TestLinkRequestKeepsKind(t *testing.T) {
	const source = "参见 [文档](./notes/a.md)。"
	v, tt := newTester(t, source, 800, 400)
	p := pointAt(t, v, strings.Index(source, "档"))
	clickWith(tt, ui.Cmd, ui.Point{X: p.X, Y: p.Y})
	tt.Frame()
	if n := len(v.recent); n == 0 || v.recent[n-1].Source != string(editor.RelativeLink) {
		t.Fatal(v.recent)
	}
}

// A link wrapped across lines opens from either line.
func TestWrappedLinkOpens(t *testing.T) {
	label := strings.Repeat("很长的链接文字", 8)
	source := "前文 [" + label + "](https://example.com)"
	v, tt := newTester(t, source, 420, 400)
	start := strings.Index(source, label)
	first, last := pointAt(t, v, start+3), pointAt(t, v, start+len(label)-3)
	if last.Y <= first.Y {
		t.Fatal("the link did not wrap")
	}
	clickWith(tt, ui.Cmd, ui.Point{X: last.X, Y: last.Y})
	tt.Frame()
	if n := len(v.recent); n == 0 || v.recent[n-1].Kind != editor.OpenLinkRequested {
		t.Fatal("second line did not open", v.recent)
	}
}

func TestCodeLanguages(t *testing.T) {
	for _, l := range codeLanguages {
		if l.name != "plain" && lang.All().Lookup(l.name) == nil {
			t.Errorf("limn has no %q", l.name)
		}
	}
}

const goBlock = "```\npackage main\n\nfunc main() {\n}\n```\n"

func hoverCode(t *testing.T, v *testView, tt *ui.Tester) {
	t.Helper()
	p := pointAt(t, v, strings.Index(v.Engine.Text(), "func"))
	tt.MoveTo(ui.Point{X: p.X + 20, Y: p.Y})
	tt.Frame()
}

func TestCodeLanguageHintAndMenu(t *testing.T) {
	v, tt := newTester(t, goBlock, 800, 400)
	if hint := v.languageHint(v.layout.rows[0]); hint == nil {
		t.Fatal("no detected language")
	}
	hoverCode(t, v, tt)
	if err := tt.Click("语言"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	if err := tt.ChooseMenuItem("Python"); err != nil {
		t.Fatal(err, tt.Menu())
	}
	if !strings.HasPrefix(v.Engine.Text(), "```python\n") {
		t.Fatalf("%q", v.Engine.Text())
	}
	tt.Frame()
	if v.languageHint(v.layout.rows[0]) != nil {
		t.Fatal("hint shown beside a named language")
	}
	hoverCode(t, v, tt)
	if err := tt.Click("Python"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.ChooseMenuItem("自动识别")
	if !strings.HasPrefix(v.Engine.Text(), "```\n") {
		t.Fatalf("%q", v.Engine.Text())
	}
}

func TestCopyCodeSaysCopied(t *testing.T) {
	v, tt := newTester(t, goBlock, 800, 400)
	hoverCode(t, v, tt)
	if err := tt.Click("复制代码"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !strings.Contains(tt.Clipboard(), "func main") || !tt.HasText("已复制") {
		t.Fatal(tt.Texts())
	}
	tt.Advance(copiedFor + time.Millisecond)
	tt.Frame()
	if !tt.HasText("复制代码") {
		t.Fatal(tt.Texts())
	}
}

// A block past syncLimit highlights on another goroutine. Until then the
// lines that did not change keep their colours.
func TestLargeBlockHighlightsAsync(t *testing.T) {
	var body strings.Builder
	for body.Len() <= syncLimit {
		body.WriteString("func f() { return 1 }\n")
	}
	source := "```go\n" + body.String() + "```\n"
	v, tt := newTester(t, source, 800, 400)
	wait := func() *codeBlock {
		t.Helper()
		for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(2 * time.Millisecond) {
			tt.Frame()
			if b := v.blocks[v.layout.rows[0].line.ID]; b != nil && !b.pending {
				return b
			}
		}
		t.Fatal("highlight never arrived")
		return nil
	}
	b := wait()
	if len(b.lines[0]) == 0 {
		t.Fatal("not highlighted")
	}
	// Edit the first code line.
	at := len("```go\nfunc f() { return 1")
	v.Engine.Select(at, at)
	v.Engine.Type("2")
	b = wait()
	if !strings.Contains(b.body, "return 12") || len(b.lines[0]) == 0 {
		t.Fatal("stale or missing result")
	}
}

func TestHighlighterDropsStaleResults(t *testing.T) {
	var h highlighter
	h.request(codeJob{id: 1, declared: "go", body: "a := 1\n"})
	h.request(codeJob{id: 1, declared: "go", body: "a := 2\n"})
	h.request(codeJob{id: 1, declared: "go", body: "a := 3\n"})
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(time.Millisecond) {
		if b := h.take(1, "go", "a := 3\n", false); b != nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("latest result never arrived")
		}
	}
	if h.take(1, "go", "a := 1\n", false) != nil {
		t.Fatal("stale result kept")
	}
}

func TestInterimKeepsUnchangedLines(t *testing.T) {
	old := highlight("go", "a := 1\nb := 2\n", false)
	b := interim(old, "go", "a := 10\nb := 2\n", false, []string{"a := 10", "b := 2"})
	if !b.pending || b.lines[0] != nil || len(b.lines[1]) == 0 || b.language != old.language {
		t.Fatal(b.lines)
	}
}
