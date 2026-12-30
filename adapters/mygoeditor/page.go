package mygoeditor

import (
	"sort"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lhjZY/asaki-editor"
	bridge "github.com/lhjZY/asaki-editor/adapters/mygo"
	"github.com/lhjZY/asaki-editor/motion"
	"github.com/lhjZY/asaki-editor/settings"
	"github.com/lhjZY/asaki-editor/theme"
)

type writingSettings struct {
	toolbar, highlight, detect, typewriter, feedback, guides, outline bool
}

// flash marks text an automatic correction just changed. Indices are
// UTF-16 in the committed text of that version.
type flash struct {
	start, end int
	version    uint64
	at         time.Time
}

// The highlight holds, then fades with ease-out. Reduced motion shows
// it at full strength for the same time and drops it without a fade.
const (
	flashHold = 250 * time.Millisecond
	flashFade = 450 * time.Millisecond
)

// View is one editor on screen: it draws an Editor's Markdown, takes the
// keyboard, mouse and input methods, and animates what moves. Make one per
// editor with New and build it with View inside a MyGo view; it fills the
// space it is given. Views share nothing, so a window may hold several.
//
// It keeps shaped geometry only, never a second copy of the text. The same
// layout serves paint, hit testing, vertical movement and native text
// services; all its indices are UTF-16.
type View struct {
	bridge.Client
	// OnEvent receives the editor's events after each input batch, in
	// order, while View builds: edits, selections, focus, save and
	// link-opening requests. The host saves, opens links and so on.
	OnEvent func(editor.Event)
	// OnKey sees each key press first. Returning true takes it from the
	// editor, which is how a host adds, moves or removes shortcuts.
	OnKey func(ui.KeyEvent) bool
	// OnChange runs after each input the view took, with or without
	// events: an input method's composition changes nothing in the
	// Editor, yet a host showing the selection follows it.
	OnChange func()
	// OnSettingsChange receives the settings when the view changes them
	// itself, as ⌘+ does, for the host to store.
	OnSettingsChange func(settings.Settings)
	// OnImages receives the pictures the user pastes or drops, while
	// SetImages has pictures on. The host stores them, off the main thread
	// if it likes, and then calls InsertImages with the input's place. Set
	// it before View builds: without it, files dropped are the window's.
	OnImages func(ImageInput)
	// Embedded sets the text with small margins at the width it is given,
	// for an editor inside another page rather than filling a window.
	Embedded bool
	// Sample shows the editor at work, as on a settings page, while the
	// host plays the keys on Engine: it draws as with the keyboard's focus,
	// yet takes neither focus nor any input, and assistive technology does
	// not see it. Set it before View builds.
	Sample bool

	refocus, wasTypewriter bool
	linkPress              int
	specialClick           bool
	writing                writingSettings
	typo                   typography
	flash                  flash
	guides                 guides
	found                  found
	outline                outline
	dragUnit               int
	dragOrigin             [2]int // the unit a word or line drag began on
	dragPoint              ui.Point
	edgeTick               time.Time
	goalX                  float32 // x in the line's text kept by consecutive ↑ and ↓
	goalHead               int     // the caret goalX belongs to
	vertical               bool
	dark                   bool
	custom                 *theme.Theme // the host's, or nil for the system's
	th                     theme.Theme  // the one in use
	blocks                 map[uint64]*codeBlock
	highlighter            highlighter
	pictures               pictures
	waiting                []waitingImages // until a composition ends
	draft                  uint64          // the engine's Draft as last laid out
	// steady has the next layout keep the line in view where it is, after
	// an edit that is not the user's.
	steady                bool
	resizing              *imageResize // a picture's grip is dragged
	resettled             bool         // the next frame shows a picture resized
	dropping              bool         // files are over the view, at dropPoint
	dropPoint             ui.Point
	copied                uint64 // the fence whose code was just copied
	copiedAt              time.Time
	tokens                map[uint64]codeLine
	taskPress             uint64
	toolbarOpen, moreOpen bool
	toolbarAt             offer // the text the toolbar opened over
	// mount counts mounts and unmounts. What a mount posts or schedules
	// runs only while that mount lasts.
	mount uint64
	// recode has the next layout look at every code block again, as a
	// mount does: highlights the last one asked for were dropped.
	recode                  bool
	link                    linkDialog
	options, effective      motion.Settings
	now                     time.Time
	dragHead                int
	wheel                   motion.Transition
	goal                    float32
	scrolling, manualScroll bool
	lastVersion             uint64
	lastMark                preedit
	ctx                     *ui.Context
	el                      ui.Element
	overlay                 *ui.Signal[overlay]
	overlayTheme            *ui.Signal[theme.Theme]
	linkOpen                *ui.Signal[bool]
	linkLabel, linkURL      *ui.Signal[string]
	pointerAt               ui.Point // where the pointer rests over the view
	pointerIn, onControls   bool
	hasFocus, active        bool
	notified                bool // a pass of changed is on its way
	projection
	highlight      motion.Selection
	paintedVersion uint64
	layout         *sheet

	width, height, left, top, scroll  float32
	dragging, focused, reduce, follow bool
	activity                          time.Time
	lastSelection                     ui.TextInputSelection
	caret                             motion.Rect
	// glide moves the page as it follows the caret; the wheel moves it
	// for the hand. One of them owns the offset at a time.
	glide motion.Glide
	// placedTop is the room above the first line as last laid out. astray
	// is set while the page, its room changed under it by typewriter mode,
	// glides back from outside its range.
	placedTop float32
	// pans are the code blocks' scrolls across, by their opening fences;
	// panning is set while one glides, panned as one moved since the last
	// paint, and across asks for the caret to show in its block once a drag
	// ends (across.go).
	pans                    map[uint64]*pan
	panning, panned, across bool
	astray                  bool
	// glanced is set by a pointer gesture: as in Incipit, where the
	// pointer reaches is in view, so the page neither reveals nor
	// recentres the caret until the next edit or keyboard move.
	glanced bool
}

