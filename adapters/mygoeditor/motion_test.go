package mygoeditor

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lhjZY/asaki-editor"
	"github.com/lhjZY/asaki-editor/motion"
	"github.com/lhjZY/asaki-editor/settings"
)

func TestHeadingResizesOneParagraph(t *testing.T) {
	v := newPage("标题\n正文\n**下一段**")
	tt := ui.NewTester(v.host, 720, 480)
	tt.Frame()
	body := v.layout.rows[1]
	initialY, layout := body.top, body.text
	v.Engine.Select(0, 0)
	tt.Type("# ")
	if !v.moving {
		t.Fatal("no heading transition")
	}
	tt.Advance(60 * time.Millisecond)
	h := v.layout.rows[0]
	if h.size <= 17 || h.size >= 28 || body.top <= initialY || body.text != layout {
		t.Fatal(h.size, body.top, initialY)
	}
	tt.Frame()
	before := h.size
	tt.Command("undo")
	// The command ends with a frame: the heading moves on by one frame's
	// step, not to its end.
	if abs(h.size-before) > 1.5 {
		t.Fatal("interruption jumped", h.size, before)
	}
	tt.Advance(200 * time.Millisecond)
	if h.size != 17 || body.top != initialY || v.moving {
		t.Fatal(h.size, body.top, initialY)
	}
	tt.Command("redo")
	tt.Advance(50 * time.Millisecond)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true, TextScale: 1})
	tt.Frame()
	if h.size != 28 || v.moving || v.caret.Moving() {
		t.Fatal("reduced motion did not finish")
	}
	tt.SetPreferences(ui.Preferences{TextScale: 1})
	tt.Frame()
	if v.moving || body.text != layout {
		t.Fatal("replayed or reshaped unchanged text")
	}
}

func TestMarkerFadeAndDrag(t *testing.T) {
	v := newPage("**计划** 和 *回顾*")
	tt := ui.NewTester(v.host, 700, 440)
	tt.Frame()
	row := v.layout.rows[0]
	v.Engine.Select(5, 5)
	tt.Frame()
	if !row.moving || len(v.gaps) != 2 {
		t.Fatal("no fade-in", v.gaps)
	}
	tt.Advance(40 * time.Millisecond)
	tt.Frame()
	opacity := row.runs[0].ink.A
	if opacity == 0 || opacity == 255 {
		t.Fatal(opacity)
	}
	v.Engine.Select(0, 0)
	tt.Frame()
	if a := row.runs[0].ink.A; abs(float32(a)-float32(opacity)) > 64 {
		t.Fatal("jumped on reversal", a, opacity)
	}
	tt.Advance(40 * time.Millisecond)
	if row.runs[0].ink.A >= opacity {
		t.Fatal("not fading out")
	}
	tt.Advance(160 * time.Millisecond)
	if len(v.gaps) != 4 || row.moving {
		t.Fatal(v.gaps)
	}
	r, _, _ := v.bounds(ui.TextInputRange{Start: 3, End: 3})
	tt.Press(ui.Point{X: r.X, Y: r.Y + r.H/2}, 0)
	tt.MoveTo(ui.Point{X: r.X + 15, Y: r.Y + r.H/2})
	if len(v.gaps) != 4 || v.Engine.Selected() != "划" {
		t.Fatal(v.gaps, v.Engine.Selected())
	}
	tt.Release(ui.Point{X: r.X + 15, Y: r.Y + r.H/2})
	tt.Command("copy")
	if tt.Clipboard() != "划" || v.Engine.Version() != 0 {
		t.Fatal(tt.Clipboard())
	}
}

