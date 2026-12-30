package mygoeditor

import (
	"sort"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lhjZY/asaki-editor"
	"github.com/lhjZY/asaki-editor/motion"
	"github.com/lhjZY/asaki-editor/theme"
)

// The outline is a tick for each heading in the margin left of the text,
// as Incipit's page rail (internal/ui/shell/rail.go): longer for a higher
// level, the one being read darker. Ticks near the pointer grow, a card
// beside them names the heading, and a click goes there. Sizes are DIPs.
const (
	outlineStrip = 52 // how wide the pointer finds the ticks
	outlineStep  = 10
	tickHeight   = 2
	tickLong     = 20 // the tick under the pointer
	tickReach    = 56 // how far from the pointer ticks still grow
	// outlineRoom is the least margin the ticks are shown in.
	outlineRoom = 28
	cardWidth   = 240
	cardLeast   = 120
	cardPad     = 12
	cardGap     = 4
	cardRadius  = 8
	cardSmall   = 12
	cardText    = 13
)

type outline struct {
	list     []editor.Section
	place    outlinePlace
	least    int // the highest level there is
	current  int
	over     bool
	pointer  float32 // the pointer's y in the strip, while over it
	near     motion.Spring
	shown    int // the heading on the card
	cardY    motion.Spring
	card     outlineCard
	cardText [2]*ui.TextLayout
	// held is a heading just gone to: the current one while the page
	// stays where that took it, though a page at its end stops short of it.
	held     int // -1 for none
	heldGoal float32
	heldIn   uint64

	// What the elements follow, set after the frame that drew it.
	placed *ui.Signal[outlinePlace]
	listed *ui.Signal[[]editor.Section]
}

// outlinePlace is where the ticks are in the view's box, scrolled where
// they are more than the height holds.
type outlinePlace struct {
	on                         bool
	width, top, height, scroll float32
}

type outlineCard struct {
	parent, title string
	width         float32
}

// sameList tells whether two lists the Engine gave are the same one.
func sameList(a, b []editor.Section) bool {
	return len(a) == len(b) && (len(a) == 0 || &a[0] == &b[0])
}

// headingTop is where the i-th heading's row is in the text.
func (v *View) headingTop(i int) float32 {
	row := v.outline.list[i].Row
	id := v.Engine.LineHeader(row).ID
	rows := v.layout.rows
	// What an input method composes may add a row, or hold several.
	for _, at := range [...]int{row, row + 1, row - 1} {
		if at >= 0 && at < len(rows) && rows[at].line.ID == id {
			return rows[at].top
		}
	}
	return rows[min(row, len(rows)-1)].top
}

// goToHeading glides the page to put the i-th heading where the first
// line stands on a page not scrolled, or in the middle in typewriter
// mode. The caret stays where it is, as in Incipit.
func (v *View) goToHeading(i int) {
	if v.layout == nil || i >= len(v.outline.list) {
		return
	}
	v.now = v.ctx.Now()
	v.closeToolbar()
	v.manualScroll, v.follow = true, false
	limit := max(0, v.layout.height+2*v.top-v.height)
	target := max(0, min(v.headingTop(i), limit))
	v.goal = target
	if v.effective.Scroll {
		v.glide.To(v.scroll, target, v.now)
	} else {
		v.glide.Cancel()
		v.wheel.Step(target, v.now, 0, false)
	}
	v.outline.held, v.outline.heldGoal, v.outline.heldIn = i, target, v.Engine.Version()
	v.syncOverlay()
	v.repaint()
}