// New makes a view of e with the default settings, in the theme of the
// system's appearance.
func New(e *editor.Editor) *View {
	v := &View{Client: bridge.Client{Engine: e}}
	e.Notify = v.notify
	v.Bounds = v.bounds
	v.HitTest = v.hit
	v.SetSettings(settings.Default())
	return v
}

// SetTheme sets the host's theme; nil follows the system's appearance with
// the Radix themes. It repaints.
func (v *View) SetTheme(t *theme.Theme) {
	if t != nil {
		c := *t
		t = &c
	}
	v.custom = t
	v.repaint()
}

// Theme is the theme in use at the last paint.
func (v *View) Theme() theme.Theme { return v.th }

// Focus gives the editor the keyboard.
func (v *View) Focus() {
	if v.el.Valid() {
		v.el.Focus()
	}
}

// Element is the view's element once View has built it, for a host that
// places or reads it.
func (v *View) Element() ui.Element { return v.el }

// topMargin is the room above the first line and below the last.
func (v *View) topMargin() float32 {
	if v.Embedded {
		return 8
	}
	return 54
}

// ScrollOffset is how far the text is scrolled, in DIPs from the top.
func (v *View) ScrollOffset() float32 { return max(0, v.scroll) }

// SetScrollOffset scrolls the text to y, as a host restoring where the
// reader was; the caret stays where it is. The view keeps the offset
// within the text once it lays the text out.
func (v *View) SetScrollOffset(y float32) {
	v.glide.Cancel()
	v.goal, v.scroll = max(0, y), max(0, y)
	v.wheel.Step(v.goal, v.now, 0, false)
	v.manualScroll, v.follow = true, false
	v.lastSelection, v.lastVersion = v.Selection(), v.Engine.Version()
	v.repaint()
}

// RevealCaret scrolls the caret into view.
func (v *View) RevealCaret() {
	v.follow, v.manualScroll = true, false
	v.repaint()
}

