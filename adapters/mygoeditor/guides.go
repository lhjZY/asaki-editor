package mygoeditor

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lhjZY/asaki-editor"
	"github.com/lhjZY/asaki-editor/motion"
)

// A key hint's cap, in DIPs. Its label is as small as text may be, and it is
// no taller than the room between two lines, so as not to cover the one above.
const (
	capHeight = 16
	capRadius = 4
	capPad    = 4
	capGap    = 2
	capText   = 12
	// capOff is how far caps stand from the mark they belong to.
	capOff = 6
	// bracketGap sets the bracket beside a range off what the text draws in
	// the margin, a code block's edge being furthest out.
	bracketGap    = 18
	bracketWeight = 2
)

// guides are the key hints on the page: where Tab, Shift+Tab and ⌘A would
// take the caret or the selection, as the core previews them.
type guides struct {
	offered []editor.Guide
	of      guidesOf
	shown   map[editor.GuideCommand]*guideMark
	width   float32
	caps    map[string]*ui.TextLayout
}

// guidesOf is what the offered guides were read from.
type guidesOf struct {
	version   uint64
	selection editor.Selection
	rules     editor.Rules
	readOnly  bool
	read      bool
}

// guideMark is one hint as shown. Its place is in the text's coordinates,
// so scrolling moves none; a hint that moves glides, one that comes fades
// in where it lands, and one no longer offered fades out where it was.
type guideMark struct {
	at                  int // the byte it points to
	offered, fading     bool
	x, y, h, head, show motion.Spring
}

func (g *guideMark) places() [4]*motion.Spring { return [4]*motion.Spring{&g.x, &g.y, &g.h, &g.head} }

// guideKeys are the caps of a command's keys.
func guideKeys(c editor.GuideCommand) []string {
	tab, shift, cmd := "Tab", "Shift", "Ctrl"
	if macOS {
		tab, shift, cmd = "⇥", "⇧", "⌘"
	}
	switch c {
	case editor.GuideReturn, editor.GuideOutdent:
		return []string{shift, tab}
	case editor.GuideSelectScope:
		return []string{cmd, "A"}
	}
	return []string{tab}
}

// shiftGuides moves the hints with the text they point into.
func (v *View) shiftGuides(d float32) {
	for _, g := range v.guides.shown {
		g.y.Shift(d)
	}
}

// guidePlace is where a hint stands: the caret it points to, or for a
// range the rows it covers, h tall from y, the first of them head tall.
func (v *View) guidePlace(g editor.Guide) (place [4]float32) {
	if g.Command == editor.GuideSelectScope {
		return v.rowsOf(g.Range)
	}
	r := v.layout.caretShape(v.visual(v.Engine.UTF16Offset(g.At)), v.typo.size)
	if g.Command == editor.GuideOutdent {
		if row := v.layout.rows[v.Engine.RowAt(g.At)]; row.level > 0 {
			// The level the item would move out to, where its marker
			// would stand.
			r.X = stepIn(max(1, row.level-1), v.typo.size, row.width)
		}
	}
	return [4]float32{r.X, r.Y, r.H, 0}
}

func (v *View) rowsOf(s editor.Selection) [4]float32 {
	a, b := s.Bounds()
	first := v.layout.caret(v.visual(v.Engine.UTF16Offset(a)))
	last := v.layout.caret(v.visual(v.Engine.UTF16Offset(b)))
	return [4]float32{0, first.Y, last.Y + last.H - first.Y, first.H}
}

// stepGuides moves the hints on to those the core offers now, or lets them
// go while show is false, and reports whether any still moves.
func (v *View) stepGuides(show bool) (moving bool) {
	gs := &v.guides
	e := v.Engine
	if of := (guidesOf{e.Version(), e.Selection(), e.Rules, e.ReadOnly, true}); show && of != gs.of {
		gs.offered, gs.of = e.Guides(), of
	}
	for _, g := range gs.shown {
		g.offered = false
	}
	// Text set anew, as in a window resized, takes its hints with it.
	glide := v.effective.Enabled && gs.width == v.width
	gs.width = v.width
	omega := motion.Frequency(motion.GuideDuration)
	if show {
		for _, o := range gs.offered {
			place := v.guidePlace(o)
			g := gs.shown[o.Command]
			if g == nil {
				from := place
				if o.Command == editor.GuideSelectScope {
					from = v.rowsOf(e.Selection()) // grows out of what is selected
				}
				g = &guideMark{show: motion.NewUnitSpring(0, v.now)}
				for i, s := range g.places() {
					*s = motion.NewSpring(from[i], v.now)
				}
				if gs.shown == nil {
					gs.shown = map[editor.GuideCommand]*guideMark{}
				}
				gs.shown[o.Command] = g
			}
			g.at, g.offered = o.At, true
			for i, s := range g.places() {
				if glide {
					s.Step(place[i], v.now, omega)
				} else {
					s.Jump(place[i], v.now)
				}
				moving = moving || s.Moving()
			}
		}
	}
	for c, g := range gs.shown {
		target := float32(0)
		if g.offered {
			target = 1
		}
		// The caret came where the hint pointed: it is done, gone at once.
		arrived := !g.offered && !g.fading && c != editor.GuideSelectScope && g.at == e.Selection().Head
		if glide && !arrived {
			g.show.Step(target, v.now, omega)
		} else {
			g.show.Jump(target, v.now)
		}
		g.fading = !g.offered
		if g.fading && !g.show.Moving() {
			delete(gs.shown, c)
			continue
		}
		moving = moving || g.show.Moving()
	}
	return moving
}