// stepOutline brings the ticks to the text and the page as just laid out,
// and reports whether they still move.
func (v *View) stepOutline() bool {
	o := &v.outline
	if o.placed == nil {
		return false
	}
	o.list = nil
	if v.writing.outline && !v.Embedded {
		o.list = v.Engine.Outline()
	}
	place := outlinePlace{width: min(outlineStrip, v.left), scroll: o.place.scroll}
	top, room := v.topMargin(), v.height-2*v.topMargin()
	place.on = len(o.list) > 1 && v.left >= outlineRoom && room >= outlineStep
	omega := motion.Frequency(motion.OutlineDuration)
	if !place.on {
		o.over = false
		o.near.Jump(0, v.now)
		o.place = outlinePlace{}
		o.publish(v)
		return false
	}
	o.least = o.list[0].Level
	for _, h := range o.list {
		o.least = min(o.least, h.Level)
	}
	if o.held >= 0 && o.held < len(o.list) && o.heldIn == v.Engine.Version() && o.heldGoal == v.goal && v.manualScroll {
		o.current = o.held
	} else {
		o.held = -1
		at := v.scroll + 2
		o.current = max(0, sort.Search(len(o.list), func(i int) bool { return v.headingTop(i) > at })-1)
	}
	all := float32(len(o.list)) * outlineStep
	place.height = min(all, room)
	place.top = top + (room-place.height)/2
	if !o.over {
		// More ticks than there is room for follow the page.
		y := float32(o.current) * outlineStep
		place.scroll = max(min(place.scroll, y-2*outlineStep), y+3*outlineStep-place.height)
	}
	place.scroll = max(0, min(place.scroll, all-place.height))
	o.place = place
	near := float32(0)
	if o.over {
		near = 1
		o.shown = o.under()
	}
	o.shown = min(o.shown, len(o.list)-1)
	hidden := o.near.Value() == 0
	v.setCard()
	h := o.cardHeight()
	y := place.top - place.scroll + (float32(o.shown)+0.5)*outlineStep - h/2
	y = max(top, min(y, top+room-h))
	if v.effective.Enabled {
		o.near.Step(near, v.now, omega)
	} else {
		o.near.Jump(near, v.now)
	}
	if v.effective.Enabled && !hidden {
		o.cardY.Step(y, v.now, omega)
	} else {
		o.cardY.Jump(y, v.now)
	}
	o.publish(v)
	return o.near.Moving() || o.cardY.Moving()
}

// under is the heading whose tick the pointer is on.
func (o *outline) under() int {
	return max(0, min(int((o.pointer+o.place.scroll)/outlineStep), len(o.list)-1))
}

// publish has the elements over the ticks follow them.
func (o *outline) publish(v *View) {
	if o.place == o.placed.Peek() && sameList(o.list, o.listed.Peek()) {
		return
	}
	v.post(func() {
		if !sameList(o.list, o.listed.Peek()) {
			o.listed.Set(o.list)
		}
		o.placed.Set(o.place)
	})
}

// setCard sets the card's text: the heading's title, and over it that of
// the heading it is under.
func (v *View) setCard() {
	o := &v.outline
	h := o.list[o.shown]
	x := v.outlineLeft() + tickLong + cardPad
	c := outlineCard{title: h.Title, width: min(cardWidth, max(cardLeast, v.width-x-16))}
	for i := o.shown - 1; i >= 0; i-- {
		if o.list[i].Level < h.Level {
			c.parent = o.list[i].Title
			break
		}
	}
	if c == o.card && o.cardText[1] != nil {
		return
	}
	o.card, o.cardText[0] = c, nil
	if c.parent != "" {
		o.cardText[0] = ui.ShapeText(c.parent, s.Of(s.FontSize(cardSmall), s.MaxLines(1)), c.width-2*cardPad)
	}
	o.cardText[1] = ui.ShapeText(c.title, s.Of(s.FontSize(cardText), s.MaxLines(2)), c.width-2*cardPad)
}

func (o *outline) cardHeight() float32 {
	h := 2*cardPad + o.cardText[1].Height
	if t := o.cardText[0]; t != nil {
		h += t.Height + cardGap
	}
	return h
}

// outlineLeft is how far in from the view's edge the ticks begin.
func (v *View) outlineLeft() float32 {
	return min(16, max(8, (v.outline.place.width-12)/2))
}

// tickWidth is how long a tick is at rest, by its level below the highest.
func tickWidth(below int) float32 {
	switch below {
	case 0:
		return 12
	case 1:
		return 8
	}
	return 6
}

// blend is a on its way to b, both opaque.
func blend(a, b theme.Color, t float32) theme.Color {
	mix := func(a, b uint8) uint8 { return uint8(float32(a) + (float32(b)-float32(a))*t + 0.5) }
	return theme.Color{R: mix(a.R, b.R), G: mix(a.G, b.G), B: mix(a.B, b.B), A: 255}
}

