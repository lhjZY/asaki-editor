package mygoeditor

import (
	"testing"
	"time"

	"github.com/lhjZY/asaki-editor/settings"

	"github.com/egoist/mygo/ui"
)

func TestZoomScalesProseAndHeadings(t *testing.T) {
	v, tt := newTester(t, "# 标题\n正文", 900, 500)
	before := v.layout.rows[1].height
	tt.Key(ui.Cmd, ui.KeyEqual)
	tt.Key(ui.Cmd, ui.KeyEqual)
	tt.Frame()
	if v.typo.size != 19 || v.layout.rows[1].size != 19 || v.layout.rows[0].size != 31 {
		t.Fatal(v.typo.size, v.layout.rows[1].size, v.layout.rows[0].size)
	}
	if v.layout.rows[1].height <= before {
		t.Fatal("row did not grow")
	}
	tt.Key(ui.Cmd, ui.Key0)
	tt.Frame()
	if v.typo.size != defaultSize || v.layout.rows[0].size != 28 {
		t.Fatal(v.typo.size, v.layout.rows[0].size)
	}
	for range 30 {
		tt.Key(ui.Cmd, ui.KeyMinus)
	}
	if v.typo.size != minSize {
		t.Fatal(v.typo.size)
	}
}

func TestHeadingScale(t *testing.T) {
	ty := newPage("").typo
	for level, want := range []float32{17, 28, 24, 20, 17, 17, 17} {
		if got := ty.headingSize(level); got != want {
			t.Errorf("H%d %v want %v", level, got, want)
		}
	}
}

func TestWritingWidths(t *testing.T) {
	v, tt := newTester(t, "正文", 1200, 500)
	for i, want := range []float32{320, 240, 150, 24} {
		v.typo.column = i
		tt.Frame()
		if v.left != want {
			t.Errorf("%s: left %v want %v", settings.Widths[i], v.left, want)
		}
	}
	tt.Resize(600, 500)
	v.typo.column = 1
	tt.Frame()
	if v.left != 24 {
		t.Fatal(v.left)
	}
}

// Rewrapping for a new width or size keeps the caret on the same text.
func TestRelayoutKeepsCaret(t *testing.T) {
	v, tt := newTester(t, "今天的天气很好，我们一起去河边散步，顺便买一本书。", 900, 400)
	at := len("今天的天气很好，我们")
	v.Engine.Select(at, at)
	tt.Frame()
	v.typo.column = 0
	tt.Key(ui.Cmd, ui.KeyEqual)
	tt.Frame()
	if v.Engine.Selection().Head != at {
		t.Fatal(v.Engine.Selection())
	}
	r, _, ok := v.BoundsForRange(ui.TextInputRange{Start: v.Engine.UTF16Offset(at), End: v.Engine.UTF16Offset(at)})
	if !ok || r.X <= v.left {
		t.Fatal(r, ok)
	}
}

func TestFontFamilies(t *testing.T) {
	ty := newPage("").typo
	if ty.prose() != "" || ty.mono() != "monospace" {
		t.Fatal(ty.prose(), ty.mono())
	}
	ty.cjk = "Songti SC"
	if ty.prose() != "system-ui, Songti SC" || ty.mono() != "monospace, Songti SC" {
		t.Fatal(ty.prose(), ty.mono())
	}
	ty.latin, ty.code = "Georgia", "Menlo"
	if ty.prose() != "Georgia, Songti SC" || ty.mono() != "Menlo, monospace, Songti SC" {
		t.Fatal(ty.prose(), ty.mono())
	}
}

func TestFontChoiceReshapes(t *testing.T) {
	v, tt := newTester(t, "Asaki 编辑器", 900, 400)
	old := v.layout.rows[0].text
	v.typo.latin = "Georgia"
	tt.Frame()
	if v.layout.rows[0].text == old {
		t.Fatal("font change kept the old layout")
	}
}

func TestCorrectionFlash(t *testing.T) {
	v, tt := newTester(t, "今天使用", 900, 400)
	// Breathing also asks for frames; without it only the flash does.
	v.options.CaretBreath = false
	tt.Frame()
	if tt.FrameRequested() {
		t.Fatal("idle page animates")
	}
	tt.Type("A")
	tt.Frame()
	if v.Engine.Text() != "今天使用 A" {
		t.Fatalf("%q", v.Engine.Text())
	}
	want := v.Engine.UTF16Offset(len("今天使用"))
	if v.flash.start != want || v.flash.end != want+1 {
		t.Fatal(v.flash)
	}
	if !tt.FrameRequested() {
		t.Fatal("fading flash needs frames")
	}
	tt.Type("s")
	tt.Frame()
	if v.flash.start != want {
		t.Fatal("plain typing replaced the flash", v.flash)
	}
	tt.Advance(flashHold + flashFade + 10*time.Millisecond)
	tt.Frame()
	if tt.FrameRequested() {
		t.Fatal("flash keeps animating after its fade")
	}
}