func TestScrollAndComposition(t *testing.T) {
	v := newPage(strings.Repeat("正文😀\r\n", 40))
	tt := ui.NewTester(v.host, 650, 320)
	tt.Frame()
	v.Engine.Select(0, 0)
	tt.Frame()
	settle(tt)
	wheel := func(dy float32) {
		v.scrollBy(ui.ScrollEvent{DY: dy})
		tt.Frame()
	}
	wheel(120)
	tt.Advance(40 * time.Millisecond)
	mid := v.scroll
	if mid <= 0 || mid >= 120 || !v.scrolling {
		t.Fatal(mid, v.goal)
	}
	wheel(-40)
	tt.Advance(35 * time.Millisecond)
	if v.scroll >= mid {
		t.Fatal("reverse continued previous direction", mid, v.scroll)
	}
	tt.Advance(250 * time.Millisecond)
	previous := v.scroll
	tt.Scroll(ui.Point{X: 160, Y: 80}, 0, 20)
	if v.scroll != previous+20 || v.scrolling {
		t.Fatal("trackpad gained inertia", v.scroll, previous)
	}
	tt.Type("正")
	tt.Compose("shu", 3)
	tt.Frame()
	sel := v.Selection()
	r, _, ok := v.BoundsForRange(sel.Range)
	if !ok || r.Y < 0 || r.Y+r.H > 320 {
		t.Fatal(r, v.scroll)
	}
	// The page and the caret glide to the composition as Incipit's do, and
	// rest.
	settle(tt)
	if r, _, ok = v.BoundsForRange(sel.Range); !ok || r.Y < 0 || r.Y+r.H > 320 || v.scrolling {
		t.Fatal(r, v.scroll)
	}
	if v.caret.Moving() {
		t.Fatal("caret still gliding")
	}
	idx, ok := v.IndexForPoint(ui.Point{X: r.X, Y: r.Y + r.H/2})
	if !ok || idx != sel.Caret() {
		t.Fatal(idx, sel, r)
	}
}

func TestMotionDoesNotChangeEdits(t *testing.T) {
	run := func(on bool) (string, editor.Selection, []editor.Event) {
		v := newPage("**今天**\n下一行")
		v.options.Enabled = on
		tt := ui.NewTester(v.host, 700, 420)
		tt.Frame()
		v.Engine.Select(0, 0)
		tt.Type("# ")
		tt.Advance(40 * time.Millisecond)
		tt.Key(0, ui.KeyRight)
		tt.Key(0, ui.KeyRight)
		tt.Key(ui.Shift, ui.KeyRight)
		tt.Compose("ming", 4)
		tt.Type("明")
		tt.Command("undo")
		tt.Command("redo")
		tt.Advance(300 * time.Millisecond)
		return v.Engine.Text(), v.Engine.Selection(), v.recent
	}
	a, x, ev := run(true)
	b, y, off := run(false)
	if a != "# **明天**\n下一行" || a != b || x != y || !reflect.DeepEqual(ev, off) {
		t.Fatal(a, b, x, y, ev, off)
	}
}

func BenchmarkPrepareLongNote(b *testing.B) {
	for _, n := range []int{10, 10000} {
		v := newPage(strings.Repeat("今天写 **计划**，回顾上周的工作。\n", n))
		v.prepare(760, 600)
		b.Run(fmt.Sprintf("Idle/%d", n), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				v.prepare(760, 600)
			}
		})
		b.Run(fmt.Sprintf("Move/%d", n), func(b *testing.B) {
			b.ReportAllocs()
			v.Engine.Move(-1, false)
			dir := -1
			for b.Loop() {
				v.Engine.Move(dir, false)
				dir = -dir
				v.Engine.Drain()
				v.prepare(760, 600)
			}
		})
		b.Run(fmt.Sprintf("EditUndo/%d", n), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				v.Engine.Type("一")
				v.prepare(760, 600)
				v.Engine.Undo()
				v.prepare(760, 600)
				v.Engine.Drain()
			}
		})
	}
}

