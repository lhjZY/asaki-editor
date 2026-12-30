package mygoeditor

import (
	"fmt"
	"math"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lhjZY/asaki-editor"
)

// A picture is resized by the grip at its right, shown while the pointer
// is over the picture or it is selected alone, as in Incipit. Pictures
// stand at the column's left, so that side alone moves. The width follows
// the pointer on screen and is written to the text once, as the drag ends.

const (
	// imageMin is the narrowest a drag makes a picture, or the picture's
	// own width when that is less.
	imageMin  = float32(48)
	gripWidth = float32(6)
	gripInset = float32(8)
	// The grip takes the pointer this far around it.
	gripReach = float32(4)
	gripFade  = 120 * time.Millisecond
	labelSize = float32(13)
)

// imageResize is a grip being dragged.
type imageResize struct {
	id      uint64 // the picture's line
	address string
	x, w    float32 // the pointer as it went down, and the picture's width then
	was     int     // the width in the text, as editor.Image has it
	width   int     // what it becomes
}

// fitImage is how large a picture shows in the column: set DIPs wide, or
// with 0 at its own width, and never wider than the column.
func fitImage(w, h float32, known bool, set int, wrap float32) (float32, float32) {
	if !known {
		if set > 0 {
			return min(wrap, max(imageMin, float32(set))), unknownHeight
		}
		return wrap, unknownHeight
	}
	to := w
	if set > 0 {
		to = max(float32(set), min(imageMin, w))
	}
	if to = min(to, wrap); to == w {
		return w, h
	}
	return to, h * to / w
}

// grip is a picture's grip in its row, or false when the picture is too
// narrow to hold one. It stays tall enough to take on a flat picture.
func (row *paragraph) grip() (ui.Rect, bool) {
	b := row.image
	h := max(12, min(36, b.H*0.4))
	return ui.Rect{X: b.X + b.W - gripInset - gripWidth, Y: b.Y + (b.H-h)/2, W: gripWidth, H: h}, b.W >= 3*gripInset
}

// resizable reports whether a picture can be given a width now: not one
// that is missing, or whose shape is not known yet.
func (v *View) resizable(row *paragraph) bool {
	if row.line.Kind != editor.ImageLine || !row.sized || v.Engine.ReadOnly || v.dropping || v.composing() {
		return false
	}
	pic := v.pictures.entries[row.picture.Address]
	return pic == nil || !pic.failed
}

// gripAt is the picture whose grip is under a point of the view.
func (v *View) gripAt(x, y float32) *paragraph {
	if v.layout == nil {
		return nil
	}
	y += v.scroll - v.top
	row := v.layout.rows[v.layout.rowUnder(y)]
	x, y = x-v.left, y-row.top
	if !v.resizable(row) {
		return nil
	}
	r, ok := row.grip()
	if !ok || x < r.X-gripReach || x >= r.X+r.W+gripReach || y < r.Y-gripReach || y >= r.Y+r.H+gripReach {
		return nil
	}
	return row
}

// gripState reports whether a picture shows its grip, and whether the
// pointer has it. alone is the picture selected and nothing else.
func (v *View) gripState(row *paragraph, alone bool) (shown, lit bool) {
	if v.resizing != nil {
		on := v.resizing.id == row.line.ID
		return on, on
	}
	if !v.resizable(row) {
		return false, false
	}
	over := v.pointerIn && !v.dragging
	lit = over && v.gripAt(v.pointerAt.X, v.pointerAt.Y) == row
	return lit || alone && v.focused || over && v.imageAt(v.pointerAt.X, v.pointerAt.Y) == row, lit
}

func (v *View) startResize(row *paragraph, x float32) {
	v.resizing = &imageResize{id: row.line.ID, address: row.picture.Address, x: x, w: row.image.W,
		was: row.picture.Width, width: row.picture.Width}
}

