// Command embed places the editor control in a page of an app's own, as
// a consumer of the module would: a read-only reference beside a note,
// and a line that follows the note's state.
package main

import (
	"fmt"
	"log"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lhjZY/asaki-editor"
	"github.com/lhjZY/asaki-editor/adapters/mygoeditor"
	"github.com/lhjZY/asaki-editor/settings"
)

func main() {
	app := mygo.App
	app.WhenReady(func() {
		page := newPage("# 参考\n\n这一栏只读，可以选中和拷贝。", "# 笔记\n\n")
		app.SetMenu(mygo.NewMenu([]*mygo.MenuItem{{Role: mygo.RoleAppMenu}, {Role: mygo.RoleEditMenu}}))
		mygo.NewWindow(mygo.WindowOptions{
			Title: "Asaki Editor", Width: 960, Height: 640, MinWidth: 560, MinHeight: 320,
			Content: ui.View(page.view),
		})
	})
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}

// page is the app's own: two editors and a status line it keeps.
type page struct {
	reference, note *mygoeditor.View
	status          *ui.Signal[string]
	saved           string // what the app last wrote, kept in memory here
}

func newPage(reference, note string) *page {
	r := editor.New(reference)
	r.ReadOnly = true
	n := editor.New(note)
	n.Select(n.Len(), n.Len())
	p := &page{reference: mygoeditor.New(r), note: mygoeditor.New(n)}
	c := settings.Default()
	c.Typography.Width = settings.Full
	p.reference.SetSettings(c)
	p.reference.Embedded = true
	p.note.Embedded = true
	p.note.OnEvent = p.event
	return p
}

func (p *page) event(ev editor.Event) {
	switch ev.Kind {
	case editor.SaveRequested:
		// The text as the save was asked for: by now the note may hold
		// more, or another document.
		p.saved = ev.Text
		p.note.Engine.Saved(ev.Version)
	case editor.OpenLinkRequested:
		return // this page opens no links
	}
	state := "已保存"
	if p.note.Engine.Modified() {
		state = "未保存"
	}
	p.status.Set(fmt.Sprintf("%d 字   %s", len([]rune(p.note.Engine.Text())), state))
}

func (p *page) view() {
	p.status = ui.NewSignal("")
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Box().Style(s.Width(s.Percent(40)), s.Height(s.Fill)).Children(func() { p.reference.View() })
			ui.Box().Style(s.Grow(1), s.Height(s.Fill)).Children(func() { p.note.View() })
		})
		ui.Text(p.status).Style(s.FontSize(12), s.Padding(6, 12), s.TextColor(s.Palette.TextMuted))
	})
	p.note.Focus()
}
