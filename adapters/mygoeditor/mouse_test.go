package mygoeditor

import (
	"strings"
	"testing"
	"time"

	"unicode/utf8"

	"github.com/egoist/mygo/ui"
)

// at returns the window point in the middle of the character at a byte
// offset, on the line the caret would be drawn.
func at(t *testing.T, v *testView, off int) ui.Point {
	t.Helper()
	u := v.Engine.UTF16Offset(off)
	r, _, ok := v.BoundsForRange(ui.TextInputRange{Start: u, End: u})
	if !ok {
		t.Fatalf("offset %d is not visible", off)
	}
	return ui.Point{X: r.X + 3, Y: r.Y + r.H/2}
}

func TestDoubleClickDragExtendsByWords(t *testing.T) {
	const s = "alpha beta gamma delta"
	v, tt := newTester(t, s, 900, 400)
	x, y := xy(at(t, v, strings.Index(s, "beta")+1))
	tt.PressButton(ui.Point{X: x, Y: y}, 0, 2)
	if v.Engine.Selected() != "beta" {
		t.Fatalf("%q", v.Engine.Selected())
	}
	tt.MoveTo(at(t, v, strings.Index(s, "delta")+2))
	if v.Engine.Selected() != "beta gamma delta" {
		t.Fatalf("%q", v.Engine.Selected())
	}
	tt.MoveTo(at(t, v, 1))
	if v.Engine.Selected() != "alpha beta" || v.Engine.Selection().Head != 0 {
		t.Fatalf("%q %v", v.Engine.Selected(), v.Engine.Selection())
	}
	tt.Release(at(t, v, 1))
}

func TestTripleClickSelectsSentences(t *testing.T) {
	const s = "- 今天很好。我们去散步，喝茶。\n第二段。"
	v, tt := newTester(t, s, 900, 400)
	in := func(word string) ui.Point { return at(t, v, strings.Index(s, word)) }
	tt.PressButton(in("散步"), 0, 3)
	if v.Engine.Selected() != "我们去散步，喝茶。" {
		t.Fatalf("%q", v.Engine.Selected())
	}
	// A drag goes on by whole sentences, either way.
	tt.MoveTo(in("二段"))
	if v.Engine.Selected() != "我们去散步，喝茶。\n第二段。" {
		t.Fatalf("%q", v.Engine.Selected())
	}
	tt.MoveTo(in("天很"))
	tt.Release(in("天很"))
	if v.Engine.Selected() != "今天很好。我们去散步，喝茶。" {
		t.Fatalf("%q", v.Engine.Selected())
	}
}

// Over either half of a character a double or triple click is that
// character's, at the ends of words, sentences and visual lines too.
func TestClicksAreTheCharactersUnderThem(t *testing.T) {
	const s = "今天天气很好。**我们**去公园散步，喝咖啡。然后回家。"
	v, tt := newTester(t, s, 420, 400)
	for _, c := range []struct{ char, word, sentence string }{
		{"天天", "今天", "今天天气很好。"},
		{"气", "天气", "今天天气很好。"},
		{"。**", "。", "今天天气很好。"},
		{"们", "我们", "**我们**去公园散步，喝咖啡。"},
		{"园", "公园", "**我们**去公园散步，喝咖啡。"},
		{"啡", "咖啡", "**我们**去公园散步，喝咖啡。"},
		{"然", "然后", "然后回家。"},
	} {
		for clicks, want := range map[int]string{2: c.word, 3: c.sentence} {
			for _, side := range []float32{0.2, 0.8} {
				v.Engine.Select(len(s), len(s))
				tt.Frame()
				tt.Advance(time.Second) // the markers fold away
				tt.Frame()
				off := strings.Index(s, c.char)
				a, b := v.Engine.UTF16Offset(off), v.Engine.UTF16Offset(off)+1
				r := v.layout.selectionRects(ui.TextInputRange{Start: v.visual(a), End: v.visual(b)}, 0, 1000)[0]
				p := ui.Point{X: v.left + r.X + r.W*side, Y: v.top - v.scroll + r.Y + r.H/2}
				tt.ClickCount(p, clicks)
				if v.Engine.Selected() != want {
					t.Errorf("%d clicks at %v of %q took %q, want %q", clicks, side, c.char, v.Engine.Selected(), want)
				}
			}
		}
	}
}