// notify hears of each change of the Editor, the host's own too, such as
// Load or Saved: once the change is done, its events go to OnEvent and the
// view repaints. An input the view handles calls changed itself, which
// takes the events first; the posted call then has nothing left to do and
// does nothing, so the host hears each input once.
func (v *View) notify() {
	if v.notified || v.ctx == nil {
		return
	}
	v.notified = true
	v.post(func() {
		if v.notified {
			v.changed()
		}
	})
}

// post runs fn on the main thread soon, if the mount it was posted in
// still lasts then.
func (v *View) post(fn func()) {
	if v.ctx == nil {
		return
	}
	at := v.mount
	v.ctx.Post(func() {
		if v.mount == at && v.ctx != nil {
			fn()
		}
	})
}

// View builds the editor, which fills the space it is given. It runs once
// for the element's life, as MyGo views do; the view paints itself as the
// text, the selection and its animations change.
func (v *View) View() ui.Element {
	c := ui.Current()
	v.ctx = c
	v.mount++
	at := v.mount
	v.recode = true
	// Each mount has its own signals: those of a mount gone went with it.
	v.overlay = ui.NewSignal(overlay{fence: -1})
	v.overlayTheme = ui.NewSignal(theme.For(ui.Untrack(func() bool { return c.Theme().Dark })))
	v.linkOpen = ui.NewSignal(false)
	v.linkLabel, v.linkURL = ui.NewSignal(""), ui.NewSignal("")
	v.Engine.Notify = v.notify
	// A highlight goroutine may hold this wake past the mount: it keeps
	// the context it was made with, and the repaint finds no element.
	v.highlighter.start(func() {
		c.Post(func() {
			if v.mount == at {
				v.repaint()
			}
		})
	})
	v.Engine.SetImages(v.pictures.source != nil)
	v.pictures.start(func() {
		c.Post(func() {
			if v.mount == at {
				v.repaint()
			}
		})
	})
	ui.OnCleanup(v.unmount)
	// What the host did while the view was away reaches it now; a mount
	// with nothing to tell tells nothing.
	v.post(func() {
		if events := v.Engine.Drain(); len(events) > 0 {
			v.deliver(events)
		}
	})
	root := ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill))
	ui.Effect(func() {
		v.active = v.ctx.WindowActive().Get()
		v.repaint()
	})
	if v.Sample {
		root.IgnoreInput(true).AccessHidden(true).Children(func() {
			v.el = ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Draw(v.paint)
		})
		return root
	}
	root.Children(func() {
		v.el = ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Cursor(style.CursorText)).
			Role(ui.RoleTextField).Label(says("text")).FocusRing(false).
			TextInputClient(v).
			OnKey(v.key).
			OnPointer(v.pointer).
			OnPointerMove(v.hover).
			OnHover(func(in bool) {
				if !in {
					v.pointerIn = false
					v.repaint()
				}
			}).
			OnScroll(v.scrollBy).
			OnFocus(v.focus).
			OnMenuPress(func(at ui.Point) {
				// The menu acts where the click was, unless that is in the
				// selection, as Copy and Cut need it kept.
				x, y, _ := v.el.WindowToLocal(at.X, at.Y)
				v.secondaryClick(x, y)
				v.changed()
			}).
			ContextMenu(v.contextMenu).
			Draw(v.paint)
		if v.OnImages != nil {
			v.el.OnFileDrop(v.dropFiles).OnFileDragMove(v.dropMove).OnFileDragOver(func(over bool) {
				v.dropping = over && v.takesImages()
				v.repaint()
			})
		}
		v.el.AutoFocus()
		v.outlineStrip()
		v.overlays()
	})
	v.linkEditor()
	return root
}

