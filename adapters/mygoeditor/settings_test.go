package mygoeditor

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lhjZY/asaki-editor"
	"github.com/lhjZY/asaki-editor/settings"
	"github.com/lhjZY/asaki-editor/theme"
)

// Settings read back as set, apply on the next frame and leave the text,
// the selection and the undo history alone.
func TestSettingsApplyWithoutTouchingTheText(t *testing.T) {
	v, tt := newTester(t, "中文**加粗**", 1200, 400)
	if v.Settings() != settings.Default() {
		t.Fatal(v.Settings())
	}
	v.Engine.Select(len("中文"), len("中文"))
	v.Engine.Type("a")
	text, sel, version, left := v.Engine.Text(), v.Engine.Selection(), v.Engine.Version(), v.left
	s := settings.Default()
	s.Typography.Width, s.Typography.Size = settings.Wide, 40 // normalized to 28
	s.Motion.Enabled = false
	s.Typing.CJK.Spacing = false
	s.Markdown.Highlight = false
	v.SetSettings(s)
	tt.Frame()
	want := s.Normalize()
	if v.Settings() != want || v.typo.size != settings.MaxSize || v.reduce == false || v.Engine.Rules.Spacing {
		t.Fatal(v.Settings())
	}
	if v.left >= left || v.Engine.Text() != text || v.Engine.Selection() != sel || v.Engine.Version() != version || !v.Engine.CanUndo() {
		t.Fatal(v.left, left, v.Engine.Text(), v.Engine.Selection())
	}
	v.SetSettings(settings.Default())
	tt.Frame()
	if v.Settings() != settings.Default() || v.left != left {
		t.Fatal(v.Settings(), v.left)
	}
}

// A theme only repaints: rows reshape with its colours, the text and its
// version stay.
func TestHostTheme(t *testing.T) {
	v, tt := newTester(t, "[链接](https://example.org)", 800, 300)
	version := v.Engine.Version()
	first := v.layout.rows[0].runs[0].ink
	custom := theme.Light()
	custom.Link, _ = theme.Hex("#8E4EC6")
	v.SetTheme(&custom)
	tt.Frame()
	if v.layout.rows[0].runs[0].ink == first || v.Engine.Version() != version || v.th != custom {
		t.Fatal("theme not applied")
	}
	if styled(look{}, editor.Link, &custom, v.typo).ink != color(custom.Link) {
		t.Fatal("link colour")
	}
	v.SetTheme(nil)
	tt.Frame()
	if v.th != theme.Light() {
		t.Fatal(v.th)
	}
}

func TestFocusAndSaveEvents(t *testing.T) {
	v, tt := newTester(t, "草稿", 900, 400)
	v.Engine.Select(v.Engine.Len(), v.Engine.Len())
	tt.Type("一")
	tt.Frame()
	if !v.Engine.Modified() {
		t.Fatal("typing left the note saved")
	}
	tt.Key(ui.Cmd, ui.KeyS)
	tt.Frame()
	if v.Engine.Modified() {
		t.Fatal("save did not reach the host")
	}
	v.recent = nil
	tt.SetFocused(false)
	tt.Advance(time.Millisecond)
	tt.Frame()
	tt.Frame()
	if n := len(v.recent); n == 0 || v.recent[n-1].Kind != editor.FocusChanged || v.recent[n-1].Focused || v.Engine.Focused() {
		t.Fatal(v.recent)
	}
}