// resizeTo shows the picture as wide as the pointer at x has it.
func (v *View) resizeTo(x float32) {
	r := v.resizing
	wrap := max(1, v.width-2*v.left)
	// The column's whole width is said a little over when it is no whole
	// number, so that the picture fills it.
	say := func(w float32) int {
		if w >= wrap {
			return int(math.Ceil(float64(wrap)))
		}
		return int(math.Round(float64(w)))
	}
	width := r.was
	if x != r.x {
		width = say(min(wrap, max(r.w+x-r.x, min(imageMin, r.w))))
		if w, h, known := v.pictures.size(r.address); known {
			// At its own width again, the text need not say one.
			if own, _ := fitImage(w, h, true, 0, wrap); width == say(own) {
				width = 0
			}
		}
	}
	if width != r.width {
		r.width = width
		v.resized(r.address)
	}
}

// endResize writes the width dragged to, or drops it.
func (v *View) endResize(keep bool) {
	r := v.resizing
	v.resizing = nil
	v.resized(r.address)
	if !keep {
		return
	}
	e := v.Engine
	for i := range e.LineCount() {
		if e.LineHeader(i).ID != r.id {
			continue
		}
		// The line may have been written over during the drag.
		if img, ok := e.Line(i).Image(); ok && img.Address == r.address && e.SetImageWidth(i, r.width) {
			// The hand is on the picture: the page does not go to the caret.
			v.lastSelection, v.lastVersion = v.Selection(), e.Version()
		}
		return
	}
}

// resized has the next frame lay the picture out again, the page staying
// where it is and what is below moving at once.
func (v *View) resized(address string) {
	v.pictures.restale(address)
	v.resettled = true
	v.repaint()
}

// paintGrip draws the grip of a picture whose box is r, and while it is
// dragged how much of the column the picture takes.
func (row *paragraph) paintGrip(v *View, p *ui.Painter, r ui.Rect, alone bool) {
	shown, lit := v.gripState(row, alone)
	target := float32(0)
	if shown {
		target = 1
	}
	alpha, moving := row.gripped.Step(target, v.now, gripFade, v.effective.Enabled)
	if moving {
		p.AnimationFrame()
	}
	ov := v.th.Overlay
	if g, ok := row.grip(); ok && alpha > 0 {
		g.X += r.X - row.image.X
		g.Y += r.Y - row.image.Y
		fill, edge := color(ov.Background), color(ov.Border)
		if v.dark {
			fill = color(ov.Text) // light, to stand out on a dark picture
		}
		if lit {
			fill, edge = color(v.th.Caret), color(v.th.Caret)
		}
		p.Shadow(g, gripWidth/2, 0, 1, 4, 0, style.RGBA(0, 0, 0, 0.3*alpha))
		p.Fill(g, fill.Alpha(alpha), gripWidth/2)
		p.Border(g, edge.Alpha(alpha), 0.5, gripWidth/2)
	}
	if v.resizing == nil || v.resizing.id != row.line.ID {
		return
	}
	text := say("fullWidth")
	if share := r.W / row.width; share < 1 {
		text = fmt.Sprintf("%d%%", min(99, int(math.Round(float64(share*100)))))
	}
	attrs := []style.Attr{style.FontSize(labelSize), style.LineHeight(1.5)}
	if f := v.typo.prose(); f != "" {
		attrs = append(attrs, style.Font(f))
	}
	l := ui.ShapeText(text, style.Of(attrs...), 0)
	chip := ui.Rect{W: l.Width + 20, H: l.Height + 4}
	chip.X, chip.Y = r.X+(r.W-chip.W)/2, r.Y+12
	if chip.W > r.W || chip.H+24 > r.H {
		return
	}
	p.Fill(chip, color(ov.Background).Alpha(0.94), chip.H/2)
	p.Border(chip, color(ov.Border), 0.5, chip.H/2)
	p.Text(l, chip.X+10, chip.Y+2, color(ov.Text))
}
