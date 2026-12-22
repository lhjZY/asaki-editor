package mygoeditor

import (
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lhjZY/asaki-editor"
)

// Two editors in one window share nothing: each keeps its own text,
// selection, history and events, and the one closed lets go.
func TestTwoViewsAndClosing(t *testing.T) {
	a, b := newPage("甲"), newPage("乙")
	second := ui.NewSignal(true)
	tt := ui.NewTester(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ui.Box().Style(s.Width(400), s.Height(s.Fill)).Children(func() { a.View.View() })
			ui.Show(second, func() {
				ui.Box().Style(s.Width(400), s.Height(s.Fill)).Children(func() { b.View.View() })
			})
		})
	}, 800, 400)
	tt.Frame()
	tt.ClickAt(ui.Point{X: 200, Y: 60})
	tt.Type("一")
	tt.ClickAt(ui.Point{X: 600, Y: 60})
	tt.Type("二")
	if a.Engine.Text() != "甲一" || b.Engine.Text() != "乙二" {
		t.Fatal(a.Engine.Text(), b.Engine.Text())
	}
	tt.Command("undo")
	if a.Engine.Text() != "甲一" || b.Engine.Text() != "乙" {
		t.Fatal("undo reached the other editor", a.Engine.Text(), b.Engine.Text())
	}
	for _, ev := range a.recent {
		if ev.Kind == editor.Changed && ev.Version > 1 {
			t.Fatal("events crossed", a.recent)
		}
	}
	second.Set(false)
	tt.Frame()
	if b.el.Valid() || b.ctx != nil {
		t.Fatal("closed view kept its element")
	}
	b.Engine.Load("外部")
	tt.Frame()
	if a.Engine.Text() != "甲一" {
		t.Fatal(a.Engine.Text())
	}
}

func TestReadOnly(t *testing.T) {
	v, tt := newTester(t, "只读 **文字**", 800, 400)
	v.Engine.ReadOnly = true
	tt.Type("改")
	tt.Key(ui.Cmd, ui.KeyB)
	tt.Key(0, ui.KeyBackspace)
	tt.Command("paste")
	if v.Engine.Text() != "只读 **文字**" || v.Engine.Version() != 0 {
		t.Fatal(v.Engine.Text())
	}
	tt.Command("selectAll")
	tt.Command("copy")
	if tt.Clipboard() != "只读 **文字**" {
		t.Fatal(tt.Clipboard())
	}
	if v.Command("cut", false) || v.Command("paste", false) || !v.Command("copy", false) {
		t.Fatal("menu offers edits")
	}
	tt.Key(ui.Cmd, ui.KeyK)
	if v.linkOpen.Peek() {
		t.Fatal("link dialog opened")
	}
}

func TestEmbeddedMargins(t *testing.T) {
	v, tt := newTester(t, "正文", 300, 200)
	if v.left != 24 || v.top != 54 {
		t.Fatal(v.left, v.top)
	}
	v.Embedded = true
	v.Engine.Select(0, 0)
	tt.Frame()
	tt.Frame()
	if v.left != 12 || v.top != 8 {
		t.Fatal(v.left, v.top)
	}
}

// A host's key handler sees keys first and can take them from the editor.
func TestHostShortcuts(t *testing.T) {
	v, tt := newTester(t, "文字", 800, 400)
	var took int
	v.OnKey = func(ev ui.KeyEvent) bool {
		if ev.Mods == ui.Cmd && ev.Key == ui.KeyB {
			took++
			return true
		}
		return false
	}
	tt.Command("selectAll")
	tt.Key(ui.Cmd, ui.KeyB)
	tt.Key(ui.Cmd, ui.KeyI)
	if took != 1 || v.Engine.Text() != "*文字*" {
		t.Fatal(took, v.Engine.Text())
	}
}

func TestHostScrollAndLoad(t *testing.T) {
	v, tt := newTester(t, strings.Repeat("一行\n", 80), 600, 300)
	v.Engine.Select(0, 0)
	tt.Frame()
	v.SetScrollOffset(400)
	tt.Frame()
	if v.ScrollOffset() != 400 || v.Engine.Selection().Head != 0 {
		t.Fatal(v.ScrollOffset())
	}
	v.RevealCaret()
	tt.Frame()
	tt.Advance(time.Second)
	if v.ScrollOffset() != 0 {
		t.Fatal(v.ScrollOffset())
	}
	// A document loaded from outside reaches the host as a load.
	v.recent = nil
	v.Engine.Load("# 新的")
	tt.Frame()
	if len(v.recent) == 0 || v.recent[0].Kind != editor.Changed || v.recent[0].Source != "load" || v.layout.rows[0].line.Kind != editor.Heading {
		t.Fatal(v.recent)
	}
}

