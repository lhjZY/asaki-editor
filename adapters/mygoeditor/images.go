package mygoeditor

import (
	"bytes"
	"errors"
	"image"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/lhjZY/asaki-editor"
)

// Images is how a host shows the pictures of its text: the view knows an
// address from the Markdown and nothing of where it leads.
type Images struct {
	// Size answers at once, on the main thread, how large the picture is,
	// so the page holds its room before the picture is read. One of its
	// pixels takes one DIP; a host that wants a 2x screenshot at its size
	// on screen answers half its pixels. ok is false when the host does
	// not know, and then a fixed room is held until Read tells.
	Size func(address string) (width, height int, ok bool)
	// Read returns the picture. It runs off the main thread, up to a few
	// at once, when the picture comes near the view, and again if it was
	// let go meanwhile. After an error the picture shows as missing until
	// View.RefreshImages; a host still fetching it answers with an error
	// and refreshes when it has it, rather than holding Read up.
	Read func(address string) (Picture, error)
}

// Picture is a picture read: Data, a PNG, JPEG or GIF for the view to
// decode, or Bitmap, one the host decoded itself, as from another format.
type Picture struct {
	Data   []byte
	Bitmap *ui.Bitmap
}

// ImageInput is pictures the user pasted or dropped, for the host to store.
type ImageInput struct {
	// At is where they go, wherever the text moves meanwhile. Give it to
	// View.InsertImages once the pictures are stored.
	At *editor.Place
	// Files are the paths of picture files, by their extension. The host
	// reads them, and decides which formats it takes.
	Files []string
	// PNG is a picture with no file, as a screenshot on the clipboard.
	PNG     []byte
	Dropped bool // dropped rather than pasted
}

const (
	// imagePad is the room above and below a picture, where the caret
	// beside it is drawn.
	imagePad = float32(10)
	// unknownHeight is what a picture of unknown size takes, at the
	// column's width.
	unknownHeight = float32(160)
	imageRadius   = float32(6)
	// The ring of a selected picture stands off it, its corners concentric.
	ringGap   = float32(2)
	ringWidth = float32(2)
	imageFade = 200 * time.Millisecond
	// A description shows only over a picture that takes a while.
	altDelay = 300 * time.Millisecond

	imageReads = 4 // at once
	// Pictures out of reach stay while all of them take less than this.
	imageBudget = 96 << 20
	// A picture decodes no wider than this, and to no more pixels.
	imageWide = 2560
	imageMost = 16 << 20
	imageSide = 16384 // what a GPU takes
)

// SetImages shows the text's pictures as images says, or with nil shows
// their Markdown as text, as a view does at first. It turns pictures on or
// off in the Engine too. Call it on the main thread.
func (v *View) SetImages(images *Images) {
	if images != nil {
		c := *images
		images = &c
	}
	v.pictures.reset(images)
	v.Engine.SetImages(images != nil)
	v.layout = nil // every row is laid out again
	v.repaint()
}

// RefreshImages asks again for the size and the picture of each address,
// or of every address when given none: for a picture that has arrived, or
// changed. Call it on the main thread.
func (v *View) RefreshImages(addresses ...string) {
	v.pictures.forget(addresses)
	v.repaint()
}

// InsertImages puts pictures at at, as Editor.InsertImagesAt does, or at
// the caret when at is nil. Hosts use it, rather than the Engine's, to
// answer OnImages: the page follows the pictures when the caret waits for
// them and stays still when it has moved on, and an input method composing
// is let finish first. False means the text cannot take them: it is
// read-only, or another document has been loaded; what to do with the
// pictures then is the host's to decide. Call it on the main thread.
func (v *View) InsertImages(at *editor.Place, images ...editor.Image) bool {
	e := v.Engine
	if at == nil {
		at = e.Place()
	}
	if _, ok := at.Offset(); !ok || e.ReadOnly || !e.Images() || len(images) == 0 ||
		slices.ContainsFunc(images, func(i editor.Image) bool { return !i.Valid() }) {
		return false
	}
	if v.composing() {
		v.waiting = append(v.waiting, waitingImages{at, images})
		return true
	}
	if !e.InsertImagesAt(at, images...) {
		return false
	}
	if off, _ := at.Offset(); e.Selection() == (editor.Selection{Anchor: off, Head: off}) {
		v.follow = true
	} else {
		// The reader is elsewhere: what they read keeps its place.
		v.steady = true
		v.lastSelection, v.lastVersion = v.Selection(), e.Version()
	}
	if v.ctx != nil {
		v.changed() // else the next mount tells the host
	}
	return true
}

