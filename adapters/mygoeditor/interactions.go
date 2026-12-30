package mygoeditor

import (
	"math"
	"strings"
	"time"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lhjZY/asaki-editor"
	"github.com/lhjZY/asaki-editor/theme"
)

// offer names the text an action was offered on: the engine, its version
// and its selection. A dialog or menu stays open while the host may load
// another document, edit, or swap the engine; what it offered then finds
// the text changed and does nothing.
type offer struct {
	engine    *editor.Editor
	version   uint64
	selection editor.Selection
}

func (v *View) offer() offer {
	return offer{v.Engine, v.Engine.Version(), v.Engine.Selection()}
}

// current reports the document and its text are still those o was
// offered on; holds, that the selection is too.
func (v *View) current(o offer) bool {
	return o.engine == v.Engine && o.version == v.Engine.Version()
}

func (v *View) holds(o offer) bool {
	return v.current(o) && o.selection == v.Engine.Selection()
}

type linkDialog struct {
	existing, empty bool
	at              offer
}

func (v *View) editLink() bool {
	d, ok := v.Engine.LinkDraft()
	if !ok || v.linkOpen == nil {
		return false
	}
	v.closeToolbar()
	sel := v.Engine.Selection()
	v.link = linkDialog{existing: d.URL != "", empty: sel.Anchor == sel.Head, at: v.offer()}
	v.linkLabel.Set(d.Label)
	v.linkURL.Set(d.URL)
	v.linkOpen.Set(true)
	return true
}

// linkEditor is the dialog ⌘K opens to add or edit a link. It applies to
// the text it opened on; were that to change, it closes.
func (v *View) linkEditor() {
	ui.Dialog(v.linkOpen, func(panel ui.Element) {
		d := v.link
		title := says("addLink")
		if d.existing {
			title = says("editLink")
		}
		valid := func() bool { return editor.ValidLink(v.linkLabel.Get(), v.linkURL.Get()) }
		submit := func() {
			if !editor.ValidLink(v.linkLabel.Peek(), v.linkURL.Peek()) {
				return
			}
			if v.holds(d.at) {
				v.Engine.SetLink(v.linkLabel.Peek(), v.linkURL.Peek())
			}
			v.linkOpen.Set(false)
		}
		panel.Children(func() {
			ui.Column().Style(s.Gap(10)).Children(func() {
				ui.Text(title).Style(s.FontSize(16), s.FontWeight(600))
				label := ui.TextInput(v.linkLabel).Placeholder(says("linkText")).OnSubmit(submit)
				label.Label(says("linkText")).Style(s.Width(300))
				address := ui.TextInput(v.linkURL).Placeholder(says("linkAddress")).OnSubmit(submit)
				address.Label(says("linkAddress")).Style(s.Width(300))
				if d.empty && !d.existing {
					label.AutoFocus()
				} else {
					address.AutoFocus()
				}
				problem := func() string { return addressProblem(v.linkURL.Get()) }
				ui.Show(func() bool { return problem() != "" }, func() {
					ui.Text(problem).Style(s.FontSize(13), s.TextColor(color(v.th.Error)))
				})
				ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
					if d.existing {
						ui.Button(says("removeLink")).OnClick(func() {
							if v.holds(d.at) {
								v.Engine.RemoveLink()
							}
							v.linkOpen.Set(false)
						})
					}
					ui.Box().Style(s.Grow(1))
					ui.Button(says("cancel")).OnClick(func() { v.linkOpen.Set(false) })
					ui.Button(says("ok")).Disabled(func() bool { return !valid() }).OnClick(submit)
				})
			})
		})
	})
	ui.Watch(func() bool { return v.linkOpen.Get() }, func(open, was bool) {
		if was && !open {
			v.Focus()
			v.changed()
		}
	})
}

// Only the painted part of a link is interactive. Nearest-caret lookup alone
// would make the entire trailing whitespace of a line clickable.
func (v *View) target(x, y float32) (rowIndex, linkOffset int, task bool) {
	if v.layout == nil {
		return -1, -1, false
	}
	p := ui.Point{X: x - v.left, Y: y - v.top + v.scroll}
	i := v.layout.rowAt(v.layout.indexAt(p))
	row := v.layout.rows[i]
	p.Y -= row.top
	if p.Y < 0 || p.Y >= row.height {
		return -1, -1, false
	}
	t := row.task
	if t.W > 0 && p.X >= t.X-2 && p.X < t.X+t.W+2 && p.Y >= t.Y-2 && p.Y < t.Y+t.H+2 {
		return i, -1, true
	}
	for _, s := range row.line.Spans {
		if s.Kind != editor.Link {
			continue
		}
		start := row.line.Start + s.Content
		a := v.visual(v.Engine.UTF16Offset(start)) - row.start
		b := v.visual(v.Engine.UTF16Offset(row.line.Start+s.End)) - row.start
		for _, r := range row.rects(ui.TextInputRange{Start: a, End: b}) {
			if p.X >= r.X && p.X < r.X+r.W && p.Y >= r.Y && p.Y < r.Y+r.H {
				return i, start, false
			}
		}
	}
	return i, -1, false
}