// unmount lets go of everything the view held in its window: background
// highlights and their results, the composition, the focus and the
// engine's notifications. The engine keeps the text and history, and a
// later View starts clean on them.
func (v *View) unmount() {
	// Nothing the mount posted or scheduled runs from here on.
	v.mount++
	v.Engine.Notify = nil
	v.highlighter.stop()
	v.pictures.stop()
	v.dropping, v.resizing = false, nil
	v.Cancel()
	// Pictures that waited for the composition go in now.
	for _, w := range v.waiting {
		v.Engine.InsertImagesAt(w.at, w.images...)
	}
	v.waiting = nil
	v.hasFocus, v.dragging, v.notified = false, false, false
	v.closeToolbar()
	v.updateFocus()
	// The focus given up is the host's to hear, now, as the view goes.
	// What the host does in answer, such as a Load, waits in the engine
	// for the next mount.
	for _, ev := range v.Engine.Drain() {
		if v.OnEvent != nil {
			v.OnEvent(ev)
		}
	}
	v.caret.Hide()
	v.el, v.ctx = ui.Element{}, nil
}

// acted has the caret solid again for what the writer just did, whether or
// not it changed anything, as in Incipit: a key at the end of the text
// shows where the caret is. What the input sets moving starts now, not at
// the last frame, which a pause may have left long ago.
func (v *View) acted() {
	v.now = v.ctx.Now()
	v.activity = v.now
}

// repaint asks for the next frame.
func (v *View) repaint() {
	if v.el.Valid() {
		v.el.Repaint()
	}
}

// changed follows every input the view takes: the Editor's events go to
// the host in order, overlays follow the selection, and the view paints.
func (v *View) changed() {
	v.deliver(v.Engine.Drain())
}

// deliver gives the host events and then one OnChange. What the host
// does to the Editor in OnEvent, as a save it answers at once, comes in
// the same delivery.
func (v *View) deliver(events []editor.Event) {
	for ; len(events) > 0; events = v.Engine.Drain() {
		for _, ev := range events {
			if v.OnEvent != nil {
				v.OnEvent(ev)
			}
		}
	}
	v.notified = false
	if v.OnChange != nil {
		v.OnChange()
	}
	// The link dialog applies to the text it opened on: were that to
	// change, as when the host loads another document, it closes.
	if v.linkOpen != nil && v.linkOpen.Peek() && !v.holds(v.link.at) {
		v.linkOpen.Set(false)
	}
	v.syncOverlay()
	v.repaint()
	v.flushImages()
}

// focus follows the keyboard focus into and out of the view.
func (v *View) focus(in bool) {
	v.hasFocus = in
	v.updateFocus()
	v.changed()
}

func (v *View) updateFocus() {
	focused := (v.hasFocus || v.Sample) && v.active
	if focused != v.focused {
		v.activity = v.now
	}
	v.focused = focused
	v.Engine.SetFocused(focused)
	if !focused {
		v.Engine.CancelProtection()
		v.dragging = false
	}
}

