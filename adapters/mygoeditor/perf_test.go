package mygoeditor

import (
	"fmt"
	"math/rand/v2"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lhjZY/asaki-editor"
	"github.com/lhjZY/asaki-editor/motion"
)

// longNote repeats a mixed sample, about 1 KB and 16 lines, to n lines:
// headings, a list, a task, a quote, a link, inline code and a short code
// block, as a real note has.
func longNote(lines int) string {
	const sample = "## 第一周回顾\n" +
		"今天写 **计划**，回顾上周的工作，整理 `notes.md` 里的想法。\n" +
		"- 读完《设计心理学》第三章\n" +
		"- [ ] 和设计组确认 [排版规范](https://example.org/type) 的细节\n" +
		"1. 早上跑步 5 公里\n" +
		"2. 下午写作两小时，晚上复盘\n" +
		"> 慢慢来，比较快。\n" +
		"\n" +
		"写作的时候，标点和空格都要讲究：中文与 English 之间留一个空格，数字 2026 也一样。\n" +
		"```go\n" +
		"func main() {\n" +
		"\tfmt.Println(\"你好\")\n" +
		"}\n" +
		"```\n" +
		"一段较长的正文，用来让换行发生在窗口的边缘附近，观察排版是否稳定，光标是否平滑地跟随输入的位置移动。\n" +
		"\n"
	n := strings.Count(sample, "\n")
	return strings.Repeat(sample, (lines+n-1)/n)
}

// perfTester opens a long note in a 900×700 window, the caret at its
// middle, as a writer mid-note.
func perfTester(tb testing.TB, lines int) (*testView, *ui.Tester) {
	v := newPage(longNote(lines))
	tt := ui.NewTester(v.host, 900, 700)
	v.Engine.Clock = v.ctx.Now
	at := v.Engine.Len() / 2
	for !v.Engine.Select(at, at) {
		at++
	}
	v.follow = true
	tt.Frame()
	return v, tt
}

// settle advances the clock until the view asks for no more frames, and
// reports how many it drew.
func settle(tt *ui.Tester) int {
	n := 0
	for ; n < 200 && tt.FrameRequested(); n++ {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
	return n
}

func BenchmarkLongNote(b *testing.B) {
	for _, lines := range []int{1000, 10000, 50000} {
		b.Run(fmt.Sprintf("Open/%d", lines), func(b *testing.B) {
			b.ReportAllocs()
			text := longNote(lines)
			for b.Loop() {
				v := newPage(text)
				tt := ui.NewTester(v.host, 900, 700)
				tt.Frame()
			}
		})
		v, tt := perfTester(b, lines)
		settle(tt)
		b.Run(fmt.Sprintf("TypeFrame/%d", lines), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				tt.Type("一")
				tt.Frame()
			}
		})
		b.Run(fmt.Sprintf("EnterFrame/%d", lines), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				tt.Key(0, ui.KeyEnter)
				tt.Frame()
				tt.Key(0, ui.KeyBackspace)
				tt.Frame()
			}
		})
		b.Run(fmt.Sprintf("MoveFrame/%d", lines), func(b *testing.B) {
			b.ReportAllocs()
			dir := ui.KeyLeft
			for b.Loop() {
				tt.Key(0, dir)
				tt.Frame()
				if dir == ui.KeyLeft {
					dir = ui.KeyRight
				} else {
					dir = ui.KeyLeft
				}
			}
		})
		b.Run(fmt.Sprintf("ScrollFrame/%d", lines), func(b *testing.B) {
			b.ReportAllocs()
			dy := float32(40)
			for b.Loop() {
				tt.Scroll(ui.Point{X: 400, Y: 300}, 0, dy)
				tt.Frame()
				if v.scroll <= 0 || v.scroll >= v.layout.height-v.height {
					dy = -dy
				}
			}
		})
		b.Run(fmt.Sprintf("Resize/%d", lines), func(b *testing.B) {
			b.ReportAllocs()
			w := float32(900)
			for b.Loop() {
				w = 1800 - w + 1 // 900 ↔ 901
				tt.Resize(w, 700)
				tt.Frame()
			}
		})
		b.Run(fmt.Sprintf("IdleFrame/%d", lines), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				tt.Frame()
			}
		})
	}
}