// The view reads and writes signals where MyGo expects it to: reads in
// bindings, writes in handlers.
func TestSignalsUsedAsMyGoExpects(t *testing.T) {
	v, tt := newTester(t, goBlockWithLink, 800, 400)
	p := pointAt(t, v, strings.Index(goBlockWithLink, "func"))
	tt.MoveTo(ui.Point{X: p.X + 20, Y: p.Y})
	tt.Frame()
	tt.Command("selectAll")
	tt.Type("文字")
	tt.Key(ui.Shift, ui.KeyLeft)
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if u, w, e := tt.Untracked(), tt.OwnedWrites(), tt.StaticEffects(); len(u)+len(w)+len(e) > 0 {
		t.Fatal(u, w, e)
	}
}

const goBlockWithLink = "[文档](https://go.dev)\n```\npackage main\n\nfunc main() {\n}\n```\n"

// The selection keeps the theme's opacity once: painted over the page it
// is a visible blue, not a trace of one.
func TestSelectionIsVisible(t *testing.T) {
	v, tt := newTester(t, "选中这几个字", 600, 200)
	tt.Command("selectAll")
	tt.Advance(time.Second)
	tt.Frame()
	r, _, ok := v.BoundsForRange(ui.TextInputRange{Start: 0, End: 1})
	if !ok {
		t.Fatal("no bounds")
	}
	// Sample just above the glyphs, inside the selection.
	c := tt.Image().At(int(r.X+1), int(r.Y+1))
	red, _, blue, _ := c.RGBA()
	if blue < red || blue-red < 0x0c00 {
		t.Fatalf("selection barely tinted: %v", c)
	}
}

// The host hears each input once: one OnChange after its events, each
// event once. A save it finishes later, outside any input, reaches it
// too, as ModifiedChanged.
func TestHostHearsEachChangeOnce(t *testing.T) {
	v, tt := newTester(t, "文字", 800, 400)
	v.Engine.Select(len("文字"), len("文字"))
	tt.Frame()
	var changes int
	var events []editor.EventKind
	v.OnChange = func() { changes++ }
	var pending uint64
	v.OnEvent = func(ev editor.Event) {
		events = append(events, ev.Kind)
		if ev.Kind == editor.SaveRequested {
			pending = ev.Version // written later, as a real save is
		}
	}
	step := func(name string, want int, act func()) {
		t.Helper()
		changes, events = 0, nil
		act()
		tt.Frame()
		tt.Frame()
		if changes != want {
			t.Fatalf("%s: OnChange %d times, want %d (events %v)", name, changes, want, events)
		}
		seen := map[editor.EventKind]bool{}
		for _, k := range events {
			if seen[k] && k != editor.SelectionChanged {
				t.Fatalf("%s: %s twice: %v", name, k, events)
			}
			seen[k] = true
		}
	}
	step("type", 1, func() { tt.Type("一") })
	step("arrow", 1, func() { tt.Key(0, ui.KeyLeft) })
	step("compose", 1, func() { tt.Compose("ni", 2) })
	step("commit", 1, func() { tt.Type("你") })
	step("save request", 1, func() { tt.Key(ui.Cmd, ui.KeyS) })
	step("save finished", 1, func() { v.Engine.Saved(pending) })
	if len(events) != 1 || events[0] != editor.ModifiedChanged || v.Engine.Modified() {
		t.Fatal(events)
	}
	step("load", 1, func() { v.Engine.Load("新") })
	step("nothing", 0, func() {})
}

// A sample draws as if it had the focus and follows what the host plays,
// while the keyboard and the pointer stay with the page around it.
func TestSample(t *testing.T) {
	v := newPage("写（一）")
	v.Sample, v.Embedded = true, true
	v.Engine.Select(len("写（一"), len("写（一"))
	field := ui.NewSignal("")
	tt := ui.NewTester(func() {
		ui.Column().Children(func() {
			ui.TextInput(field).AutoFocus()
			ui.Box().Style(s.Width(400), s.Height(48)).Children(v.host)
		})
	}, 400, 200)
	rest(tt)
	if v.guides.shown[editor.GuideLeave] == nil || !v.focused {
		t.Fatal("not drawn as focused")
	}
	tt.Type("外")
	tt.Key(0, ui.KeyBackspace)
	tt.Type("面")
	x, y := v.el.LocalToWindow(20, 20)
	tt.ClickAt(ui.Point{X: x, Y: y})
	if field.Peek() != "面" || v.Engine.Text() != "写（一）" || v.Engine.Selection().Head != len("写（一") {
		t.Fatalf("the page has %q, the sample %q at %v", field.Peek(), v.Engine.Text(), v.Engine.Selection())
	}
	v.Engine.Leave()
	rest(tt)
	if v.guides.shown[editor.GuideReturn] == nil {
		t.Fatal("does not follow the host")
	}
	tt.SetWindowActive(false)
	rest(tt)
	if len(v.guides.shown) != 0 {
		t.Fatal("shows hints with its window behind")
	}
	if u := tt.OwnedWrites(); len(u) > 0 {
		t.Error(u)
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Error(u)
	}
}