// prepare resolves native queries before paint as well as during paint.
// IME geometry uses the real insertion point, never the animated caret.
func (v *View) prepare(width, height float32) (ui.TextInputSelection, ui.Rect) {
	resized := width != v.width || height != v.height || v.typo != v.typeset
	v.height = height
	v.shape(width)
	if start, end, ok := v.Engine.Correction(); ok && v.flash.version != v.Engine.Version() {
		v.flash = flash{v.Engine.UTF16Offset(start), v.Engine.UTF16Offset(end), v.Engine.Version(), v.now}
	}
	sel := v.Selection()
	caret := v.layout.caret(v.visual(sel.Caret()))
	edited := v.lastVersion != v.version
	changed := edited || v.lastMark != v.mark || sel != v.lastSelection
	// The engine cannot tell the lines changed since another document was
	// loaded.
	_, _, _, same := v.Engine.LinesSince(v.lastVersion)
	if changed {
		v.lastSelection, v.lastVersion, v.lastMark = sel, v.version, v.mark
		v.activity = v.now
	}
	// Typewriter mode reserves room above the first and below the last
	// line. Manual reading keeps ownership until the next editing gesture.
	center := v.writing.typewriter
	modeChanged := center != v.wasTypewriter
	v.wasTypewriter = center
	v.top = v.topMargin()
	// Typewriter mode centres a body line, as Incipit's does, whatever line
	// the caret is on: room sized by the caret's own line would move the
	// whole page as the caret passes a heading.
	line := v.typo.size * v.typo.leading
	if center {
		v.top = max(0, (height-line)/2)
	}
	limit := max(0, v.layout.height+2*v.top-height)
	// The room above the text changes at once and the page with it, so the
	// text stays where it is on screen and glides from there. That may
	// leave the page outside its range until it has landed.
	if modeChanged && !resized {
		d := v.top - v.placedTop
		v.scroll += d
		v.goal += d
		v.wheel.Shift(d)
		v.glide.Shift(d)
		v.astray = true
	}
	v.placedTop = v.top
	animate := v.effective.Scroll
	// Turned off, as in Incipit, typewriter mode leaves the text where it
	// is: a glide under way coasts to rest, and the page returns into its
	// range where it is outside it.
	if modeChanged && !center && !resized && !changed && !v.follow && !v.mark.active {
		modeChanged = false
		v.glide.Settle(v.scroll, 0, limit, v.now)
		if v.goal = v.scroll; v.glide.Moving() {
			v.goal = v.glide.Target()
		}
	}
	v.goal = min(limit, max(0, v.goal))
	// An edit, a keyboard move, a resize or a change of mode ends a glance.
	// An input method composing after one keeps its line in view and no
	// more: typewriter mode recentres once the composition commits.
	if edited || v.follow || resized || modeChanged {
		v.glanced = false
	}
	if !v.glanced && changed || resized || v.follow || modeChanged {
		v.manualScroll = false
	}
	if !v.dragging && (v.across || v.follow || !v.glanced && changed || resized || v.mark.active) {
		v.across = false
		v.revealAcross(v.visual(sel.Caret()), animate && !resized)
	}
	v.panning = v.stepPans(animate)
	// While dragging, the pointer owns scrolling (see edgeScroll); following
	// the caret would run away with a selection that tracks the pointer.
	if !v.manualScroll && !v.dragging && (!v.glanced && (changed || v.moving && !v.scrolling) || v.follow || resized || modeChanged || v.mark.active) {
		v.follow = false
		target := min(limit, caret.Y+(caret.H-line)/2)
		if v.glanced {
			target = max(v.scroll, caret.Y+v.top+caret.H-height)
			target = min(target, caret.Y+v.top, limit)
		} else if !center {
			// From where the page is going: a glide under way keeps its
			// destination unless the caret needs more.
			target = v.goal
			if (changed || resized || modeChanged || v.mark.active) && !v.glide.Moving() {
				target = v.scroll
			}
			margin := min(float32(54), max(0, (height-caret.H)/2))
			target = max(target, caret.Y+v.top+caret.H+margin-height)
			target = min(target, caret.Y+v.top-margin, limit)
		}
		target = max(0, target)
		v.goal = target
		// As Incipit's page does, the page glides after the caret, through
		// an edit that shortens the text too, and hands its speed over from
		// one key to the next. Moving a line at once while the caret glides
		// in text coordinates would throw the caret against its travel on
		// screen. An input method's composition glides as typing does, its
		// candidates following the caret's line, and so does a jump however
		// far. A resize, motion turned off and another document loaded
		// more than a screen away land at once.
		if !animate || resized || !same && abs(target-v.scroll) > height {
			v.glide.Cancel()
			v.wheel.Step(target, v.now, 0, false)
		} else if target != v.scroll || v.glide.Moving() {
			v.glide.To(v.scroll, target, v.now)
		}
	}
	if v.glide.Moving() {
		v.scroll, v.scrolling = v.glide.Step(v.scroll, v.now, animate)
		v.wheel.Step(v.scroll, v.now, 0, false)
		// A glide back into a text grown shorter starts past its end.
		if !v.astray {
			v.scroll = max(0, v.scroll)
		}
		if !v.scrolling {
			v.scroll, v.astray = max(0, min(v.scroll, limit)), false
		}
		return sel, caret
	}
	v.scroll, v.scrolling = v.wheel.Step(v.goal, v.now, motion.ScrollDuration, animate)
	if v.astray = v.astray && v.scrolling; !v.astray {
		v.scroll = max(0, min(v.scroll, limit))
	}
	return sel, caret
}