type waitingImages struct {
	at     *editor.Place
	images []editor.Image
}

// flushImages inserts what waited for a composition to end.
func (v *View) flushImages() {
	if len(v.waiting) == 0 || v.composing() {
		return
	}
	waiting := v.waiting
	v.waiting = nil
	for _, w := range waiting {
		v.InsertImages(w.at, w.images...)
	}
}

// pictureFiles are the paths that name pictures.
func pictureFiles(paths []string) []string {
	var out []string
	for _, p := range paths {
		switch strings.ToLower(filepath.Ext(p)) {
		case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp", ".tif", ".tiff", ".heic", ".heif", ".avif":
			out = append(out, p)
		}
	}
	return out
}

func (v *View) takesImages() bool {
	return v.OnImages != nil && v.pictures.source != nil && !v.Engine.ReadOnly
}

// pasteImages hands the clipboard's pictures to the host, if it holds any.
// Files come first, as a copied file brings its name and icon along. A
// picture beside text is a rendering of that text, as from a document or a
// spreadsheet, and the text is what is pasted.
func (v *View) pasteImages() bool {
	if !v.takesImages() {
		return false
	}
	c := v.ctx.Clipboard()
	formats := c.Formats()
	if slices.Contains(formats, transfer.FileList) {
		paths, _ := c.Data(transfer.FileList).Files()
		files := pictureFiles(paths)
		if len(files) > 0 {
			v.OnImages(ImageInput{At: v.Engine.Place(), Files: files})
		}
		return len(files) > 0
	}
	if !slices.Contains(formats, transfer.PNG) || slices.Contains(formats, transfer.Text) {
		return false
	}
	data, err := c.Data(transfer.PNG).Read(transfer.PNG)
	if err != nil || len(data) == 0 {
		return false
	}
	v.OnImages(ImageInput{At: v.Engine.Place(), PNG: data})
	return true
}

// dropFiles hands files dropped where the drop line showed to the host.
func (v *View) dropFiles(paths []string) {
	v.dropping = false
	files := pictureFiles(paths)
	if v.takesImages() && len(files) > 0 && v.layout != nil && !v.composing() {
		off, _ := v.dropSpot()
		v.closeToolbar()
		v.glanced = true
		v.Engine.Select(off, off)
		v.Focus()
		v.OnImages(ImageInput{At: v.Engine.Place(), Files: files, Dropped: true})
	}
	v.changed()
}

// dropMove follows files dragged over the view, at a point of the window.
func (v *View) dropMove(at ui.Point) {
	x, y, _ := v.el.WindowToLocal(at.X, at.Y)
	v.dropping, v.dropPoint = v.takesImages(), ui.Point{X: x, Y: y}
	v.repaint()
}

// dropSpot is where pictures dropped now go, between lines, and the y of
// the line that shows it. A code block counts as one line.
func (v *View) dropSpot() (off int, y float32) {
	v.prepare(v.width, v.height)
	rows := v.layout.rows
	at := v.dropPoint.Y - v.top + v.scroll
	first := v.layout.rowUnder(at)
	last := first
	if v.Engine.LineHeader(first).Kind == editor.CodeBlock || v.Engine.LineHeader(first).Kind == editor.Fence {
		first, last = v.codeBlock(first)
	}
	top, bottom := rows[first].top, rows[last].top+rows[last].height
	if at < (top+bottom)/2 {
		return rows[first].line.Start, top
	}
	return rows[last].line.Start + len(rows[last].line.Text), bottom
}

// codeBlock is the rows of the fenced block holding row i.
func (v *View) codeBlock(i int) (first, last int) {
	for first = i; first > 0; first-- {
		if _, opens := v.Engine.CodeBody(first); opens {
			break
		}
	}
	rows := v.layout.rows
	for last = first + 1; last < len(rows) && rows[last].line.Kind == editor.CodeBlock; last++ {
	}
	return first, min(last, len(rows)-1)
}

// imageSelected reports that the selection is one picture and no more.
func (v *View) imageSelected() bool {
	a, b := v.Engine.Selection().Bounds()
	if a == b {
		return false
	}
	l := v.Engine.LineHeader(v.Engine.RowAt(a))
	return l.Kind == editor.ImageLine && l.Start == a && b == a+len(l.Text)
}