// overlay is what floats over the text, as of the last input or frame:
// the toolbar over a selection and the controls of the code block under
// the pointer. Its positions are in the view's box.
type overlay struct {
	toolbar, more            bool
	left, top, width, height float32
	strong, emphasis, code   bool // which formats the toolbar can apply
	link                     bool
	fence                    int // the fence row of the code controls, -1 for none
	fenceID                  uint64
	codeRight, codeTop       float32
	language                 string
	copied                   bool
	// Where the link under the pointer goes, shown below the pointer.
	preview            string
	previewX, previewY float32
	previewW           float32
}

// syncOverlay brings the overlay up to date. Handlers call it after the
// view changes; paint posts it while the text scrolls or moves.
func (v *View) syncOverlay() {
	if v.overlay != nil {
		v.overlay.Set(v.currentOverlay())
	}
}

func (v *View) currentOverlay() overlay {
	o := overlay{fence: -1}
	e := v.Engine
	sel := e.Selection()
	composing := v.composing()
	// The toolbar acts on the text and selection it opened over: were
	// those to change, as when the host loads another document, it closes.
	if !v.focused || composing || sel.Anchor == sel.Head || !v.writing.toolbar || !v.holds(v.toolbarAt) {
		v.closeToolbar()
	}
	if v.layout == nil || v.dragging || composing || v.linkOpen.Peek() {
		return o
	}
	if !v.toolbarOpen {
		if !v.pointerIn && !v.onControls || !v.active {
			return o
		}
		x, y := v.pointerAt.X, v.pointerAt.Y
		index, at, _ := v.target(x, y)
		if index < 0 {
			return o
		}
		if k := v.layout.rows[index].line.Kind; k != editor.CodeBlock && k != editor.Fence {
			if link, ok := e.LinkAt(at); ok && at >= 0 && v.pointerIn {
				o.preview = shortURL(link.URL, 64)
				o.previewW = min(v.width-16, 420)
				o.previewY = y + 19
				if o.previewY+32 > v.height {
					o.previewY = y - 42
				}
				o.previewX = max(8, min(v.width-o.previewW-8, x-12))
			}
			return o
		}
		for index > 0 && v.layout.rows[index].line.Kind == editor.CodeBlock {
			index--
		}
		row := v.layout.rows[index]
		if row.line.Kind != editor.Fence || index+1 >= len(v.layout.rows) || v.layout.rows[index+1].line.Kind != editor.CodeBlock {
			return o
		}
		top := v.top + row.top - v.scroll + (row.height-24)/2
		if top < 0 || top+24 >= v.height || row.text.Width+180 >= v.width-2*v.left {
			return o
		}
		o.fence, o.fenceID = index, row.line.ID
		o.codeRight, o.codeTop = v.left-6, top
		o.language = row.line.Language
		o.copied = v.copied == row.line.ID && v.now.Sub(v.copiedAt) < copiedFor
		return o
	}
	// Anchor to the logical range, independent of the animated highlight.
	v.prepare(v.width, v.height)
	r := v.Selection().Range
	r.Start, r.End = v.visual(r.Start), v.visual(r.End)
	boxes := v.layout.selectionRects(r, v.scroll-v.top, v.scroll-v.top+v.height)
	if len(boxes) == 0 {
		return o
	}
	first, last := boxes[0], boxes[len(boxes)-1]
	w, h := min(244, v.width-12), float32(38)
	if v.moreOpen {
		h = 70
	}
	if w < 198 {
		return o
	}
	left := min(v.width-w-6, max(6, v.left+first.X+(first.W-w)/2))
	top := v.top + first.Y - v.scroll - h - 6
	if top < 4 {
		top = v.top + last.Y + last.H - v.scroll + 6
	}
	if top+h > v.height-4 {
		return o
	}
	_, linkable := e.LinkDraft()
	return overlay{
		toolbar: true, more: v.moreOpen, fence: -1,
		left: float32(math.Round(float64(left))), top: top, width: w, height: h,
		strong: e.CanToggle(editor.Strong), emphasis: e.CanToggle(editor.Emphasis), code: e.CanToggle(editor.InlineCode), link: linkable,
	}
}

