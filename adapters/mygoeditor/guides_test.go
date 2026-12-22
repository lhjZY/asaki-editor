package mygoeditor

import (
	"image"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lhjZY/asaki-editor"
)

// put sets the caret where | stands in text, or selects between two.
func put(v *testView, tt *ui.Tester, text string) {
	a := strings.Index(text, "|")
	b := strings.LastIndex(text, "|")
	if b > a {
		b--
	}
	v.Engine.Load(strings.ReplaceAll(text, "|", ""))
	v.Engine.Select(a, b)
	tt.Frame()
}

func rest(tt *ui.Tester) {
	for range 40 {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
}

// still renders the page as it stands, without the caret's breath.
func still(v *testView, tt *ui.Tester) image.Image {
	v.activity = v.now
	tt.Frame()
	return tt.Image()
}

func sameWithin(a, b image.Image, r image.Rectangle) bool {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if a.At(x, y) != b.At(x, y) {
				return false
			}
		}
	}
	return true
}

func TestTabLeavesBeforeItIndents(t *testing.T) {
	v, tt := newTester(t, "", 800, 400)
	caret := func(want string) {
		t.Helper()
		if s, h := v.Engine.Text(), v.Engine.Selection(); h.Anchor != h.Head || s[:h.Head]+"|"+s[h.Head:] != want {
			t.Fatalf("%q at %v, want %q", s, h, want)
		}
	}
	put(v, tt, "- 一\n- （二|）")
	tt.Key(0, ui.KeyTab)
	caret("- 一\n- （二）|")
	tt.Key(ui.Shift, ui.KeyTab)
	caret("- 一\n- （二|）")
	tt.Key(0, ui.KeyTab)
	tt.Key(0, ui.KeyTab)
	caret("- 一\n  - （二）|")
	put(v, tt, "```go|\nx\n```")
	tt.Key(0, ui.KeyTab)
	caret("```go\n|x\n```")
	tt.Key(0, ui.KeyTab)
	caret("```go\n    |x\n```")

	s := v.Settings()
	s.Typing.Keys.Leave = false
	v.SetSettings(s)
	put(v, tt, "- 一\n- （二|）")
	tt.Key(0, ui.KeyTab)
	caret("- 一\n  - （二|）")
}

func TestSelectAllGrows(t *testing.T) {
	v, tt := newTester(t, "", 800, 400)
	put(v, tt, "写（一|点）\n再写")
	for _, want := range []string{"一点", "写（一点）", "写（一点）\n再写", "写（一点）\n再写"} {
		tt.Key(ui.Cmd, ui.KeyA)
		if got := v.Engine.Selected(); got != want {
			t.Fatalf("selected %q, want %q", got, want)
		}
	}
	// Chosen by name in the menu, it is all there is at once.
	put(v, tt, "写（一|点）\n再写")
	r := v.layout.caret(0)
	tt.RightClickAt(ui.Point{X: v.left + r.X + 2, Y: v.top + r.Y + r.H/2})
	if err := tt.ChooseMenuItem("全选"); err != nil {
		t.Fatal(err)
	}
	if got := v.Engine.Selected(); got != "写（一点）\n再写" {
		t.Fatalf("the menu selected %q", got)
	}
	s := v.Settings()
	s.Typing.Keys.GrowSelection = false
	v.SetSettings(s)
	put(v, tt, "写（一|点）\n再写")
	tt.Key(ui.Cmd, ui.KeyA)
	if got := v.Engine.Selected(); got != "写（一点）\n再写" {
		t.Fatalf("with growing off, selected %q", got)
	}
}

