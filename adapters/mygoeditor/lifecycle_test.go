package mygoeditor

import (
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lhjZY/asaki-editor"
)

// mount shows v while shown is true, as a host that removes the editor
// and adds it again.
func mount(v *testView, w, h float32) (*ui.Tester, *ui.Signal[bool]) {
	shown := ui.NewSignal(true)
	tt := ui.NewTester(func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ui.Show(shown, func() { v.View.View() })
		})
	}, w, h)
	tt.Frame()
	return tt, shown
}

// bigCode is a code block past syncLimit, highlighted in the background.
func bigCode() string {
	return "```go\n" + strings.Repeat("x := 1 // 注释\n", syncLimit/15+10) + "```\n"
}

// A highlight that finished as the view went away calls the wake it took
// before: it must not reach the gone view's window.
func TestHighlightWakeAfterRemoval(t *testing.T) {
	v := newPage(bigCode())
	tt, shown := mount(v, 800, 600)
	v.highlighter.mu.Lock()
	wake := v.highlighter.wake
	v.highlighter.mu.Unlock()
	if wake == nil {
		t.Fatal("no wake while shown")
	}
	shown.Set(false)
	tt.Frame()
	wake() // as a highlight goroutine holding it would
	tt.Frame()
	v.highlighter.mu.Lock()
	left := len(v.highlighter.done) + len(v.highlighter.queued)
	v.highlighter.mu.Unlock()
	if left != 0 {
		t.Fatal("results kept for a gone view:", left)
	}
}

// Removed while composing, the view lets go of everything it held: the
// focus, the composition, the engine's notifications. Shown again, it
// starts clean and works.
func TestRemoveWhileComposingAndRemount(t *testing.T) {
	v := newPage("文字")
	tt, shown := mount(v, 800, 400)
	v.Engine.Select(len("文字"), len("文字"))
	tt.Frame()
	tt.Compose("pin yin", 7)
	tt.Frame()
	if _, ok := v.MarkedRange(); !ok || !v.Engine.Focused() {
		t.Fatal("not composing")
	}
	shown.Set(false)
	tt.Frame()
	if _, ok := v.MarkedRange(); ok {
		t.Fatal("composition outlived the view")
	}
	if v.Engine.Focused() {
		t.Fatal("engine still focused")
	}
	if v.Engine.Notify != nil || v.ctx != nil || v.el.Valid() {
		t.Fatal("view still bound")
	}
	// The host keeps editing while the view is away.
	v.Engine.Load("别处改过")
	shown.Set(true)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if tt.HasText("pin yin") || v.Engine.Text() != "别处改过" {
		t.Fatal(tt.Texts(), v.Engine.Text())
	}
	if v.Engine.Notify == nil || !v.el.Valid() {
		t.Fatal("not bound again")
	}
	v.Engine.Select(0, 0)
	tt.Frame()
	tt.Type("新")
	if v.Engine.Text() != "新别处改过" || !v.Engine.Focused() {
		t.Fatal(v.Engine.Text(), v.Engine.Focused())
	}
	// Events the host missed while away reach it once it is back.
	loaded := false
	for _, ev := range v.recent {
		loaded = loaded || ev.Source == "load"
	}
	if !loaded {
		t.Fatal("load event lost", v.recent)
	}
	if u, w, e := tt.Untracked(), tt.OwnedWrites(), tt.StaticEffects(); len(u)+len(w)+len(e) > 0 {
		t.Fatal(u, w, e)
	}
}

// A highlight still running when its mount ends is dropped, and wakes no
// one; the next mount's highlights work as before.
func TestHighlightOfEndedMountDropped(t *testing.T) {
	var h highlighter
	woke := make(chan string, 4)
	h.start(func() { woke <- "old" })
	// A job of this mount, finishing after the mount ended.
	job := codeJob{id: 1, declared: "go", body: "a := 1\n", gen: h.gen}
	h.running[1] = true
	h.stop()
	h.run(job)
	if len(woke) != 0 || h.take(1, "go", "a := 1\n", false) != nil {
		t.Fatal("ended mount's result landed")
	}
	h.start(func() { woke <- "new" })
	h.request(codeJob{id: 1, declared: "go", body: "a := 2\n"})
	select {
	case who := <-woke:
		if who != "new" || h.take(1, "go", "a := 2\n", false) == nil {
			t.Fatal(who)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no result after remount")
	}
}

// A large block shown again is highlighted again.
func TestRemountHighlightsAgain(t *testing.T) {
	v := newPage(bigCode())
	tt, shown := mount(v, 800, 600)
	shown.Set(false)
	tt.Frame()
	shown.Set(true)
	tt.Frame()
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		tt.Frame()
		if b := v.layout.rows[1].code.block; b != nil && !b.pending && len(b.lines[0]) > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("never highlighted after remount")
		}
	}
}

// Once removed, the view calls the host no more: the focus it gives up
// is told as it goes, and nothing follows, even when the host answers
// that by loading another document.
func TestNoCallbacksAfterRemoval(t *testing.T) {
	for _, loads := range []bool{false, true} {
		v := newPage("文字")
		tt, shown := mount(v, 800, 400)
		v.Focus()
		tt.Frame()
		if !v.Engine.Focused() {
			t.Fatal("not focused")
		}
		// The view lets go of its window last, so a call with none is
		// one after the removal.
		removed := func() bool { return v.ctx == nil }
		var after []string
		v.OnChange = func() {
			if removed() {
				after = append(after, "change")
			}
		}
		v.OnEvent = func(ev editor.Event) {
			if removed() {
				after = append(after, string(ev.Kind))
			}
			if ev.Kind == editor.FocusChanged && !ev.Focused && loads {
				v.Engine.Load("别的")
			}
		}
		shown.Set(false)
		tt.Frame()
		for range 3 {
			tt.Advance(100 * time.Millisecond)
			tt.Frame()
		}
		if len(after) != 0 {
			t.Fatal(loads, "after removal:", after)
		}
		if loads {
			// The load reaches the host once the view is back.
			var got []editor.EventKind
			v.OnEvent = func(ev editor.Event) { got = append(got, ev.Kind) }
			shown.Set(true)
			tt.Frame()
			tt.Frame()
			if len(got) == 0 || got[0] != editor.Changed {
				t.Fatal("load lost", got)
			}
		}
	}
}

// A large block still highlighting when the view goes is highlighted once
// it is back: nothing waits on a result the removal dropped.
func TestPendingHighlightResumesAfterRemount(t *testing.T) {
	v := newPage(bigCode())
	tt, shown := mount(v, 800, 600)
	// As the view goes mid-highlight: the block waits on a job the
	// removal then drops.
	b := v.layout.rows[1].code.block
	if b == nil {
		t.Fatal("no code block")
	}
	b.pending = true
	b.lines[0] = nil
	shown.Set(false)
	tt.Frame()
	shown.Set(true)
	tt.Frame()
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		tt.Frame()
		if b := v.layout.rows[1].code.block; b != nil && !b.pending && len(b.lines[0]) > 0 {
			break
		}
		if time.Now().After(deadline) {
			v.highlighter.mu.Lock()
			t.Fatal("still pending; running", len(v.highlighter.running), "queued", len(v.highlighter.queued), "done", len(v.highlighter.done))
		}
	}
}