func TestCompositionAcrossParagraphsAndCRLF(t *testing.T) {
	const s = "# 标题\r\n**你好**\r\n原文😀\r\n下一段"
	v := newPage(s)
	tt := ui.NewTester(v.host, 740, 340)
	tt.Frame()
	a := len("# 标题\r\n**你")
	b := len("# 标题\r\n**你好**\r\n原文")
	v.Engine.Select(b, a)
	tt.Frame()
	tt.Compose("zu", 2)
	tt.Frame()
	if v.Display() != s[:a]+"zu"+s[b:] || len(v.layout.rows) != 3 {
		t.Fatal(v.Display(), len(v.layout.rows))
	}
	sel := v.Selection()
	box, _, visible := v.BoundsForRange(sel.Range)
	at, ok := v.IndexForPoint(ui.Point{X: box.X, Y: box.Y + box.H/2})
	if !visible || !ok || at != sel.Caret() {
		t.Fatal(box, sel, at)
	}
	tt.Type("组")
	tt.Command("undo")
	tt.Frame()
	if v.Engine.Text() != s || v.Engine.Selection() != (editor.Selection{Anchor: b, Head: a}) || len(v.layout.rows) != 4 {
		t.Fatal(v.Engine.Text(), v.Engine.Selection())
	}
	for i, row := range v.layout.rows {
		off := v.Engine.UTF16Offset(row.line.Start)
		if v.visual(off) != row.start {
			t.Fatal(i, row.start, off, v.gaps)
		}
	}
}

func TestLongNoteReusesParagraphs(t *testing.T) {
	v := newPage(strings.Repeat("一段 **文字**\n", 500))
	v.prepare(700, 400)
	before := make([]*ui.TextLayout, len(v.layout.rows))
	for i, row := range v.layout.rows {
		before[i] = row.text
	}
	v.Engine.Select(0, 0)
	v.Engine.Type("新")
	v.prepare(700, 400)
	for i, row := range v.layout.rows {
		if (i == 0) == (row.text == before[i]) {
			t.Fatalf("unexpected layout invalidation at row %d", i)
		}
	}
	if n := testing.AllocsPerRun(20, func() { v.prepare(700, 400) }); n != 0 {
		t.Fatalf("idle preparation allocated %g times", n)
	}
}

func TestMasterSwitchDuringHeading(t *testing.T) {
	v := newPage("标题")
	v.Engine.Select(0, 0)
	tt := ui.NewTester(v.host, 700, 420)
	tt.Frame()
	tt.Type("# ")
	tt.Advance(65 * time.Millisecond)
	if !v.moving {
		t.Fatal("expected a heading transition")
	}
	before := v.Engine.Selection()
	n := len(v.recent)
	tt.Key(ui.Cmd|ui.Shift, ui.KeyM)
	tt.Frame()
	if v.layout.rows[0].size != 28 || v.moving || v.caret.Moving() || len(v.recent) != n || v.Engine.Selection() != before {
		t.Fatal("master switch changed state")
	}
	// The drawn caret stands where the text is, settled: its line's text
	// height inside the box the input method is given.
	r, _, ok := v.BoundsForRange(v.Selection().Range)
	shape := v.layout.caretShape(v.visual(v.Selection().Caret()), v.typo.size)
	got := v.caret.Value()
	if !ok || r.X != got[0]+v.left || got[1] != shape.Y || got[3] != shape.H || shape.Y+v.top-v.scroll < r.Y || shape.Y+shape.H+v.top-v.scroll > r.Y+r.H {
		t.Fatal(r, shape, got)
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyM)
	tt.Frame()
	if v.moving || v.caret.Moving() {
		t.Fatal("replayed transition")
	}
}

// Collapsing a selection lets it fade where it was; replacing it by
// typing takes it away at once, since the text under it has changed.
func TestSelectionFadesOutUnlessReplaced(t *testing.T) {
	v, tt := newTester(t, "Hello brave world", 800, 400)
	v.Engine.Select(6, 11)
	tt.Advance(time.Second)
	tt.Frame()
	tt.Key(0, ui.KeyRight)
	tt.Frame()
	tt.Advance(60 * time.Millisecond)
	tt.Frame()
	if len(v.highlight.Rows()) != 1 || v.highlight.Opacity() <= 0 || v.highlight.Opacity() >= 1 {
		t.Fatal(v.highlight.Rows(), v.highlight.Opacity())
	}
	tt.Advance(time.Second)
	tt.Frame()
	if len(v.highlight.Rows()) != 0 {
		t.Fatal("selection stayed")
	}
	v.Engine.Select(6, 11)
	tt.Advance(time.Second)
	tt.Frame()
	tt.Type("x")
	tt.Frame()
	if len(v.highlight.Rows()) != 0 || v.Engine.Text() != "Hello x world" {
		t.Fatal(v.highlight.Rows(), v.Engine.Text())
	}
}

