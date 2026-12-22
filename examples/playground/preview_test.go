package main

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// The optional preview uses only fixture content and MyGo's headless renderer.
func TestPreview(t *testing.T) {
	path := os.Getenv("EDITOR_PREVIEW")
	if path == "" {
		t.Skip("set EDITOR_PREVIEW to write a PNG")
	}
	v := newPlayground("# 第一天\n今天写**计划**，试试 *斜体* 和 [链接](https://example.org)。\n\n- [ ] 读一篇文章")
	tt := ui.NewTester(v.view, 1024, 560)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyD)
	tt.Key(0, ui.KeyEnter)
	tt.Type("写下想法")
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err = png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}

// TestMotionPreview captures real view frames against the tester's clock.
// The caller supplies an empty directory so normal tests never write images.
func TestMotionPreview(t *testing.T) {
	dir := os.Getenv("EDITOR_FRAMES")
	if dir == "" {
		t.Skip("set EDITOR_FRAMES to capture motion")
	}
	v := newPlayground("雨后散步\n今天想沿着河边走一走，看看 **新开的书店**。\n\n带上相机，记得充电。")
	v.Engine.Select(0, 0)
	tt := ui.NewTester(v.view, 600, 284)
	tt.Frame()
	for i := 0; i < 210; i++ {
		switch i {
		case 12:
			tt.Type("#")
		case 18:
			tt.Type(" ")
		case 47:
			pos := strings.Index(v.Engine.Text(), "开的书店")
			v.Engine.Select(pos, pos)
		case 65, 69, 73, 77:
			tt.Key(0, ui.KeyRight)
		case 84, 88:
			tt.Key(0, ui.KeyRight)
		case 107:
			pos := strings.Index(v.Engine.Text(), "相机")
			v.Engine.Select(pos, pos)
		case 114, 120:
			tt.Key(ui.Shift, ui.KeyRight)
		case 140:
			tt.Key(ui.Cmd, ui.KeyB)
		case 156:
			tt.Key(0, ui.KeyRight)
		case 161, 165:
			tt.Key(0, ui.KeyRight)
		}
		tt.Frame()
		name := filepath.Join(dir, fmt.Sprintf("%04d.png", i))
		f, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			t.Fatal(err)
		}
		err = png.Encode(f, tt.Image())
		if closeErr := f.Close(); closeErr != nil {
			t.Fatal(closeErr)
		}
		if err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second / 30)
	}
	if v.Engine.Text() != "# 雨后散步\n今天想沿着河边走一走，看看 **新开的书店**。\n\n带上**相机**，记得充电。" {
		t.Fatal(v.Engine.Text())
	}
}

// TestMarkdownPreview renders the same sample with the toolbar, link dialog
// and debug controls. Source and window state never come from a user file.
func TestMarkdownPreview(t *testing.T) {
	dir := os.Getenv("EDITOR_MARKDOWN_PREVIEW")
	if dir == "" {
		t.Skip("set EDITOR_MARKDOWN_PREVIEW to save interaction states")
	}
	v := newPlayground(markdownSample)
	v.Engine.Select(0, 0)
	tt := ui.NewTester(v.view, 960, 620)
	tt.Frame()
	capture := func(name string) {
		t.Helper()
		tt.Advance(380 * time.Millisecond)
		tt.Frame()
		f, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		if err = png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
		if err = f.Close(); err != nil {
			t.Fatal(err)
		}
	}
	i := strings.Index(markdownSample, "书写手感")
	a, b := pointAt(t, v, i), pointAt(t, v, i+len("书写手感"))
	tt.Press(a, 0)
	tt.MoveTo(b)
	tt.Release(b)
	capture("markdown")
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	pos := strings.Index(markdownSample, "文档")
	p := pointAt(t, v, pos)
	tt.MoveTo(p)
	capture("hover")
	tt.ClickAt(p)
	tt.Key(ui.Cmd, ui.KeyK)
	capture("link")
	tt.Key(0, ui.KeyEscape)
	tt.Key(ui.Cmd, ui.KeyD)
	capture("debug")
}

