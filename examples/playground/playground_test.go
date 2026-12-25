package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/lhjZY/asaki-editor/settings"
)

func newTester(t *testing.T, text string, w, h float32) (*playground, *ui.Tester) {
	t.Helper()
	p := newPlayground(text)
	tt := ui.NewTester(p.view, w, h)
	tt.Frame()
	return p, tt
}

// openPanel shows the panel, as ⌘D does.
func openPanel(t *testing.T, tt *ui.Tester) {
	t.Helper()
	tt.Key(ui.Cmd, ui.KeyD)
	tt.Frame()
	if !tt.HasText("最近事件") {
		t.Fatal("⌘D did not open the panel")
	}
}

func TestPanelShowsComposition(t *testing.T) {
	p, tt := newTester(t, "- 项", 900, 500)
	openPanel(t, tt)
	p.Focus()
	tt.Frame()
	tt.Compose("ni hao", 6)
	tt.Frame()
	if !tt.HasText(`组字   "ni hao"   3 → 9`) {
		t.Fatal(tt.Texts())
	}
	tt.Type("你好")
	tt.Frame()
	if tt.HasText(`组字   "ni hao"   3 → 9`) {
		t.Fatal("composition line stayed")
	}
}

func TestPanelShowsSaveState(t *testing.T) {
	p, tt := newTester(t, "草稿", 900, 500)
	openPanel(t, tt)
	p.Focus()
	tt.Type("一")
	tt.Frame()
	if !tt.HasText("原文   v1   未保存") {
		t.Fatal(tt.Texts())
	}
	tt.Key(ui.Cmd, ui.KeyS)
	tt.Frame()
	if !tt.HasText("原文   v1   已保存") {
		t.Fatal(tt.Texts())
	}
}

func TestMotionSwitches(t *testing.T) {
	p, tt := newTester(t, "正文", 900, 1200)
	openPanel(t, tt)
	if err := tt.Click("光标呼吸"); err != nil {
		t.Fatal(err)
	}
	if m := p.Settings().Motion; m.CaretBreath || !m.CaretSlide {
		t.Fatal(m)
	}
	// The shortcut turns motion off in the view; the panel follows.
	p.Focus()
	tt.Key(ui.Cmd|ui.Shift, ui.KeyM)
	tt.Frame()
	if p.Settings().Motion.Enabled || p.config.Peek().Motion.Enabled {
		t.Fatal("⇧⌘M did not reach the panel")
	}
	if err := tt.Click("书写动效   ⇧⌘M"); err != nil {
		t.Fatal(err)
	}
	if m := p.Settings().Motion; !m.Enabled || m.CaretBreath {
		t.Fatal(m)
	}
}

func TestTypingSwitches(t *testing.T) {
	p, tt := newTester(t, "", 1100, 1600)
	openPanel(t, tt)
	p.Focus()
	for _, r := range "他说," {
		tt.Type(string(r))
	}
	if p.Engine.Text() != "他说，" {
		t.Fatalf("%q", p.Engine.Text())
	}
	if err := tt.Click("全角标点"); err != nil {
		t.Fatal(err)
	}
	if p.Engine.Rules.FullWidth {
		t.Fatal("switch did not turn full-width punctuation off")
	}
	p.Focus()
	tt.Type(",")
	if p.Engine.Text() != "他说，," {
		t.Fatalf("%q", p.Engine.Text())
	}
	// Turning a group off disables its items but keeps their values.
	if err := tt.Click("西文排版"); err != nil {
		t.Fatal(err)
	}
	tt.Click("省略号与破折号")
	if p.Engine.Rules.Western || !p.Engine.Rules.Symbols {
		t.Fatal(p.Engine.Rules)
	}
}

func TestPendingDeletionEndsWithSettingChange(t *testing.T) {
	p := newPlayground("")
	c := settings.Default()
	c.Typing.Deletion.Enabled, c.Typing.Deletion.EmptyPair = true, true
	p.SetSettings(c)
	tt := ui.NewTester(p.view, 1100, 1600)
	tt.Frame()
	tt.Type("(")
	tt.Key(0, ui.KeyBackspace)
	if _, ok := p.Engine.PendingDeletion(); !ok || p.Engine.Text() != "()" {
		t.Fatal("no pending deletion", p.Engine.Text())
	}
	openPanel(t, tt)
	tt.Click("全角标点")
	if _, ok := p.Engine.PendingDeletion(); ok {
		t.Fatal("pending deletion survived a setting change")
	}
	p.Focus()
	tt.Key(0, ui.KeyBackspace)
	if p.Engine.Text() != "()" {
		t.Fatalf("backspace after the change should ask again: %q", p.Engine.Text())
	}
}

func TestRestoreDefaults(t *testing.T) {
	p := newPlayground("文字")
	c := settings.Default()
	c.Motion.Markers = false
	c.Typography.Width = settings.Full
	c.Typing.CJK.Enabled = false
	p.SetSettings(c)
	tt := ui.NewTester(p.view, 1000, 1600)
	tt.Frame()
	openPanel(t, tt)
	if err := tt.Click("恢复默认设置"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if p.Settings() != settings.Default() {
		t.Fatal(p.Settings())
	}
}

const goBlock = "```\npackage main\n\nfunc main() {\n}\n```\n"

// The code controls stay over the editor, clear of the panel beside it.
func TestCodeControlsClearPanel(t *testing.T) {
	for _, panel := range []bool{false, true} {
		p, tt := newTester(t, goBlock, 1000, 400)
		if panel {
			openPanel(t, tt)
		}
		u := p.Engine.UTF16Offset(len("```\npackage main\n\nfu"))
		r, _, ok := p.BoundsForRange(ui.TextInputRange{Start: u, End: u})
		if !ok {
			t.Fatal("code not visible")
		}
		tt.MoveTo(ui.Point{X: r.X + 20, Y: r.Y + r.H/2})
		tt.Frame()
		c, ok := tt.Find("复制代码")
		if !ok {
			t.Fatal(panel, tt.Texts())
		}
		editor := p.Element().Bounds()
		if c.X+c.W > editor.X+editor.W || c.X < editor.X {
			t.Fatalf("panel %v: control at %v, editor at %v", panel, c, editor)
		}
	}
}

// The panel reads and writes signals where MyGo expects it to.
func TestSignalsUsedAsMyGoExpects(t *testing.T) {
	p, tt := newTester(t, "正文", 1000, 1500)
	openPanel(t, tt)
	tt.Click("光标呼吸")
	tt.Click("全角标点")
	p.Focus()
	tt.Key(ui.Cmd, ui.KeyEqual)
	tt.Click("恢复默认设置")
	tt.Frame()
	if u, w, e := tt.Untracked(), tt.OwnedWrites(), tt.StaticEffects(); len(u)+len(w)+len(e) > 0 {
		t.Fatal(u, w, e)
	}
}