// Each hint shows at its place, in the margin for a range, and nowhere with
// the switch off, out of focus, while composing or in read-only text.
func TestGuidesShow(t *testing.T) {
	for name, text := range map[string]string{
		"leave": "一\n二（三|四五六七）八", "return": "一\n二（三）|四", "nest": "- 一\n- 二二二|", "range": "一\n|二|三",
	} {
		v, tt := newTester(t, "", 900, 300)
		put(v, tt, text)
		rest(tt)
		on := still(v, tt)
		page := on.Bounds()
		s := v.Settings()
		s.Writing.Guides = false
		v.SetSettings(s)
		rest(tt)
		off := still(v, tt)
		if sameWithin(on, off, page) {
			t.Errorf("%s: no hint", name)
		}
		margin := image.Rect(0, 0, int(v.left)-1, page.Max.Y)
		if got := !sameWithin(on, off, margin); got != (name == "range") {
			t.Errorf("%s: in the margin %v", name, got)
		}
		text := image.Rect(int(v.left), 0, page.Max.X, page.Max.Y)
		if got := !sameWithin(on, off, text); got == (name == "range") {
			t.Errorf("%s: over the text %v", name, got)
		}
	}
	hints := func(v *testView) int { return len(v.guides.shown) }
	v, tt := newTester(t, "", 900, 300)
	put(v, tt, "一（二|）")
	rest(tt)
	if hints(v) != 1 {
		t.Fatal("no hint to begin with")
	}
	tt.Compose("ni", 2)
	rest(tt)
	if hints(v) != 0 {
		t.Error("a hint while composing")
	}
	tt.Compose("", 0)
	rest(tt)
	if hints(v) != 1 {
		t.Error("no hint after composing")
	}
	tt.SetFocused(false)
	rest(tt)
	if hints(v) != 0 {
		t.Error("a hint out of focus")
	}
	tt.SetFocused(true)
	v.Engine.ReadOnly = true
	v.repaint()
	rest(tt)
	if hints(v) != 0 {
		t.Error("a hint in read-only text")
	}
}

// A hint fades in where it lands, glides as typing moves its place, and is
// gone at once when the key takes the caret there; without motion it only
// stands or not.
func TestGuidesMove(t *testing.T) {
	v, tt := newTester(t, "", 900, 300)
	step := func() { tt.Advance(16 * time.Millisecond); tt.Frame() }
	put(v, tt, "一（二|）")
	step()
	g := v.guides.shown[editor.GuideLeave]
	if g == nil || g.show.Value() >= 1 || g.x.Moving() {
		t.Fatalf("not fading in in place: %+v", g)
	}
	rest(tt)
	before := g.x.Value()
	tt.Type("三")
	step()
	step()
	if x := g.x.Value(); x <= before || x >= g.x.Target() {
		t.Fatalf("at %v, between %v and %v", x, before, g.x.Target())
	}
	rest(tt)
	if g.x.Moving() || g.show.Moving() {
		t.Fatal("never comes to rest")
	}
	tt.Key(0, ui.KeyTab)
	step()
	if v.guides.shown[editor.GuideLeave] != nil {
		t.Fatal("still shown where the caret arrived")
	}
	if v.guides.shown[editor.GuideReturn] == nil {
		t.Fatal("no way back shown")
	}
	tt.SetPreferences(ui.Preferences{ReduceMotion: true, TextScale: 1})
	rest(tt)
	tt.Key(ui.Shift, ui.KeyTab)
	tt.Frame()
	if g := v.guides.shown[editor.GuideLeave]; g == nil || g.show.Value() != 1 {
		t.Fatalf("not there at once: %+v", g)
	}
	if u := tt.OwnedWrites(); len(u) > 0 {
		t.Error(u)
	}
}

// Where Tab and Shift+Tab stand close together, their keys do not cover
// each other: Tab's cap is drawn whole beside Shift+Tab's.
func TestGuidesKeepApart(t *testing.T) {
	v, tt := newTester(t, "", 360, 300)
	put(v, tt, "- 一\n  - 二\n  - 三|")
	rest(tt)
	both := still(v, tt)
	outdent := v.guides.shown[editor.GuideOutdent]
	if outdent == nil || v.guides.shown[editor.GuideNest] == nil {
		t.Fatal("want both hints")
	}
	// The same caps with only Shift+Tab's: its own area is unchanged, and
	// Tab's shows to the right of it.
	delete(v.guides.shown, editor.GuideNest)
	v.guides.offered = v.guides.offered[1:]
	one := still(v, tt)
	top := int(v.top + outdent.y.Value() - v.scroll - capHeight + 2)
	end := 2 + int(v.capsWidth(guideKeys(editor.GuideOutdent)))
	if !sameWithin(both, one, image.Rect(0, top, end, top+capHeight-3)) {
		t.Error("Tab's cap covers Shift+Tab's")
	}
	if sameWithin(both, one, image.Rect(end, top, end+40, top+capHeight-3)) {
		t.Error("Tab's cap is hidden")
	}
}