// TestLongNoteBudget reports memory and wakeups of a 10,000-line note; it
// runs with -v -run LongNoteBudget and fails only on gross regressions.
// The writing goes in paragraphs of 40 characters, as a writer's does: a
// Tester's frames do not trim the text cache the editor shapes in, as a
// window's do, so one paragraph growing for thousands of characters would
// measure that cache, not the editor.
func TestLongNoteBudget(t *testing.T) {
	if testing.Short() {
		t.Skip()
	}
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	v, tt := perfTester(t, 10000)
	runtime.GC()
	runtime.ReadMemStats(&after)
	t.Logf("text %d KB, %d lines; heap after open %.1f MB", v.Engine.Len()/1024, v.Engine.LineCount(), float64(after.HeapAlloc-before.HeapAlloc)/(1<<20))
	settle(tt)
	runtime.GC()
	runtime.ReadMemStats(&before)
	for i := range 2000 {
		tt.Type("字")
		if i%40 == 39 {
			tt.Advance(time.Second) // a pause ends the typing group
			tt.Key(0, ui.KeyEnter)
		}
		tt.Frame()
	}
	runtime.GC()
	runtime.ReadMemStats(&after)
	grew := float64(int64(after.HeapAlloc)-int64(before.HeapAlloc)) / (1 << 20)
	t.Logf("2000 characters in 50 paragraphs: heap grew %.1f MB", grew)
	if grew > 16 {
		t.Fatalf("writing 2000 characters took %.1f MB", grew)
	}
	frames := settle(tt)
	t.Logf("frames to settle after typing: %d", frames)
	v.Focus()
	tt.Frame()
	tt.SetFocused(false)
	tt.Frame()
	n := 0
	for range 60 {
		tt.Advance(time.Second)
		if tt.FrameRequested() {
			n++
			tt.Frame()
		}
	}
	t.Logf("frames over a minute unfocused: %d", n)
	if n > 2 {
		t.Fatalf("an unfocused editor woke %d times in a minute", n)
	}
}

// Rows laid out by splicing in only the lines an edit changed match rows
// laid out from scratch, across random edits, undo and redo, through
// fences, lists, headings and quotes.
func TestSplicedRowsMatchFresh(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	pieces := []string{"a", "字", "\n", "```\n", "1. ", "- [ ] ", "# ", "**", "😀", "> ", "`c`", "[x](https://e.org)", "  ", "\t"}
	start := "# 标题\n正文 **粗** 字\n```go\nx := 1\n```\n1. a\n2. b\n> 引\n- [ ] 待办\n  - c\n    接着\n\t- d\n"
	for round := range 30 {
		page := func(s string) *testView {
			v := newPage(s)
			// Every other round sets lists in by level.
			v.typo.headingMarks, v.typo.listSteps = round%2 == 1, round%2 == 1
			return v
		}
		v := page(strings.Repeat(start, 3))
		v.effective = motion.Settings{}
		v.prepare(700, 500)
		spliced := 0
		for range 80 {
			e := v.Engine
			switch k := r.IntN(10); {
			case k < 6:
				a := r.IntN(e.Len() + 1)
				b := min(e.Len(), a+r.IntN(5))
				if e.Select(a, b) {
					e.Type(pieces[r.IntN(len(pieces))])
				}
			case k < 7:
				e.Enter()
			case k < 8:
				e.Backspace()
			case k < 9:
				e.Undo()
			default:
				e.Redo()
			}
			if _, _, _, ok := e.LinesSince(v.version); ok {
				spliced++
			}
			v.prepare(700, 500)
			fresh := page(e.Text())
			fresh.Engine.Select(e.Selection().Anchor, e.Selection().Head)
			fresh.effective = motion.Settings{}
			fresh.prepare(700, 500)
			sameRows(t, round, v, fresh)
		}
		if spliced == 0 {
			t.Fatal("no edit was spliced")
		}
	}
}

func sameRows(t *testing.T, round int, v, fresh *testView) {
	t.Helper()
	a, b := v.layout.rows, fresh.layout.rows
	if len(a) != len(b) || v.layout.height != fresh.layout.height || len(v.gaps) != len(fresh.gaps) {
		t.Fatalf("round %d: %d rows, %v high, %d gaps; fresh %d, %v, %d\n%q", round, len(a), v.layout.height, len(v.gaps), len(b), fresh.layout.height, len(fresh.gaps), v.Engine.Text())
	}
	for i := range a {
		x, y := a[i], b[i]
		lx, ly := x.line, y.line
		lx.ID, ly.ID = 0, 0
		tokens := func(row *paragraph) []editor.Token {
			if row.code.block == nil || row.code.index >= len(row.code.block.lines) {
				return nil
			}
			return row.code.block.lines[row.code.index]
		}
		if fmt.Sprint(lx) != fmt.Sprint(ly) || x.top != y.top || x.x0 != y.x0 || x.x1 != y.x1 || x.height != y.height || x.start != y.start || x.length != y.length ||
			fmt.Sprint(tokens(x)) != fmt.Sprint(tokens(y)) || fmt.Sprint(x.runs) != fmt.Sprint(y.runs) {
			t.Fatalf("round %d row %d:\n%+v\n%+v\n%q", round, i, lx, ly, v.Engine.Text())
		}
	}
	for i := range v.gaps {
		if v.gaps[i] != fresh.gaps[i] {
			t.Fatalf("round %d gap %d: %+v, fresh %+v", round, i, v.gaps[i], fresh.gaps[i])
		}
	}
}