// imageAt is the picture under a point of the view.
func (v *View) imageAt(x, y float32) *paragraph {
	if v.layout == nil {
		return nil
	}
	y += v.scroll - v.top
	row := v.layout.rows[v.layout.rowUnder(y)]
	x, y = x-v.left, y-row.top
	if b := row.image; row.line.Kind != editor.ImageLine || x < b.X || x >= b.X+b.W || y < b.Y || y >= b.Y+b.H {
		return nil
	}
	return row
}

// noText stands for the text of a picture's row, which has none.
var noText = &ui.TextLayout{}

// shapeImage lays a picture out at its size, or at the width it was given,
// shrunk to the column when it is wider. The row is one step wide: before the picture, and after it.
func (v *View) shapeImage(row *paragraph, wrap float32) {
	row.size, _ = row.heading.Step(v.typo.headingSize(0), v.now, 0, false)
	row.moving, row.sizing, row.roomed = false, false, false
	row.markers, row.runs, row.units, row.task = nil, nil, nil, ui.Rect{}
	row.x0, row.x1, row.prefix = 0, 0, 0
	row.text, row.width = noText, wrap
	row.picture, _ = row.line.Image()
	set := row.picture.Width
	if r := v.resizing; r != nil && r.id == row.line.ID {
		set = r.width
	}
	w, h, known := v.pictures.size(row.picture.Address)
	w, h = fitImage(w, h, known, set, wrap)
	row.sized = known
	row.image = ui.Rect{Y: imagePad, W: max(1, w), H: max(1, h)}
	row.height = row.image.H + 2*imagePad
	row.firstBottom = row.height
	row.length = 1
	row.gaps = row.gaps[:0]
	if n := ui.UTF16Len(row.line.Text); n > 1 {
		row.gaps = append(row.gaps, gap{start: 1, end: n, opening: true})
	}
	row.alt = nil
}

// caretBeside is the caret before a picture (0) or after it (1): in the
// room above or below, where what is typed goes.
func (row *paragraph) caretBeside(i int) ui.Rect {
	if i <= 0 {
		return ui.Rect{H: imagePad}
	}
	return ui.Rect{Y: row.height - imagePad, H: imagePad}
}

func (row *paragraph) paintImage(v *View, p *ui.Painter, x, y float32, selected bool) {
	th := &v.th
	r := row.image
	r.X += x
	r.Y += y
	radius := min(imageRadius, r.W/4, r.H/4)
	pic := v.pictures.shown(row.picture.Address)
	alpha := float32(1)
	if pic != nil && pic.bitmap != nil && !pic.since.IsZero() {
		if t := float32(v.now.Sub(pic.since)) / float32(imageFade); v.effective.Enabled && t < 1 {
			rest := 1 - max(0, t)
			alpha = 1 - rest*rest*rest
			p.AnimationFrame()
		} else {
			pic.since = time.Time{}
		}
	}
	if pic == nil || pic.bitmap == nil || alpha < 1 {
		p.Fill(r, color(th.InlineBackground), radius)
	}
	if pic != nil && pic.bitmap != nil {
		// The room follows Size; a picture of another shape sits in it.
		bw, bh := pic.bitmap.Size()
		k := min(r.W/float32(max(1, bw)), r.H/float32(max(1, bh)))
		d := ui.Rect{W: float32(bw) * k, H: float32(bh) * k}
		if abs(d.W-r.W) < 1 && abs(d.H-r.H) < 1 {
			d.W, d.H = r.W, r.H
		}
		d.X, d.Y = r.X+(r.W-d.W)/2, r.Y+(r.H-d.H)/2
		p.Clip(r, radius, func() {
			if alpha < 1 {
				p.ImageRegion(pic.bitmap, ui.Rect{}, d, ui.ImageOptions{Tint: style.RGBA(255, 255, 255, alpha)})
			} else {
				p.ImageRegion(pic.bitmap, ui.Rect{}, d)
			}
		})
	} else {
		row.paintAlt(v, p, r, pic)
	}
	p.Border(r, color(th.CodeBorder), 0.5, radius)
	if selected {
		ring := color(th.Caret)
		if !v.focused {
			ring = color(th.TaskBorder)
		}
		o := ringGap + ringWidth
		p.Border(ui.Rect{X: r.X - o, Y: r.Y - o, W: r.W + 2*o, H: r.H + 2*o}, ring, ringWidth, radius+o)
	}
	row.paintGrip(v, p, r, selected && v.imageSelected())
}

