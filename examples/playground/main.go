// Command playground is a standalone, in-memory Asaki Editor test window:
// the editor control beside a panel of its source, settings and events.
package main

import (
	"log"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lhjZY/asaki-editor"
	"github.com/lhjZY/asaki-editor/adapters/mygoeditor"
	"github.com/lhjZY/asaki-editor/settings"
)

const markdownSample = "# 周末计划\n\n今天试试新的书写手感，顺便读一读 [Go 文档](https://go.dev/doc/)。\n\n![河边的傍晚](media/evening.png)\n\n- [x] 整理 **读书笔记**\n- [ ] 写一个小工具\n\n```go\nfunc greet(name string) string {\n    return \"你好，\" + name\n}\n```\n\n![还没有同步的照片](media/missing.png)\n\n今天写计划"

func main() {
	app := mygo.App
	app.WhenReady(func() {
		p := newPlayground(markdownSample)
		app.SetMenu(mygo.NewMenu([]*mygo.MenuItem{{Role: mygo.RoleAppMenu}, {Role: mygo.RoleEditMenu}}))
		mygo.NewWindow(mygo.WindowOptions{
			Title: "Asaki Editor Playground", Width: 960, Height: 720, MinWidth: 480, MinHeight: 320,
			Content: ui.View(p.view),
		})
	})
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}

// playground hosts one editor as an app would: it keeps the note in
// memory, answers save requests at once and logs the events.
type playground struct {
	*mygoeditor.View
	debug  *ui.Signal[bool]
	config *ui.Signal[settings.Settings]
	tick   *ui.Signal[int] // counts the view's updates, for the panel's text
	recent []editor.Event
	shelf  *shelf // the note's pictures
	ctx    *ui.Context
}

func newPlayground(text string) *playground {
	e := editor.New(text)
	e.Segmenter = segment
	e.Select(e.Len(), e.Len())
	e.Drain()
	p := &playground{View: mygoeditor.New(e), shelf: newShelf()}
	p.OnEvent = p.event
	p.OnImages = p.receive
	p.SetImages(p.shelf.images())
	return p
}

func (p *playground) event(ev editor.Event) {
	// A link request keeps the kind of its target, which a host's opening
	// policy goes by.
	if ev.Kind == editor.OpenLinkRequested {
		ev.Source = string(editor.LinkKindOf(ev.URL))
	}
	// The window keeps the note in memory: a save request is answered at
	// once, as a host does once its write ends.
	if ev.Kind == editor.SaveRequested {
		p.Engine.Saved(ev.Version)
	}
	if ev.Kind == editor.FocusChanged {
		ev.Source = map[bool]string{true: "获得", false: "失去"}[ev.Focused]
	}
	if ev.Kind == editor.ModifiedChanged {
		ev.Source = map[bool]string{true: "未保存", false: "已保存"}[ev.Modified]
	}
	ev.Insert, ev.URL = "", ""
	if len(p.recent) == 6 {
		copy(p.recent, p.recent[1:])
		p.recent = p.recent[:5]
	}
	p.recent = append(p.recent, ev)
}

// view is the window: the editor, and with ⌘D the panel beside it.
func (p *playground) view() {
	p.ctx = ui.Current()
	p.debug = ui.NewSignal(false)
	p.config = ui.NewSignal(p.Settings())
	p.tick = ui.NewSignal(0)
	p.OnChange = func() { p.tick.Update(func(n int) int { return n + 1 }) }
	p.OnSettingsChange = func(c settings.Settings) { p.config.Set(c) }
	ui.Watch(func() settings.Settings { return p.config.Get() }, func(c, _ settings.Settings) {
		if c != p.Settings() {
			p.SetSettings(c)
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyD, func() { p.debug.Set(!p.debug.Peek()) })
	ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Box().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill)).Children(func() { p.View.View() })
		ui.Show(p.debug, p.panel)
	})
}