func TestIndependentEffectsAndSystemOverride(t *testing.T) {
	v, tt := newTester(t, "**计划**", 900, 660)
	defaults := motion.DefaultSettings()
	if v.effective != defaults {
		t.Fatal(v.effective)
	}
	for _, tc := range []struct {
		name    string
		setting func(*settings.Motion) *bool
		effect  func(*motion.Settings) *bool
	}{
		{"caret slide", func(m *settings.Motion) *bool { return &m.CaretSlide }, func(m *motion.Settings) *bool { return &m.CaretSlide }},
		{"caret breath", func(m *settings.Motion) *bool { return &m.CaretBreath }, func(m *motion.Settings) *bool { return &m.CaretBreath }},
		{"selection", func(m *settings.Motion) *bool { return &m.Selection }, func(m *motion.Settings) *bool { return &m.Selection }},
		{"markers", func(m *settings.Motion) *bool { return &m.Markers }, func(m *motion.Settings) *bool { return &m.Markers }},
		{"headings", func(m *settings.Motion) *bool { return &m.Headings }, func(m *motion.Settings) *bool { return &m.Headings }},
		{"scroll", func(m *settings.Motion) *bool { return &m.Scroll }, func(m *motion.Settings) *bool { return &m.Scroll }},
	} {
		c := settings.Default()
		*tc.setting(&c.Motion) = false
		v.SetSettings(c)
		tt.Frame()
		want := defaults
		*tc.effect(&want) = false
		if v.effective != want {
			t.Fatal(tc.name, v.effective)
		}
	}
	c := settings.Default()
	c.Motion.CaretBreath = false
	v.SetSettings(c)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true, TextScale: 1})
	tt.Frame()
	tt.Key(ui.Cmd|ui.Shift, ui.KeyM)
	tt.Key(ui.Cmd|ui.Shift, ui.KeyM)
	tt.Key(0, ui.KeyLeft)
	if v.effective != (motion.Settings{}) || v.moving || v.caret.Moving() || len(v.gaps) != 0 {
		t.Fatal(v.effective, v.gaps)
	}
	tt.SetPreferences(ui.Preferences{TextScale: 1})
	tt.Frame()
	defaults.CaretBreath = false
	if v.effective != defaults || v.moving || v.Engine.Version() != 0 {
		t.Fatal(v.effective)
	}
}

func TestMotionShortcutTellsHost(t *testing.T) {
	v, tt := newTester(t, "正文", 900, 400)
	var got []settings.Settings
	v.OnSettingsChange = func(s settings.Settings) { got = append(got, s) }
	tt.Key(ui.Cmd|ui.Shift, ui.KeyM)
	if v.effective != (motion.Settings{}) || len(got) != 1 || got[0].Motion.Enabled {
		t.Fatal(v.effective, got)
	}
	tt.Key(ui.Cmd, ui.KeyEqual)
	if len(got) != 2 || got[1].Typography.Size != settings.DefaultSize+1 {
		t.Fatal(got)
	}
}