// paintAlt says what a picture that is missing, or long in coming, is of.
func (row *paragraph) paintAlt(v *View, p *ui.Painter, r ui.Rect, pic *picture) {
	missing := pic != nil && pic.failed
	if !missing {
		if pic == nil {
			return
		}
		if wait := altDelay - v.now.Sub(pic.asked); wait > 0 {
			p.RepaintAfter(wait)
			return
		}
	}
	text := row.picture.Alt
	if text == "" && missing {
		text = say("pictureMissing")
	}
	const size, inset = 13, 12
	width := r.W - 2*inset
	lines := int((r.H - inset) / (size * 1.5))
	if text == "" || width < 2*size || lines < 1 {
		return
	}
	if row.alt == nil || row.altText != text {
		row.altText = text
		attrs := []style.Attr{style.FontSize(size), style.LineHeight(1.5), style.MaxLines(min(lines, 3))}
		if f := v.typo.prose(); f != "" {
			attrs = append(attrs, style.Font(f))
		}
		row.alt = ui.ShapeText(text, style.Of(attrs...), width)
	}
	p.Text(row.alt, r.X+(r.W-row.alt.Width)/2, r.Y+(r.H-row.alt.Height)/2, color(v.th.Secondary))
}

// pictures reads what the page shows, off the main thread, and keeps the
// bitmaps: one for each address however often it shows, and those out of
// reach only while there is room.
type pictures struct {
	source  *Images
	entries map[string]*picture
	stale   map[string]bool // addresses whose rows are laid out again
	reading int
	frame   uint64

	mu   sync.Mutex
	gen  uint64 // a mount, or a source: results of an earlier one are dropped
	done []pictureRead
	wake func()
}

type picture struct {
	bitmap        *ui.Bitmap
	width, height float32 // as read, for a size the host does not know
	bytes         int
	reading       bool
	failed        bool
	forgotten     bool      // refreshed while reading: that result is old
	waited        bool      // its room was painted empty
	asked         time.Time // when it was first wanted
	since         time.Time // when it came, while it fades in
	used          uint64    // the last frame it was near the view
}

type pictureRead struct {
	address       string
	gen           uint64
	bitmap        *ui.Bitmap
	width, height int
	err           error
}

func (c *pictures) reset(source *Images) {
	c.source = source
	c.entries, c.stale, c.reading = nil, nil, 0
	c.mu.Lock()
	c.gen++
	c.done = nil
	c.mu.Unlock()
}

func (c *pictures) start(wake func()) {
	c.mu.Lock()
	c.wake = wake
	c.mu.Unlock()
}

func (c *pictures) stop() {
	c.reset(c.source)
	c.start(nil)
}

func (c *pictures) forget(addresses []string) {
	if len(addresses) == 0 {
		for a := range c.entries {
			addresses = append(addresses, a)
		}
	}
	for _, a := range addresses {
		if e := c.entries[a]; e != nil && e.reading {
			*e = picture{reading: true, forgotten: true, asked: e.asked, waited: e.waited}
		} else {
			delete(c.entries, a)
		}
		c.restale(a)
	}
}

func (c *pictures) restale(address string) {
	if c.stale == nil {
		c.stale = map[string]bool{}
	}
	c.stale[address] = true
}

// size is the picture's in DIPs: the host's word, or what was read.
func (c *pictures) size(address string) (w, h float32, ok bool) {
	if c.source != nil && c.source.Size != nil {
		if w, h, ok := c.source.Size(address); ok && w > 0 && h > 0 {
			return float32(w), float32(h), true
		}
	}
	if e := c.entries[address]; e != nil && e.width > 0 {
		return e.width, e.height, true
	}
	return 0, 0, false
}

func (c *pictures) shown(address string) *picture {
	e := c.entries[address]
	if e != nil && e.bitmap == nil {
		e.waited = true
	}
	return e
}