// paintGuides draws the hints over the text at x, y in box: at a caret, a
// hairline where it would stand with the keys just above, clear of the text
// that follows; over a range, a bracket in the margin beside its rows,
// which so never reads as a selection.
func (v *View) paintGuides(p *ui.Painter, box ui.Rect, x, y float32) {
	ink := color(v.th.Secondary)
	// Shift+Tab's place is never right of Tab's: its keys go first, and
	// Tab's step aside where both would stand on the same spot.
	var taken ui.Rect
	for _, c := range [...]editor.GuideCommand{editor.GuideSelectScope, editor.GuideOutdent, editor.GuideReturn, editor.GuideNest, editor.GuideLeave} {
		g := v.guides.shown[c]
		if g == nil {
			continue
		}
		shown := g.show.Value()
		top, h := y+g.y.Value(), g.h.Value()
		if shown <= 0 || top+h < box.Y || top > box.Y+box.H {
			continue
		}
		keys := guideKeys(c)
		width := v.capsWidth(keys)
		if c == editor.GuideSelectScope {
			v.paintBracket(p, box, x, top, h, g.head.Value(), keys, width, shown)
			continue
		}
		if off := g.x.Value(); off < -codePad || off > box.W-2*v.left+codePad {
			continue // in code scrolled out of its panel
		}
		at := x + g.x.Value()
		p.Fill(ui.Rect{X: at, Y: top, W: 1, H: h}, ink.Alpha(0.6*shown), 0)
		left := at + capOff
		if c == editor.GuideOutdent {
			left = at - capOff - width // away from the marker it moves
		}
		left = max(box.X+2, min(left, box.X+box.W-width-2))
		caps := ui.Rect{X: left, Y: max(box.Y, top-capHeight+2), W: width, H: capHeight}
		if caps.Y < taken.Y+taken.H && taken.Y < caps.Y+caps.H && caps.X < taken.X+taken.W+capOff && taken.X < caps.X+caps.W {
			caps.X = taken.X + taken.W + capOff
		}
		taken = caps
		v.paintCaps(p, keys, caps.X, caps.Y, shown)
	}
}

// paintBracket draws the bracket beside the rows h tall from top, and its
// keys beside the first row, head tall, or above the bracket where the
// margin has no room for them. The keys stay in view as the rows scroll by.
func (v *View) paintBracket(p *ui.Painter, box ui.Rect, x, top, h, head float32, keys []string, width, shown float32) {
	ink := color(v.th.Secondary).Alpha(0.55 * shown)
	left := max(box.X+2, x-bracketGap-bracketWeight)
	tick := v.typo.size * 0.3
	p.Fill(ui.Rect{X: left, Y: top, W: bracketWeight, H: h}, ink, 0)
	for _, y := range []float32{top, top + h - bracketWeight} {
		p.Fill(ui.Rect{X: left + bracketWeight, Y: y, W: tick - bracketWeight, H: bracketWeight}, ink, 0)
	}
	at, line := left-capOff-width, top+(head-capHeight)/2
	if at < box.X+2 {
		at, line = left, top-capHeight-2
	}
	line = max(line, min(box.Y+capOff, top+h-capHeight))
	v.paintCaps(p, keys, at, line, shown)
}

func (v *View) capLabel(key string) *ui.TextLayout {
	l := v.guides.caps[key]
	if l == nil {
		if v.guides.caps == nil {
			v.guides.caps = map[string]*ui.TextLayout{}
		}
		l = ui.ShapeText(key, style.Of(style.FontSize(capText)), 0)
		v.guides.caps[key] = l
	}
	return l
}

func (v *View) capWidth(key string) float32 {
	return max(capHeight, v.capLabel(key).Width+2*capPad)
}

func (v *View) capsWidth(keys []string) float32 {
	width := float32(len(keys)-1) * capGap
	for _, k := range keys {
		width += v.capWidth(k)
	}
	return width
}

func (v *View) paintCaps(p *ui.Painter, keys []string, x, y, shown float32) {
	for _, k := range keys {
		l := v.capLabel(k)
		r := ui.Rect{X: x, Y: y, W: v.capWidth(k), H: capHeight}
		p.Fill(r, color(v.th.Background).Alpha(shown), capRadius)
		border := v.th.Overlay.Border
		p.Border(r, color(border).Alpha(border.Opacity()*shown), 0.5, capRadius)
		p.Text(l, r.X+(r.W-l.Width)/2, r.Y+(r.H-l.Height)/2, color(v.th.Secondary).Alpha(shown))
		x += r.W + capGap
	}
}