// TestImagePreview renders pictures as read, missing, selected, with the
// caret beside one and with a drop under way, in light and dark.
func TestImagePreview(t *testing.T) {
	dir := os.Getenv("EDITOR_IMAGE_PREVIEW")
	if dir == "" {
		t.Skip("set EDITOR_IMAGE_PREVIEW to save pictures of pictures")
	}
	const text = "# 傍晚\n沿着河边走了一段。\n![河边的傍晚](media/evening.png)\n拍得还不错。\n![还没有同步的照片](media/missing.png)\n![](media/gone.png)\n回家。"
	for _, dark := range []bool{false, true} {
		v := newPlayground(text)
		tt := ui.NewTester(v.view, 820, 980)
		tt.SetDark(dark)
		tt.SetScale(2)
		tt.Frame()
		capture := func(name string) {
			t.Helper()
			if dark {
				name += "-dark"
			}
			f, err := os.Create(filepath.Join(dir, name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			if err = png.Encode(f, tt.Image()); err != nil {
				t.Fatal(err)
			}
			if err = f.Close(); err != nil {
				t.Fatal(err)
			}
		}
		capture("waiting")
		// The view reads in the background; give it its time.
		for range 200 {
			time.Sleep(5 * time.Millisecond)
			tt.Advance(16 * time.Millisecond)
			tt.Frame()
		}
		capture("read")
		at := strings.Index(text, "![河")
		end := at + strings.Index(text[at:], "\n")
		after := pointAt(t, v, end)
		tt.ClickAt(ui.Point{X: after.X + 200, Y: after.Y - 100})
		tt.Frame()
		capture("selected")
		tt.Key(0, ui.KeyRight)
		tt.Advance(400 * time.Millisecond)
		tt.Frame()
		tt.Frame()
		capture("after")
		tt.DragFiles(ui.Point{X: 400, Y: after.Y + 20})
		tt.Frame()
		capture("drop")
	}
}

func pointAt(t *testing.T, v *playground, offset int) ui.Point {
	t.Helper()
	index := v.Engine.UTF16Offset(offset)
	rect, _, ok := v.BoundsForRange(ui.TextInputRange{Start: index, End: index})
	if !ok {
		t.Fatalf("offset %d outside viewport", offset)
	}
	return ui.Point{X: rect.X, Y: rect.Y + rect.H/2}
}

// TestGuidesPreview writes the key hints as they stand, light and dark, to
// the empty directory the caller supplies.
func TestGuidesPreview(t *testing.T) {
	dir := os.Getenv("EDITOR_GUIDES")
	if dir == "" {
		t.Skip("set EDITOR_GUIDES to write PNGs")
	}
	const list = "今天要做的事\n- 早上\n  - 读一篇文章\n  - 写下感想\n- 晚上"
	const note = "# 第一天\n今天写（一点**计划**）再出门。\n\n- 带上相机\n- 记得充电\n\n明天见。"
	for name, scene := range map[string]struct {
		text, from, to string
		width          float32
	}{
		"nest":    {list, "写下感想", "", 760},
		"narrow":  {list, "写下感想", "", 360},
		"leave":   {note, "计划", "", 760},
		"return":  {note, "**计划**", "", 760},
		"select":  {note, "带上相机", "带上相机", 860},
		"heading": {note, "第一", "第一", 520},
		"tight":   {note, "带上", "带上", 360},
		"fence":   {"代码\n```go\nfunc main() {}\n```\n完", "```go", "", 760},
	} {
		for _, dark := range []bool{false, true} {
			v := newPlayground(scene.text)
			tt := ui.NewTester(v.view, scene.width, 360)
			tt.SetDark(dark)
			tt.SetScale(2)
			tt.Frame()
			from := strings.Index(scene.text, scene.from)
			to := from + len(scene.from)
			if scene.to == "" {
				from = to
			}
			v.Engine.Select(from, to)
			for range 40 {
				tt.Advance(16 * time.Millisecond)
				tt.Frame()
			}
			f, err := os.Create(filepath.Join(dir, fmt.Sprintf("%s-%v.png", name, map[bool]string{false: "light", true: "dark"}[dark])))
			if err != nil {
				t.Fatal(err)
			}
			err = png.Encode(f, tt.Image())
			f.Close()
			if err != nil {
				t.Fatal(err)
			}
		}
	}
}