func abs(x float32) float32 {
	if x < 0 {
		return -x
	}
	return x
}

// stopGlide hands the offset from a glide under way to the wheel, where
// the glide stands, as the hand takes over.
func (v *View) stopGlide() {
	if v.glide.Moving() {
		v.glide.Cancel()
		v.goal = v.scroll
		v.wheel.Step(v.scroll, v.now, 0, false)
	}
}

func (v *View) bounds(r ui.TextInputRange) (ui.Rect, ui.TextInputRange, bool) {
	if v.layout == nil {
		return ui.Rect{}, ui.TextInputRange{}, false
	}
	v.prepare(v.width, v.height)
	// Report the box actually covered, including the first visual fragment
	// of a nonempty range. Never return the off-screen spring position.
	first := v.visual(r.Start)
	rect := v.layout.caret(first)
	end := r.Start
	if r.End > r.Start {
		row := v.layout.rows[v.layout.rowAt(first)]
		last := min(v.visual(r.End), row.start+row.length)
		if last > first {
			boxes := row.rects(ui.TextInputRange{Start: first - row.start, End: last - row.start})
			if len(boxes) == 1 {
				rect = boxes[0]
				rect.Y += row.top
				end = min(v.logical(last), r.End)
			}
		}
	}
	rect.X += v.left
	if land := rect.Y + v.top - v.glide.Target(); v.glide.Moving() && land >= 0 && land+rect.H <= v.height {
		// On its way into view, the text waits at the edge it comes from:
		// without a box macOS puts the candidates in a corner of the screen.
		rect.Y = max(0, min(rect.Y+v.top-v.scroll, v.height-rect.H))
	} else {
		rect.Y += v.top - v.scroll
	}
	r.End = end
	return rect, r, rect.Y+rect.H > 0 && rect.Y < v.height
}

func (v *View) hit(p ui.Point) (int, bool) {
	if v.layout == nil {
		return 0, false
	}
	v.prepare(v.width, v.height)
	return v.logical(v.layout.indexAt(v.inColumn(p))), true
}

// under is where the character under the point starts. hit rounds to the
// nearer side of a character, which over the last half of a word is
// already the next word's.
func (v *View) under(p ui.Point) int {
	return v.logical(v.layout.indexUnder(v.inColumn(p)))
}