// overlays builds what floats over the text. Its colours are the theme's,
// so it is built again when the theme changes.
func (v *View) overlays() {
	ui.Dynamic(func() {
		th := v.overlayTheme.Get()
		o := v.overlay
		ui.Show(func() bool { return o.Get().toolbar }, func() { v.toolbar(th) })
		ui.Show(func() bool { return o.Get().fence >= 0 }, func() { v.codeControls(th) })
		ui.Show(func() bool { return o.Get().preview != "" }, func() {
			ui.Text(func() string { return o.Get().preview }).IgnoreInput(true).Style(
				s.Position(s.Absolute), s.ZIndex(3),
				s.Left(func() float32 { return o.Get().previewX }), s.Top(func() float32 { return o.Get().previewY }),
				s.MaxWidth(func() float32 { return o.Get().previewW }), s.SingleLine(true), s.Ellipsis("…"),
				s.Padding(7, 10), s.Radius(6), s.Background(color(th.Overlay.Tooltip)),
				s.TextColor(color(th.Overlay.TooltipText)), s.FontSize(13))
		})
	})
}

// toolbar offers the formats over a selection, and with 更多 the
// clipboard's commands.
func (v *View) toolbar(th theme.Theme) {
	e := v.Engine
	o := v.overlay
	ov := th.Overlay
	ink := color(ov.Text)
	button := func(name string, enabled func(overlay) bool, run func()) {
		b := ui.ButtonBase().Label(says(name)).
			Disabled(func() bool { return !enabled(o.Get()) }).
			Style(s.Grow(1), s.Width(0), s.Height(30), s.Radius(5), s.Align(s.Center), s.Justify(s.Center),
				s.Hover(s.Background(color(ov.Hover)))).
			OnClick(func() {
				// A press held while the host loaded another document ends
				// on a toolbar that no longer applies.
				if v.toolbarOpen && v.holds(v.toolbarAt) {
					run()
					v.follow = true
				} else {
					v.closeToolbar()
				}
				v.changed()
			})
		b.Children(func() {
			t := ui.Text(says(name)).Style(s.FontSize(13), s.TextColor(ink), s.SingleLine(true))
			switch name {
			case "bold":
				t.Style(s.FontWeight(700))
			case "italic":
				t.Style(s.Italic(true))
			}
		})
	}
	always := func(overlay) bool { return true }
	ui.Column().KeepFocus().Style(
		s.Position(s.Absolute), s.ZIndex(4),
		s.Left(func() float32 { return o.Get().left }), s.Top(func() float32 { return o.Get().top }),
		s.Width(func() float32 { return o.Get().width }), s.Height(func() float32 { return o.Get().height }),
		s.Padding(4), s.Radius(9), s.Background(color(ov.Background)),
		s.BorderWidth(0.5), s.BorderColor(color(ov.Border)),
		s.Shadow(s.BoxShadow{Y: 2, Blur: 8, Color: color(ov.Shadow)}),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill)).Children(func() {
			for _, f := range []struct {
				name string
				kind editor.Kind
				can  func(overlay) bool
			}{
				{"bold", editor.Strong, func(o overlay) bool { return o.strong }},
				{"italic", editor.Emphasis, func(o overlay) bool { return o.emphasis }},
				{"code", editor.InlineCode, func(o overlay) bool { return o.code }},
			} {
				button(f.name, f.can, func() {
					e.Toggle(f.kind)
					v.toolbarOpen = false
				})
			}
			button("link", func(o overlay) bool { return o.link }, func() { v.editLink() })
			button("more", always, func() { v.moreOpen = !v.moreOpen })
		})
		ui.Show(func() bool { return o.Get().more }, func() {
			ui.Row().Style(s.Width(s.Fill)).Children(func() {
				for _, command := range []string{"copy", "cut"} {
					button(command, always, func() {
						v.command(command)
						v.closeToolbar()
					})
				}
				// Picked by name it is all the text, whatever ⌘A would take.
				button("selectAll", always, func() {
					e.Select(0, e.Len())
					v.closeToolbar()
				})
			})
		})
	})
}