func (v *View) paintOutline(p *ui.Painter, box ui.Rect) {
	o := &v.outline
	if !o.place.on {
		return
	}
	near, pointer := o.near.Value(), o.pointer+o.place.scroll
	rest := blend(v.th.Background, v.th.TaskBorder, 0.6)
	left, top := box.X+v.outlineLeft(), box.Y+o.place.top
	strip := ui.Rect{X: box.X, Y: top, W: o.place.width, H: o.place.height}
	p.Clip(strip, 0, func() {
		first := int(o.place.scroll / outlineStep)
		for i := first; i < len(o.list); i++ {
			y := float32(i)*outlineStep - o.place.scroll
			if y > strip.H {
				break
			}
			away := abs(pointer - (float32(i)+0.5)*outlineStep)
			wave := near * max(0, 1-away/tickReach)
			under := o.over && i == o.shown
			if under {
				wave = near
			}
			ink := blend(rest, v.th.Secondary, wave)
			if under || i == o.current {
				ink = blend(ink, v.th.Text, max(wave, 0.6))
			}
			w := tickWidth(o.list[i].Level - o.least)
			w += (tickLong - w) * wave
			p.Fill(ui.Rect{X: left, Y: top + y + (outlineStep-tickHeight)/2, W: w, H: tickHeight}, color(ink), tickHeight/2)
		}
	})
	if near <= 0 {
		return
	}
	ov := v.th.Overlay
	fade := func(c theme.Color) s.Color { return color(c).Alpha(c.Opacity() * near) }
	r := ui.Rect{X: left + tickLong + cardPad, Y: box.Y + o.cardY.Value(), W: o.card.width, H: o.cardHeight()}
	p.Shadow(r, cardRadius, 0, 2, 8, 0, fade(ov.Shadow))
	p.Fill(r, fade(ov.Background), cardRadius)
	p.Border(r, fade(ov.Border), 0.5, cardRadius)
	y := r.Y + cardPad
	if t := o.cardText[0]; t != nil {
		p.Text(t, r.X+cardPad, y, fade(v.th.Secondary))
		y += t.Height + cardGap
	}
	p.Text(o.cardText[1], r.X+cardPad, y, fade(ov.Text))
}

// outlineStrip builds what takes the pointer over the ticks, which the
// view itself paints: a button for each heading, which assistive
// technology finds too.
func (v *View) outlineStrip() {
	o := &v.outline
	o.over, o.held = false, -1
	o.placed, o.listed = ui.NewSignal(outlinePlace{}), ui.NewSignalFunc([]editor.Section(nil), sameList)
	placed, listed := o.placed, o.listed
	ui.Show(func() bool { return placed.Get().on }, func() {
		ui.Box().KeepFocus().Role(ui.RoleGroup).Label(says("outline")).Style(
			s.Position(s.Absolute), s.ZIndex(2), s.Left(0), s.Overflow(s.Clip),
			s.Top(func() float32 { return placed.Get().top }), s.Width(func() float32 { return placed.Get().width }),
			s.Height(func() float32 { return placed.Get().height }),
		).OnHover(func(in bool) {
			o.over = in
			v.repaint()
		}).OnPointerMove(func(_, y float32) {
			o.over, o.pointer = true, y
			v.repaint()
		}).OnScroll(func(ev ui.ScrollEvent) bool {
			if float32(len(o.list))*outlineStep <= o.place.height {
				return v.scrollBy(ev)
			}
			o.place.scroll += ev.DY
			v.repaint()
			return true
		}).Children(func() {
			ui.For(func() []int {
				rows := make([]int, len(listed.Get()))
				for i := range rows {
					rows[i] = i
				}
				return rows
			}, func(i int) int { return i }, func(i int) {
				ui.ButtonBase().TabStop(false).FocusRing(false).Label(func() string {
					if l := listed.Get(); i < len(l) {
						return messages.Say("goTo", map[string]any{"title": l[i].Title})
					}
					return ""
				}).Style(
					s.Position(s.Absolute), s.Left(0), s.Width(s.Fill), s.Height(outlineStep), s.Cursor(s.CursorPointer),
					s.Top(func() float32 { return float32(i)*outlineStep - placed.Get().scroll }),
				).OnClick(func() { v.goToHeading(i) })
			})
		})
	})
}