func (v *View) paint(p *ui.Painter, box ui.Rect) {
	v.now = p.Now()
	now := v.now
	v.th = theme.For(p.Theme().Dark)
	if v.custom != nil {
		v.th = *v.custom
	}
	v.dark = v.th.Dark
	v.updateFocus()
	v.effective = v.options.Effective(!v.active || p.ReduceMotion())
	v.reduce = !v.effective.Enabled
	th := v.th
	bg, ink, accent := color(th.Background), color(th.Text), color(th.Caret)
	// Code sits on a surface where every syntax colour keeps 4.5:1, so a
	// hairline marks the block.
	codeBG, codeEdge := color(th.CodeBackground), color(th.CodeBorder)
	p.Fill(box, bg, 0)
	if v.edgeScroll(now) {
		p.AnimationFrame()
	}
	v.pictures.collect(now)
	if steps := v.Engine.Found().Steps; steps != v.found.steps {
		// The match the find went to shows, wherever the hand left the page.
		v.found, v.follow = found{steps, v.now}, true
	}
	selection, _ := v.prepare(box.W, box.H)
	if v.scrolling || v.moving || v.panning {
		p.AnimationFrame()
	}
	x, y := box.X+v.left, box.Y+v.top-v.scroll
	top, bottom := v.scroll-v.top, v.scroll-v.top+box.H
	v.wantPictures(top, bottom)
	p.Clip(box, 0, func() {
		rowsOnPage := v.layout.rows
		first := sort.Search(len(rowsOnPage), func(i int) bool { return rowsOnPage[i].top+rowsOnPage[i].height >= top })
		code := func(i int) bool {
			k := rowsOnPage[i].line.Kind
			return k == editor.CodeBlock || k == editor.Fence
		}
		// Each run of fence and code rows is one block, painted whole.
		for i := first; i < len(rowsOnPage) && rowsOnPage[i].top <= bottom; i++ {
			if !code(i) {
				continue
			}
			start := i
			for start > 0 && code(start-1) {
				start--
			}
			for i+1 < len(rowsOnPage) && code(i+1) {
				i++
			}
			top, end := rowsOnPage[start], rowsOnPage[i]
			r := ui.Rect{X: x - codePad, Y: y + top.top - 4, W: box.W - 2*v.left + 2*codePad, H: end.top + end.height - top.top + 8}
			p.Fill(r, codeBG, 6)
			p.Border(r, codeEdge, 0.5, 6)
		}
		for _, row := range rowsOnPage[first:] {
			if row.top > bottom {
				break
			}
			if row.line.Kind != editor.ImageLine {
				row.surfaces(p, x, y+row.top, color(th.InlineBackground))
			}
		}
		paintRange := func(r ui.TextInputRange, underline bool, fill style.Color) {
			r.Start, r.End = v.visual(r.Start), v.visual(r.End)
			for _, rect := range v.layout.selectionRects(r, top, bottom) {
				rect.X += x
				rect.Y += y
				if underline {
					rect.Y += rect.H - 2
					rect.H = 1
					p.Fill(rect, accent, 0)
				} else {
					p.Fill(rect, fill, 2)
				}
			}
		}
		marked, composing := v.MarkedRange()
		r := selection.Range
		r.Start, r.End = v.visual(r.Start), v.visual(r.End)
		var targets [][4]float32
		if r.Start != r.End {
			for _, rect := range v.layout.selectionRects(r, top, bottom) {
				targets = append(targets, [4]float32{rect.X, rect.Y, rect.W, rect.H})
			}
		}
		// An edit that replaces the selection takes it away at once: its
		// rows would fade over text that is no longer there.
		edited := v.version != v.paintedVersion
		v.paintedVersion = v.version
		rows := v.highlight.Step(targets, now, motion.Frequency(motion.SelectionDuration), v.effective.Selection && !v.dragging && !composing && !v.resettled && !v.panned && !(edited && len(targets) == 0))
		v.panned = false
		fill := th.Selection
		if !v.focused {
			fill = th.Unfocused
		}
		for _, row := range rows {
			p.Fill(ui.Rect{X: x + row[0], Y: y + row[1], W: row[2], H: row[3]}, color(fill).Alpha(v.highlight.Opacity()), 2)
		}
		if v.highlight.Moving() {
			p.AnimationFrame()
		}
		matches := v.matchesIn(top, bottom)
		v.paintMatch(p, matches, x, y, selection.Range)
		if v.writing.feedback && v.flash.version != 0 {
			v.paintFlash(p, paintRange, now)
		}
		if pair, ok := v.Engine.PendingDeletion(); ok && !composing {
			// The next Backspace removes this pair.
			paintRange(ui.TextInputRange{Start: v.Engine.UTF16Offset(pair.Anchor), End: v.Engine.UTF16Offset(pair.Head)}, false, color(th.Deletion))
		}
		for _, row := range rowsOnPage[first:] {
			if row.top > bottom {
				break
			}
			if r := row.task; r.W > 0 {
				r.X += x
				r.Y += y + row.top
				if row.line.Checked {
					p.Fill(r, color(th.TaskChecked), 4)
					k := r.W / 16
					p.StrokePolyline([][2]float32{{r.X + 3.5*k, r.Y + 8*k}, {r.X + 7*k, r.Y + 11*k}, {r.X + 12.5*k, r.Y + 5*k}}, 1.8*k, color(th.TaskCheck))
				} else {
					p.Border(r, color(th.TaskBorder), 0.5, 4)
				}
			}
			if row.line.Kind == editor.ImageLine {
				row.paintImage(v, p, x, y+row.top, r.Start <= row.start && r.End > row.start)
				continue
			}
			row.draw(p, x, y+row.top, ink)
			if hint := v.languageHint(row); hint != nil {
				// A detected language reads after the opening fence, in
				// the margin's colour, as Incipit shows it.
				end := row.caretAt(row.length)
				p.Text(hint, x+end.X+8, y+row.top+end.Y+(end.H-hint.Height)/2, color(th.Secondary))
			}
		}
		for _, m := range matches {
			for _, r := range m.boxes {
				p.Fill(ui.Rect{X: x + r.X, Y: y + v.layout.under(r), W: r.W, H: matchLine}, color(th.Correction), 1)
			}
		}
		if composing {
			paintRange(marked, true, style.Color{})
		}
		if v.dropping {
			_, at := v.dropSpot()
			p.Fill(ui.Rect{X: x, Y: y + at - 1, W: box.W - 2*v.left, H: 2}, accent, 1)
		}
		// As Incipit: the caret glides wherever it goes, however far, unless
		// motion is off. It follows the selection's head while unfocused
		// too, so focus coming back finds it where it is, and it shows at
		// the head of a selection as well, without breathing there.
		if !v.caret.Shown() {
			v.activity = now
		}
		shape := v.layout.caretShape(v.visual(selection.Caret()), v.typo.size)
		rect := v.caret.Step([4]float32{shape.X, shape.Y, shape.W, shape.H}, now, motion.Frequency(v.effective.CaretPace()), v.effective.CaretSlide && !v.resettled)
		v.resettled = false
		if v.stepGuides(v.writing.guides && v.focused && !composing && !v.dragging && !v.dropping) {
			p.AnimationFrame()
		}
		v.paintGuides(p, box, x, y)
		if !v.focused || v.Engine.ReadOnly || v.dropping || v.imageSelected() {
			return
		}
		if v.caret.Moving() {
			p.AnimationFrame()
		}
		collapsed := selection.Range.Start == selection.Range.End
		alpha := float32(1)
		if v.effective.CaretBreath && collapsed && !composing && !v.dragging {
			alpha = motion.CaretOpacity(v.activity, now)
			if wake, wait := motion.CaretWake(v.activity, now); wait {
				p.RepaintAfter(wake.Sub(now))
			} else {
				p.AnimationFrameRate(30)
			}
		}
		at := v.layout.rows[v.layout.rowAt(v.visual(selection.Caret()))]
		if bar, ok := at.shown(ui.Rect{X: rect[0], Y: rect[1], W: rect[2], H: rect[3]}); ok {
			p.Fill(ui.Rect{X: x + bar.X, Y: y + bar.Y, W: bar.W, H: bar.H}, accent.Alpha(alpha), 1)
		}
	})
	if v.stepOutline() {
		p.AnimationFrame()
	}
	v.paintOutline(p, box)
	// What floats over the text follows it as it scrolls and moves.
	if o := v.currentOverlay(); v.overlay != nil && (o != v.overlay.Peek() || v.th != v.overlayTheme.Peek()) {
		v.post(func() {
			v.overlayTheme.Set(v.th)
			v.syncOverlay()
		})
	}
}

// paintFlash tints the text the latest automatic correction changed. Radix
// amber 9 reads as "changed for you" without competing with the selection.
func (v *View) paintFlash(p *ui.Painter, paintRange func(ui.TextInputRange, bool, style.Color), now time.Time) {
	age := now.Sub(v.flash.at)
	if age < 0 || age >= flashHold+flashFade {
		return
	}
	strength := float32(1)
	if v.reduce {
		p.RepaintAfter(flashHold + flashFade - age)
	} else {
		if age > flashHold {
			t := float32(age-flashHold) / float32(flashFade)
			// Ease-out: most of the fade happens early, the tail lingers.
			strength = (1 - t) * (1 - t) * (1 - t)
		}
		p.AnimationFrame()
	}
	alpha := float32(0.42)
	if v.dark {
		alpha = 0.32
	}
	paintRange(ui.TextInputRange{Start: v.flash.start, End: v.flash.end}, false, color(v.th.Correction).Alpha(alpha*strength))
}