// shortURL fits a long address in about n characters by eliding its
// middle: the host and the end, the parts a reader checks, stay.
func shortURL(url string, n int) string {
	r := []rune(url)
	if len(r) <= n {
		return url
	}
	head := 0
	if i := strings.Index(url, "://"); i >= 0 {
		rest := url[i+3:]
		head = utf8.RuneCountInString(url[:i+3])
		if j := strings.IndexByte(rest, '/'); j >= 0 {
			head += utf8.RuneCountInString(rest[:j+1])
		} else {
			head += utf8.RuneCountInString(rest)
		}
	}
	head = max(min(head, n*2/3), n/3)
	tail := n - head - 1
	return string(r[:head]) + "…" + string(r[len(r)-tail:])
}

// addressProblem says why a typed address cannot be used, or "".
func addressProblem(url string) string {
	switch {
	case url == "":
		return ""
	case strings.ContainsAny(url, " \t\r\n"):
		return say("addressSpaces")
	case editor.LinkKindOf(url) == editor.UnsafeLink:
		return say("addressUnsafe")
	case !editor.ValidLink("x", url):
		return say("addressBrackets")
	}
	return ""
}

// codeLanguages are the languages the code menu offers, by their names in
// the fence; any other name typed there still works.
var codeLanguages = []struct{ label, name string }{
	{"Go", "go"}, {"Python", "python"}, {"JavaScript", "javascript"}, {"TypeScript", "typescript"},
	{"Swift", "swift"}, {"Rust", "rust"}, {"C", "c"}, {"C++", "cpp"}, {"Java", "java"},
	{"Kotlin", "kotlin"}, {"Shell", "bash"}, {"SQL", "sql"}, {"HTML", "html"}, {"CSS", "css"},
	{"JSON", "json"}, {"YAML", "yaml"}, {"Markdown", "markdown"}, {"", "plain"},
}

// languageLabel is the name of a fence's language, 语言 for none.
func languageLabel(name string) string {
	switch name {
	case "":
		return say("language")
	case "plain":
		return say("plainText")
	}
	for _, l := range codeLanguages {
		if l.name == name {
			return l.label
		}
	}
	return name
}

// copiedFor is how long the copy control says the code was copied.
const copiedFor = 1500 * time.Millisecond

// codeControls show, at a code block's opening fence, the menu that names
// its language and the control that copies its code.
func (v *View) codeControls(th theme.Theme) {
	e := v.Engine
	o := v.overlay
	control := func(text func() string) ui.Element {
		return ui.ButtonBase().KeepFocus().Style(s.Padding(4, 6), s.Radius(5), s.Hover(s.Background(color(th.Overlay.Hover)))).
			Children(func() {
				ui.Text(text).Style(s.FontSize(13), s.TextColor(color(th.Secondary)), s.SingleLine(true))
			})
	}
	ui.Row().Style(s.Position(s.Absolute), s.ZIndex(3), s.Gap(2),
		s.Right(func() float32 { return o.Get().codeRight }), s.Top(func() float32 { return o.Get().codeTop }),
	).OnHover(func(in bool) {
		// The pointer over the controls still holds them up.
		v.onControls = in
		v.syncOverlay()
	}).Children(func() {
		control(func() string { return languageLabel(o.Get().language) }).Label(says("codeLanguage")).Menu(func(m *ui.Menu) {
			fence := o.Peek().fence
			if fence < 0 || fence >= e.LineCount() {
				return
			}
			header := e.LineHeader(fence)
			declared := header.Language
			at := v.offer()
			set := func(name string) func() {
				return func() {
					// The fence the menu opened on, in the text it opened on.
					if !v.current(at) || fence >= e.LineCount() || e.LineHeader(fence).ID != header.ID {
						return
					}
					e.SetCodeLanguage(fence, name)
					v.changed()
				}
			}
			m.Item(say("detectLanguage")).Checked(declared == "").Disabled(e.ReadOnly).OnClick(set(""))
			m.Separator()
			for _, l := range codeLanguages {
				m.Item(languageLabel(l.name)).Checked(declared == l.name).Disabled(e.ReadOnly).OnClick(set(l.name))
			}
		})
		control(func() string {
			if o.Get().copied {
				return say("copied")
			}
			return say("copyCode")
		}).Label(says("copyCode")).OnClick(func() {
			cur := o.Peek()
			if cur.fence < 0 || e.Version() != v.version {
				return
			}
			if body, ok := e.CodeBody(cur.fence); ok {
				c, at := v.ctx, v.mount
				c.Clipboard().SetText(body)
				v.copied, v.copiedAt = cur.fenceID, c.Now()
				v.syncOverlay()
				c.After(copiedFor, func() {
					if v.mount != at {
						return
					}
					v.now = c.Now()
					v.syncOverlay()
				})
			}
		})
	})
}