// As Incipit's, the caret glides however far it goes: a new line, the
// document's end, the head of a selection, back from a selection.
func TestCaretGlidesEverywhere(t *testing.T) {
	long := strings.Repeat("书写", 15)
	v, tt := newTester(t, long+"\n"+strings.Repeat("行\n", 12)+"末", 1000, 900)
	v.Engine.Select(len(long), len(long))
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	for _, tc := range []struct {
		name string
		act  func()
	}{
		{"enter", func() { tt.Key(0, ui.KeyEnter) }},
		{"backspace joins", func() { tt.Key(0, ui.KeyBackspace) }},
		{"line start", func() { tt.Key(0, ui.KeyHome) }},
		{"document end", func() { tt.Key(ui.Cmd, ui.KeyDown) }},
		{"document start", func() { tt.Key(ui.Cmd, ui.KeyUp) }},
		{"extend", func() { tt.Key(ui.Shift, ui.KeyEnd) }},
		{"collapse", func() { tt.Key(0, ui.KeyLeft) }},
	} {
		before := v.caret.Value()
		tc.act()
		if !v.caret.Shown() || !v.caret.Moving() || v.caret.Value() != before {
			t.Fatal(tc.name, "did not glide from where it was", before, v.caret.Value())
		}
		tt.Advance(time.Second)
		tt.Frame()
		if v.caret.Moving() || v.caret.Value() == before {
			t.Fatal(tc.name, "did not arrive")
		}
	}
	// With motion off it stands where it goes at once.
	tt.Key(ui.Cmd|ui.Shift, ui.KeyM)
	tt.Key(ui.Cmd, ui.KeyDown)
	if v.caret.Moving() {
		t.Fatal("glided with motion off")
	}
}

// The caret slides at its own pace, quicker with CaretFast, and without
// the slide it is there at once; the page and the rest move as before.
func TestCaretPaces(t *testing.T) {
	const text = "hello world"
	after := func(change func(*settings.Motion)) (x float32, moving bool) {
		v, tt := newTester(t, text, 900, 400)
		c := settings.Default()
		change(&c.Motion)
		v.SetSettings(c)
		v.Engine.Select(0, 0)
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		from := v.caret.Value()[0]
		tt.Key(0, ui.KeyEnd)
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
		return v.caret.Value()[0] - from, v.caret.Moving()
	}
	smooth, smoothMoves := after(func(*settings.Motion) {})
	fast, fastMoves := after(func(m *settings.Motion) { m.CaretFast = true })
	instant, instantMoves := after(func(m *settings.Motion) { m.CaretSlide = false })
	still, stillMoves := after(func(m *settings.Motion) { m.CaretSlide, m.CaretFast = false, true })
	if !smoothMoves || !fastMoves || instantMoves || stillMoves {
		t.Fatal("moving after a frame:", smoothMoves, fastMoves, instantMoves, stillMoves)
	}
	if !(0 < smooth && smooth < fast && fast < instant) || still != instant {
		t.Fatal("how far in a frame:", smooth, fast, instant, still)
	}
}

// The caret's shape is Incipit's: two DIPs wide, 22 tall at a 17 DIP
// body, taller on a heading, 78% of it above the baseline.
func TestCaretShape(t *testing.T) {
	v, tt := newTester(t, "# 标题\nabc 正文", 800, 400)
	v.Engine.Select(len("# 标题\nab"), len("# 标题\nab"))
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	body := v.caret.Value()
	row := v.layout.rows[1]
	l, _ := row.lineAt(1)
	if body[2] != 2 || body[3] != 22 || abs(body[1]-(row.top+l.baseline-22*0.78)) > 0.01 {
		t.Fatal(body, row.top+l.baseline)
	}
	tt.Key(0, ui.KeyUp)
	tt.Advance(time.Second)
	tt.Frame()
	heading := v.caret.Value()
	if want := 22 * v.layout.rows[0].size / 17; abs(heading[3]-want) > 0.01 {
		t.Fatal(heading, want)
	}
}

// Losing the window keeps the caret where it is; coming back, it glides
// from there to wherever the selection went meanwhile.
func TestCaretKeepsItsPlaceAcrossFocus(t *testing.T) {
	v, tt := newTester(t, "一二三四五六七八九十", 800, 400)
	v.Engine.Select(0, 0)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	at := v.caret.Value()
	tt.SetFocused(false)
	tt.Frame()
	v.Engine.Select(len("一二三四五"), len("一二三四五"))
	tt.Frame()
	tt.SetFocused(true)
	if !v.caret.Moving() || v.caret.Value()[0] <= at[0] {
		t.Fatal("caret did not glide from its place", at, v.caret.Value())
	}
	tt.Advance(time.Second)
	tt.Frame()
	if v.caret.Moving() || v.caret.Value() == at {
		t.Fatal("caret did not arrive")
	}
}
