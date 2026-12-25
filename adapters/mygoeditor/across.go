package mygoeditor

import (
	"github.com/egoist/mygo/ui"
	"github.com/lhjZY/asaki-editor"
	"github.com/lhjZY/asaki-editor/motion"
)

// Code keeps its lines whole, as in Incipit: a block with a line wider than
// the column scrolls across within its panel, by a sideways wheel or swipe
// over it, by a drag past its side, and after the caret. Its fences stay
// where they are.

// codePad is how far a code block's panel stands out of the column.
const codePad = 12

// pan is how far one code block is scrolled across. Its rows share it.
type pan struct {
	x          float32
	wide, room float32 // its widest line, and the column
	glide      motion.Glide
}

// most is how far the block scrolls: none where its lines fit.
func (p *pan) most() float32 {
	if p == nil || p.wide <= p.room {
		return 0
	}
	return p.wide + caretWidth - p.room
}

// goal is where the block is going, or stands.
func (p *pan) goal() float32 {
	if p.glide.Moving() {
		return p.glide.Target()
	}
	return p.x
}

// across is how far the row's text is moved left.
func (row *paragraph) across() float32 {
	if row.pan == nil {
		return 0
	}
	return row.pan.x
}

// shown is the part of a box in the column that its row's panel shows.
func (row *paragraph) shown(r ui.Rect) (ui.Rect, bool) {
	if row.pan == nil {
		return r, true
	}
	left, right := max(r.X, -codePad), min(r.X+r.W, row.pan.room+codePad)
	r.X, r.W = left, right-left
	return r, r.W > 0
}

// findPans gives each code block's rows the block's scroll, kept by its
// opening fence, and forgets those of blocks gone.
func (v *View) findPans(room float32) {
	var fence uint64
	var block *pan
	var kept map[uint64]*pan
	for _, row := range v.layout.rows {
		row.pan = nil
		switch row.line.Kind {
		case editor.Fence:
			fence, block = row.line.ID, nil
		case editor.CodeBlock:
			if block == nil {
				if block = v.pans[fence]; block == nil {
					block = &pan{}
				}
				block.wide, block.room = 0, room
				if kept == nil {
					kept = map[uint64]*pan{}
				}
				kept[fence] = block
			}
			block.wide = max(block.wide, row.wide)
			row.pan = block
		}
	}
	v.pans = kept
}

// movePan scrolls a block across to x. What glides over its text goes with
// it, and stays on the text it marks.
func (v *View) movePan(p *pan, x float32) {
	d := x - p.x
	if d == 0 {
		return
	}
	p.x = x
	v.panned = true
	if v.layout.rows[v.layout.rowAt(v.visual(v.Selection().Caret()))].pan == p {
		v.caret.Slide(-d)
		for _, g := range v.guides.shown {
			g.x.Shift(-d)
		}
	}
}

// stepPans moves the blocks on to v.now, within what their lines now need,
// and reports whether one still glides.
func (v *View) stepPans(animate bool) (moving bool) {
	for _, p := range v.pans {
		most := p.most()
		if p.glide.Moving() && p.glide.Target() > most {
			p.glide.To(p.x, most, v.now)
		}
		x, on := p.glide.Step(p.x, v.now, animate)
		v.movePan(p, max(0, min(x, most)))
		moving = moving || on
	}
	return moving
}

// revealAcross scrolls the block the caret is in so that the caret shows,
// with some of the line beside it.
func (v *View) revealAcross(caret int, animate bool) {
	row := v.layout.rows[v.layout.rowAt(caret)]
	p := row.pan
	if p.most() == 0 {
		return
	}
	at := row.caretAt(min(row.length, max(0, caret-row.start))).X + p.x
	beside := min(2*v.typo.size, p.room/4)
	target := max(p.goal(), at+beside-p.room)
	if at-beside < target {
		// Going back, all the way where the line then shows from its start.
		target = at - beside
		if at+beside <= p.room {
			target = 0
		}
	}
	target = max(0, min(target, p.most()))
	if target == p.goal() {
		return
	}
	if !animate {
		p.glide.Cancel()
		v.movePan(p, target)
		return
	}
	p.glide.To(p.x, target, v.now)
}

// panAt is the scroll of the code block whose panel is under the point, or
// nil where there is none to scroll.
func (v *View) panAt(at ui.Point) *pan {
	x, y := at.X-v.left, at.Y-v.top+v.scroll
	rows := v.layout.rows
	i := v.layout.rowUnder(y)
	if y < 0 || y > rows[i].top+rows[i].height {
		return nil
	}
	p := rows[i].pan
	if p == nil && rows[i].line.Kind == editor.Fence {
		// The fence over the code, or the one under it.
		if i+1 < len(rows) {
			p = rows[i+1].pan
		}
		if p == nil && i > 0 {
			p = rows[i-1].pan
		}
	}
	if p.most() == 0 || x < -codePad || x > p.room+codePad {
		return nil
	}
	return p
}

// wheelAcross takes a scroll that goes sideways over a code block wider
// than its panel; Shift turns a wheel sideways.
func (v *View) wheelAcross(ev ui.ScrollEvent) bool {
	dx, dy := ev.DX, ev.DY
	if dx == 0 && ev.Mods&ui.Shift != 0 {
		dx, dy = dy, 0
	}
	if abs(dx) <= abs(dy) {
		return false
	}
	p := v.panAt(ui.Point{X: ev.X, Y: ev.Y})
	if p == nil {
		return false
	}
	if ev.Precise || ev.Momentum || !v.effective.Scroll {
		p.glide.Cancel()
		v.movePan(p, max(0, min(p.x+dx, p.most())))
	} else {
		p.glide.To(p.x, max(0, min(p.goal()+dx, p.most())), v.now)
	}
	return true
}

// edgeAcross is the code block a drag is past the side of, and how far, or
// nil when it has nothing more to show there.
func (v *View) edgeAcross() (*pan, float32) {
	row := v.layout.rows[v.layout.rowUnder(v.dragPoint.Y-v.top+v.scroll)]
	p := row.pan
	if p.most() == 0 {
		return nil, 0
	}
	x := v.dragPoint.X - v.left
	switch {
	case x < 0 && p.x > 0:
		return p, x
	case x > p.room && p.x < p.most():
		return p, x - p.room
	}
	return nil, 0
}

// dragAcross scrolls p on for a frame of a drag over past its side.
func (v *View) dragAcross(p *pan, over float32, dt float32) {
	p.glide.Cancel()
	speed := max(-edgeSpeed, min(edgeSpeed, over*edgeRate))
	v.movePan(p, max(0, min(p.x+speed*dt, p.most())))
}

// inColumn is a point of the view in the column's coordinates. Over a code
// block it is no further aside than the panel, so a click beside it finds
// the text that shows.
func (v *View) inColumn(at ui.Point) ui.Point {
	at.X -= v.left
	at.Y += v.scroll - v.top
	if p := v.layout.rows[v.layout.rowUnder(at.Y)].pan; p.most() > 0 {
		at.X = max(-codePad, min(at.X, p.room+codePad))
	}
	return at
}
