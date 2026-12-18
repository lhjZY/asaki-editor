package mygoeditor

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/lhjZY/asaki-editor"
	"github.com/lhjZY/asaki-editor/wordseg"
)

// testView is a view with a host as small as a test needs: it keeps the
// last events, as a host's log would, and answers saves at once.
type testView struct {
	*View
	recent []editor.Event
}

func segment(run string) []string {
	var out []string
	for s := range wordseg.Segments(run) {
		out = append(out, s.Text)
	}
	return out
}

func newPage(s string) *testView {
	e := editor.New(s)
	e.Segmenter = segment
	e.Select(e.Len(), e.Len())
	e.Drain()
	v := &testView{View: New(e)}
	v.OnEvent = func(ev editor.Event) {
		// A link request keeps the kind of its target, which a host's
		// opening policy goes by.
		if ev.Kind == editor.OpenLinkRequested {
			ev.Source = string(editor.LinkKindOf(ev.URL))
		}
		if ev.Kind == editor.SaveRequested {
			v.Engine.Saved(ev.Version)
		}
		ev.Insert, ev.URL = "", ""
		if len(v.recent) == 6 {
			copy(v.recent, v.recent[1:])
			v.recent = v.recent[:5]
		}
		v.recent = append(v.recent, ev)
	}
	return v
}

// host is the window's view: the editor alone.
func (v *testView) host() { v.View.View() }

func newTester(t *testing.T, s string, w, h float32) (*testView, *ui.Tester) {
	t.Helper()
	v := newPage(s)
	tt := ui.NewTester(v.host, w, h)
	v.Engine.Clock = v.ctx.Now
	tt.Frame()
	return v, tt
}

// press sends a chord this platform reads as the action, so the test runs
// the same on macOS and Windows.
func press(tt *ui.Tester, a action, shift bool) {
	keys := []ui.Key{ui.KeyLeft, ui.KeyRight, ui.KeyUp, ui.KeyDown, ui.KeyHome, ui.KeyEnd, ui.KeyPageUp, ui.KeyPageDown,
		ui.KeyBackspace, ui.KeyDelete, ui.KeyA, ui.KeyE, ui.KeyK}
	for _, mods := range []ui.Modifiers{0, ui.Alt, ui.Super, ui.Ctrl, ui.Ctrl | ui.Shift} {
		for _, k := range keys {
			if got, _ := textAction(mods, k); got == a {
				if shift {
					mods |= ui.Shift
				}
				tt.Key(mods, k)
				return
			}
		}
	}
	panic("no key for the action")
}

// clickWith clicks at p holding mods.
func clickWith(tt *ui.Tester, mods ui.Modifiers, p ui.Point) {
	tt.Press(p, mods)
	tt.Release(p)
}

func xy(p ui.Point) (float32, float32) { return p.X, p.Y }