// collect takes the pictures read since the last frame.
func (c *pictures) collect(now time.Time) {
	c.mu.Lock()
	done, gen := c.done, c.gen
	c.done = nil
	c.mu.Unlock()
	for _, r := range done {
		if r.gen != gen {
			continue
		}
		c.reading--
		e := c.entries[r.address]
		if e == nil {
			continue
		}
		e.reading = false
		if e.forgotten {
			delete(c.entries, r.address)
			continue
		}
		if r.err != nil {
			e.failed = true
			continue
		}
		e.bitmap = r.bitmap
		w, h := r.bitmap.Size()
		e.bytes = 4 * w * h
		if e.waited {
			e.since = now
		}
		if _, _, known := c.size(r.address); !known {
			c.restale(r.address)
		}
		e.width, e.height = float32(r.width), float32(r.height)
	}
}

// want asks for the pictures of rows, those in view first, and lets go of
// others once they take too much.
func (c *pictures) want(now time.Time, rows []string) {
	if c.source == nil || c.source.Read == nil {
		return
	}
	c.frame++
	for _, address := range rows {
		e := c.entries[address]
		if e == nil {
			e = &picture{asked: now}
			if c.entries == nil {
				c.entries = map[string]*picture{}
			}
			c.entries[address] = e
		}
		e.used = c.frame
		if e.bitmap != nil || e.failed || e.reading || c.reading >= imageReads {
			continue
		}
		e.reading = true
		c.reading++
		c.mu.Lock()
		gen := c.gen
		c.mu.Unlock()
		w, h, _ := c.size(address)
		go c.read(c.source.Read, address, gen, w, h)
	}
	total := 0
	for _, e := range c.entries {
		total += e.bytes
	}
	for total > imageBudget {
		var oldest *picture
		for _, e := range c.entries {
			if e.bitmap != nil && e.used != c.frame && (oldest == nil || e.used < oldest.used) {
				oldest = e
			}
		}
		if oldest == nil {
			break // all of it is near the view
		}
		total -= oldest.bytes
		// Its size stays, so the page holds its room still.
		oldest.bitmap, oldest.bytes, oldest.waited, oldest.asked = nil, 0, false, now
	}
}

func (c *pictures) read(read func(string) (Picture, error), address string, gen uint64, w, h float32) {
	r := pictureRead{address: address, gen: gen}
	p, err := read(address)
	switch {
	case err != nil:
		r.err = err
	case p.Bitmap != nil:
		r.bitmap = p.Bitmap
		r.width, r.height = p.Bitmap.Size()
	default:
		r.bitmap, r.width, r.height, r.err = decodePicture(p.Data, w > h, w > 0)
	}
	if r.err == nil && (r.width <= 0 || r.height <= 0) {
		r.err = errNoPicture
	}
	c.mu.Lock()
	if gen != c.gen {
		c.mu.Unlock()
		return
	}
	c.done = append(c.done, r)
	wake := c.wake
	c.mu.Unlock()
	if wake != nil {
		wake()
	}
}

var errNoPicture = errors.New("mygoeditor: no picture")

// decodePicture decodes data no larger than a page shows it, and returns
// its size as it was. wide is the shape it has upright, when known: a
// camera's JPEG may be stored on its side.
func decodePicture(data []byte, wide, known bool) (*ui.Bitmap, int, int, error) {
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, 0, 0, err
	}
	w, h := config.Width, config.Height
	if w <= 0 || h <= 0 {
		return nil, 0, 0, errNoPicture
	}
	across := w
	if known && wide != (w > h) {
		across = h
	}
	long := max(w, h)
	k := min(1, imageWide/float64(across), imageSide/float64(long))
	if n := float64(w) * float64(h) * k * k; n > imageMost {
		k *= math.Sqrt(imageMost / n)
	}
	b, err := ui.DecodeBitmapScaled(data, max(1, int(float64(long)*k)))
	if err != nil {
		return nil, 0, 0, err
	}
	if bw, bh := b.Size(); (bw > bh) != (w > h) && bw != bh {
		w, h = h, w // turned upright
	}
	return b, w, h, nil
}

// wantPictures asks for the pictures in view and within a page of it.
func (v *View) wantPictures(top, bottom float32) {
	if v.pictures.source == nil {
		return
	}
	var near, far []string
	reach := bottom - top
	rows := v.layout.rows
	for i := v.layout.rowUnder(top - reach); i < len(rows) && rows[i].top <= bottom+reach; i++ {
		row := rows[i]
		if row.line.Kind != editor.ImageLine {
			continue
		}
		if row.top <= bottom && row.top+row.height >= top {
			near = append(near, row.picture.Address)
		} else {
			far = append(far, row.picture.Address)
		}
	}
	v.pictures.want(v.now, append(near, far...))
}