// With words off a double click only places the caret, a triple click
// takes the line, and the keys for words and paragraphs go by characters.
func TestWordsOff(t *testing.T) {
	const s = "- 今天很好。去散步。\n第二行。"
	v, tt := newTester(t, s, 900, 400)
	c := v.Settings()
	c.Typing.Keys.Words = false
	v.SetSettings(c)
	tt.Frame()
	p := at(t, v, strings.Index(s, "天"))
	tt.ClickCount(p, 2)
	if a, b := v.Engine.Selection().Bounds(); a != b || a != strings.Index(s, "天") {
		t.Fatalf("a double click selected %q at %d", v.Engine.Selected(), a)
	}
	tt.PressButton(p, 0, 3)
	if v.Engine.Selected() != "- 今天很好。去散步。" {
		t.Fatalf("a triple click selected %q", v.Engine.Selected())
	}
	tt.MoveTo(at(t, v, strings.Index(s, "二行")))
	tt.Release(at(t, v, strings.Index(s, "二行")))
	if v.Engine.Selected() != s {
		t.Fatalf("its drag selected %q", v.Engine.Selected())
	}
	from := strings.Index(s, "很")
	for action, want := range map[action]int{
		moveWordLeft: from - len("天"), moveWordRight: from + len("很"),
		moveParagraphUp: from - len("天"), moveParagraphDown: from + len("很"),
	} {
		v.Engine.Select(from, from)
		press(tt, action, false)
		if got := v.Engine.Selection().Head; got != want {
			t.Errorf("action %d went to %d, want %d", action, got, want)
		}
	}
	v.Engine.Select(from, from)
	press(tt, deleteWordBackward, false)
	if want := strings.Replace(s, "天", "", 1); v.Engine.Text() != want {
		t.Errorf("%q, want %q", v.Engine.Text(), want)
	}
}

func TestDragNearEdgeScrolls(t *testing.T) {
	lines := make([]string, 80)
	for i := range lines {
		lines[i] = "一行文字"
	}
	v, tt := newTester(t, strings.Join(lines, "\n"), 600, 400)
	v.Engine.Select(0, 0)
	tt.Frame()
	settle(tt)
	x, y := xy(at(t, v, 0))
	tt.Press(ui.Point{X: x, Y: y}, 0)
	tt.MoveTo(ui.Point{X: x, Y: 395})
	head := v.Engine.Selection().Head
	for range 30 {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
	if v.scroll <= 0 || v.Engine.Selection().Head <= head || v.Engine.Selection().Anchor != 0 {
		t.Fatalf("scroll %v, head %d → %d", v.scroll, head, v.Engine.Selection().Head)
	}
	tt.Release(ui.Point{X: x, Y: 395})
	stopped := v.scroll
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	if v.scroll != stopped {
		t.Fatal("kept scrolling after release")
	}
}

func TestContextMenu(t *testing.T) {
	const s = "今天写计划"
	v, tt := newTester(t, s, 900, 400)
	v.Engine.Select(len("今天写"), len(s))
	tt.Frame()
	tt.RightClickAt(at(t, v, len("今天写")))
	items := tt.Menu()
	if strings.Join(items, " ") != "剪切 拷贝 粘贴 - 粗体 斜体 删除线 行内代码 链接… - 全选" {
		t.Fatal(items)
	}
	if err := tt.ChooseMenuItem("粗体"); err != nil {
		t.Fatal(err)
	}
	if v.Engine.Text() != "今天写**计划**" {
		t.Fatalf("%q", v.Engine.Text())
	}
	v.Engine.Undo()
	tt.Frame()
	tt.RightClickAt(at(t, v, len("今天写")))
	if err := tt.ChooseMenuItem("删除线"); err != nil {
		t.Fatal(err)
	}
	if v.Engine.Text() != "今天写~~计划~~" {
		t.Fatalf("%q", v.Engine.Text())
	}
	// A right click outside the selection moves the caret there.
	tt.RightClickAt(at(t, v, len("今")))
	tt.CloseMenu()
	if sel := v.Engine.Selection(); sel.Anchor != sel.Head || sel.Head != len("今") {
		t.Fatal(sel)
	}
}

func TestChineseDoubleClickUsesDictionary(t *testing.T) {
	const s = "新的书写手感"
	v, tt := newTester(t, s, 900, 400)
	x, y := xy(at(t, v, len("新的书")))
	tt.ClickCount(ui.Point{X: x, Y: y}, 2)
	if v.Engine.Selected() != "书写" {
		t.Fatalf("%q", v.Engine.Selected())
	}
	press(tt, moveWordRight, false)
	if v.Engine.Selection().Head != len(s) {
		t.Fatal(v.Engine.Selection())
	}
	press(tt, moveWordLeft, false)
	if v.Engine.Selection().Head != len("新的书写") {
		t.Fatal(v.Engine.Selection())
	}
}

// At 2× the same window points land on the same characters.
func TestClicksAtDoubleScale(t *testing.T) {
	const s = "Hi 中文 mixed 文本"
	v, tt := newTester(t, s, 900, 400)
	tt.SetScale(2)
	tt.Frame()
	for _, off := range []int{1, len("Hi 中"), len("Hi 中文 mi"), len(s) - len("本")} {
		tt.ClickAt(at(t, v, off))
		tt.Advance(time.Second)
		// The point is just right of the caret, so the click may round
		// to either side of that character.
		_, n := utf8.DecodeRuneInString(s[off:])
		if got := v.Engine.Selection().Head; got != off && got != off+n {
			t.Errorf("click at %d landed at %d", off, got)
		}
	}
}
