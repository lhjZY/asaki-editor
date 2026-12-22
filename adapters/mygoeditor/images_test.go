package mygoeditor

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	pixels "image/color"
	"image/png"
	"math/rand/v2"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/lhjZY/asaki-editor"
	"github.com/lhjZY/asaki-editor/settings"
)

// album is a host's pictures: each read waits until the test lets it go.
type album struct {
	sizes  map[string][2]int
	data   map[string][]byte
	free   bool // reads need not wait
	asked  chan string
	answer chan struct{}
	reads  atomic.Int32 // begun
}

func pngOf(w, h int, c pixels.Color) []byte {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := range w * h {
		img.Set(i%w, i/w, c)
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		panic(err)
	}
	return b.Bytes()
}

var blue = pixels.NRGBA{0x00, 0x90, 0xFF, 0xFF}

// imagePage opens text with the album's pictures.
func imagePage(t *testing.T, text string, a *album, w, h float32) (*testView, *ui.Tester) {
	t.Helper()
	a.asked, a.answer = make(chan string, 256), make(chan struct{})
	v := newPage(text)
	v.SetImages(&Images{
		Size: func(address string) (int, int, bool) {
			s, ok := a.sizes[address]
			return s[0], s[1], ok
		},
		Read: func(address string) (Picture, error) {
			a.reads.Add(1)
			a.asked <- address
			if !a.free {
				<-a.answer
			}
			if d := a.data[address]; d != nil {
				return Picture{Data: d}, nil
			}
			return Picture{}, errors.New("no such picture")
		},
	})
	v.Engine.Select(0, 0)
	tt := ui.NewTester(v.host, w, h)
	v.Engine.Clock = v.ctx.Now
	tt.Frame()
	return v, tt
}

// arrive lets n reads finish, or when they need not wait all there are,
// and shows them.
func (a *album) arrive(t *testing.T, v *testView, tt *ui.Tester, n int) {
	t.Helper()
	if !a.free {
		for range n {
			a.answer <- struct{}{}
		}
	}
	c := &v.pictures
	deadline := time.Now().Add(10 * time.Second)
	for ; ; runtime.Gosched() {
		c.mu.Lock()
		done := len(c.done)
		c.mu.Unlock()
		if done >= n && (!a.free || done == c.reading) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("no picture came")
		}
	}
	// A read is done a moment before it asks for the frame that shows it.
	for tt.Frame(); ; tt.Frame() {
		c.mu.Lock()
		left := len(c.done)
		c.mu.Unlock()
		if left == 0 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("no picture shown")
		}
		runtime.Gosched()
	}
}

func imageRow(t *testing.T, v *testView, n int) *paragraph {
	t.Helper()
	for _, row := range v.layout.rows {
		if row.line.Kind == editor.ImageLine {
			if n--; n < 0 {
				return row
			}
		}
	}
	t.Fatal("no picture's row")
	return nil
}

// middle is the centre of a picture on screen.
func middle(v *testView, row *paragraph) ui.Point {
	return ui.Point{X: v.left + row.image.X + row.image.W/2, Y: v.top + row.top + row.image.Y + row.image.H/2 - v.scroll}
}

func tops(v *testView) []float32 {
	var out []float32
	for _, row := range v.layout.rows {
		out = append(out, row.top)
	}
	return append(out, v.layout.height, v.scroll)
}

func TestImageLayout(t *testing.T) {
	a := &album{
		sizes: map[string][2]int{"small": {200, 100}, "wide": {3000, 1500}, "gone": {300, 90}},
		data:  map[string][]byte{"small": pngOf(200, 100, blue), "wide": pngOf(3000, 1500, blue), "new": pngOf(80, 400, blue)},
	}
	text := "上\n![](small)\n![](wide)\n![没了](gone)\n![](new)\n下"
	v, tt := imagePage(t, text, a, 900, 3000)
	column := v.width - 2*v.left
	for i, want := range [][2]float32{{200, 100}, {column, column / 2}, {300, 90}, {column, unknownHeight}} {
		if r := imageRow(t, v, i).image; r.W != want[0] || r.H != want[1] {
			t.Errorf("picture %d is %v×%v, want %v", i, r.W, r.H, want)
		}
	}
	before := tops(v)
	// Three come whose room was held, one missing: nothing moves. The one
	// of unknown size takes its own.
	a.arrive(t, v, tt, 4)
	settle(tt)
	if r := imageRow(t, v, 3).image; r.W != 80 || r.H != 400 {
		t.Fatal("size as read", r)
	}
	if after := tops(v); !slices.Equal(before[:5], after[:5]) {
		t.Fatal("the page moved", before, after)
	}
	pic := v.pictures.entries["wide"]
	if w, _ := pic.bitmap.Size(); w != imageWide || pic.width != 3000 {
		t.Fatal("decoded larger than a page shows", w, pic.width)
	}
	if e := v.pictures.entries["gone"]; !e.failed || e.bitmap != nil {
		t.Fatal("a missing picture")
	}
	// A narrower window shrinks what is wider than its column.
	tt.Resize(320, 3000)
	tt.Frame()
	column = v.width - 2*v.left
	if r := imageRow(t, v, 1).image; r.W != column || r.H != column/2 {
		t.Fatal("not shrunk", r, column)
	}
	if r := imageRow(t, v, 0).image; r.W != 200 {
		t.Fatal(r)
	}
	if u, w, e := tt.Untracked(), tt.OwnedWrites(), tt.StaticEffects(); len(u)+len(w)+len(e) > 0 {
		t.Fatal(u, w, e)
	}
}

// Without SetImages the view is what it was before there were images.
func TestNoImagesIsText(t *testing.T) {
	v, tt := newTester(t, "上\n![猫](cat.png)\n下", 800, 600)
	if v.Engine.Images() || !tt.HasText("![猫](cat.png)") && v.layout.rows[1].line.Kind != editor.Paragraph {
		t.Fatal(v.layout.rows[1].line.Kind)
	}
	if tt.DropFiles(ui.Point{X: 400, Y: 300}, "/a.png") {
		t.Fatal("took a file no one asked for")
	}
	// On and off again while shown.
	v.SetImages(&Images{})
	tt.Frame()
	row := imageRow(t, v, 0)
	if row.image.H != unknownHeight {
		t.Fatal(row.image)
	}
	v.SetImages(nil)
	tt.Frame()
	if v.layout.rows[1].line.Kind != editor.Paragraph || v.layout.rows[1].length != len([]rune("![猫](cat.png)")) {
		t.Fatal("still an object")
	}
}

// One address shown twice is read once and shares its bitmap; pictures
// out of reach are not read until the page nears them, and are let go
// once they take too much.
func TestImagesSharedAndBounded(t *testing.T) {
	a := &album{sizes: map[string][2]int{}, data: map[string][]byte{}, free: true}
	var text strings.Builder
	text.WriteString("![](p0)\n![](p0)\n")
	for i := range 40 {
		address := fmt.Sprintf("p%d", i)
		a.sizes[address] = [2]int{600, 600}
		a.data[address] = pngOf(16, 16, blue)
		text.WriteString("![](" + address + ")\n")
	}
	v, tt := imagePage(t, text.String(), a, 900, 700)
	reads := 0 // the first may be done within the page's first frame
	drain := func() {
		for v.pictures.reading > 0 {
			a.arrive(t, v, tt, v.pictures.reading)
			tt.Frame()
		}
		reads = int(a.reads.Load())
	}
	drain()
	if reads != 1+1 && reads != 1 { // p0, p0, p0 and perhaps the next
		t.Fatal("read", reads)
	}
	// As if each took a tenth of what may be kept.
	for y := float32(0); y < v.layout.height; y += 600 {
		v.SetScrollOffset(y)
		tt.Frame()
		drain()
		for _, e := range v.pictures.entries {
			if e.bitmap != nil {
				e.bytes = imageBudget / 10
			}
		}
	}
	tt.Frame()
	kept := 0
	for _, e := range v.pictures.entries {
		if e.bitmap != nil {
			kept++
		}
	}
	if reads != 40 || kept > 10 || kept < 3 {
		t.Fatal("read", reads, "kept", kept)
	}
	height := v.layout.height
	v.SetScrollOffset(0)
	tt.Frame()
	drain()
	if reads <= 40 || v.pictures.entries["p0"].bitmap == nil || v.layout.height != height {
		t.Fatal("not read again", reads)
	}
}

// What is above the caret's line may turn out larger; the line stays put.
func TestImageOfUnknownSizeMovesNoReader(t *testing.T) {
	a := &album{data: map[string][]byte{"new": pngOf(60, 500, blue)}}
	text := strings.Repeat("行\n", 5) + "![](new)\n" + strings.Repeat("行\n", 60)
	v, tt := imagePage(t, text, a, 900, 700)
	at := strings.Index(text, "![](new)") + len("![](new)\n行\n")
	v.Engine.Select(at, at)
	tt.Frame()
	settle(tt)
	v.SetScrollOffset(100)
	tt.Frame()
	before := lineTop(v, at)
	a.arrive(t, v, tt, 1)
	if imageRow(t, v, 0).image.H != 500 {
		t.Fatal("not its own size")
	}
	if y := lineTop(v, at); y != before {
		t.Fatal("the line moved", before, y)
	}
	settle(tt)
	if y := lineTop(v, at); y != before {
		t.Fatal("the line moved", before, y)
	}
}

func TestRefreshImages(t *testing.T) {
	a := &album{sizes: map[string][2]int{"p": {100, 50}}, data: map[string][]byte{}}
	v, tt := imagePage(t, "![画](p)\n下", a, 900, 700)
	a.arrive(t, v, tt, 1)
	if !v.pictures.entries["p"].failed {
		t.Fatal("missing")
	}
	for range 3 {
		tt.Frame()
	}
	if len(a.asked) != 1 {
		t.Fatal("asked again without being told to", len(a.asked))
	}
	a.data["p"] = pngOf(100, 80, blue)
	a.sizes["p"] = [2]int{100, 80}
	v.RefreshImages("p")
	tt.Frame()
	// Told again while it is being read: that answer is an old one.
	v.RefreshImages()
	tt.Frame()
	a.arrive(t, v, tt, 1)
	a.arrive(t, v, tt, 1)
	if e := v.pictures.entries["p"]; e.failed || e.bitmap == nil || imageRow(t, v, 0).image.H != 80 {
		t.Fatal("not shown", e, imageRow(t, v, 0).image)
	}
}

// Reads that end after the view has gone, or after its pictures changed
// hands, go nowhere.
func TestImageReadOutlivesView(t *testing.T) {
	a := &album{data: map[string][]byte{"p": pngOf(8, 8, blue)}}
	v, tt := imagePage(t, "![](p)", a, 900, 700)
	<-a.asked
	v.unmount()
	a.answer <- struct{}{}
	v.pictures.mu.Lock()
	left := len(v.pictures.done)
	v.pictures.mu.Unlock()
	if left != 0 || len(v.pictures.entries) != 0 {
		t.Fatal("kept for a view gone")
	}
	tt.Frame()
}

func TestClickSelectsImage(t *testing.T) {
	a := &album{sizes: map[string][2]int{"p": {400, 300}}, data: map[string][]byte{"p": pngOf(8, 6, blue)}, free: true}
	text := strings.Repeat("行\n", 30) + "![](p)\n" + strings.Repeat("行\n", 30)
	v, tt := imagePage(t, text, a, 900, 700)
	at := strings.Index(text, "![](p)")
	end := at + len("![](p)")
	c := settings.Default()
	c.Writing.Toolbar = true
	v.SetSettings(c)
	v.SetScrollOffset(imageRow(t, v, 0).top - 100)
	tt.Frame()
	a.arrive(t, v, tt, 0)
	settle(tt)
	row := imageRow(t, v, 0)
	if v.PointerCursor(xy(middle(v, row))) != style.CursorDefault {
		t.Fatal("cursor")
	}
	for _, clicks := range []int{1, 2, 3} {
		v.Engine.Select(0, 0)
		moved := clickAt(v, tt, middle(v, row), clicks, 0, 30)
		if sel := v.Engine.Selection(); sel != (editor.Selection{Anchor: at, Head: end}) || !v.imageSelected() {
			t.Fatal("not selected", sel)
		}
		if d := moved.drift(); d != 0 {
			t.Fatal("the page moved", d)
		}
		if v.toolbarOpen {
			t.Fatal("formats offered for a picture")
		}
	}
	// Beside the picture is after it, above it before it.
	p := middle(v, row)
	tt.ClickAt(ui.Point{X: v.left + 600, Y: p.Y})
	if sel := v.Engine.Selection(); sel != (editor.Selection{Anchor: end, Head: end}) {
		t.Fatal(sel)
	}
	tt.ClickAt(ui.Point{X: p.X, Y: p.Y - 154})
	if sel := v.Engine.Selection(); sel != (editor.Selection{Anchor: at, Head: at}) {
		t.Fatal(sel)
	}
	// A drag from it takes it whole, whichever way it goes.
	tt.Press(p, 0)
	tt.MoveTo(ui.Point{X: v.left + 1, Y: p.Y + 220})
	if s := v.Engine.Selected(); !strings.HasPrefix(s, "![](p)\n") {
		t.Fatalf("%q", s)
	}
	tt.MoveTo(ui.Point{X: v.left + 1, Y: p.Y - 220})
	if s := v.Engine.Selected(); !strings.HasSuffix(s, "\n![](p)") {
		t.Fatalf("%q", s)
	}
	tt.Release(ui.Point{X: v.left + 1, Y: p.Y - 220})
}

func TestKeysAroundImage(t *testing.T) {
	a := &album{sizes: map[string][2]int{"p": {400, 300}}}
	const text = "上面\n![](p)\n下面"
	v, tt := imagePage(t, text, a, 900, 700)
	at := len("上面\n")
	end := at + len("![](p)")
	head := func(want int, what string) {
		t.Helper()
		if h := v.Engine.Selection().Head; h != want {
			t.Fatalf("%s: caret at %d, want %d", what, h, want)
		}
	}
	x := len("上")
	v.Engine.Select(x, x)
	tt.Frame()
	for _, want := range []int{at, end, end + len("\n下")} {
		press(tt, moveDown, false)
		head(want, "down")
	}
	for _, want := range []int{end, at, x} {
		press(tt, moveUp, false)
		head(want, "up")
	}
	press(tt, moveRight, false)
	for _, want := range []int{at, end, end + 1} {
		press(tt, moveRight, false)
		head(want, "right")
	}
	press(tt, moveLeft, false)
	press(tt, moveLineStart, false)
	head(at, "line start")
	press(tt, moveLineEnd, false)
	head(end, "line end")
	press(tt, moveLeft, true)
	if v.Engine.Selected() != "![](p)" {
		t.Fatal(v.Engine.Selected())
	}
	// Copied, cut and pasted as it is written.
	tt.Command("copy")
	if tt.Clipboard() != "![](p)" {
		t.Fatal(tt.Clipboard())
	}
	tt.Command("cut")
	if v.Engine.Text() != "上面\n\n下面" {
		t.Fatalf("%q", v.Engine.Text())
	}
	tt.Command("paste")
	if v.Engine.Text() != text {
		t.Fatalf("%q", v.Engine.Text())
	}
	press(tt, deleteBackward, false)
	if v.Engine.Text() != "上面\n\n下面" {
		t.Fatalf("%q", v.Engine.Text())
	}
	tt.Command("undo")
	tt.Type("字")
	if v.Engine.Text() != "上面\n![](p)\n字\n下面" {
		t.Fatalf("%q", v.Engine.Text())
	}
}

// The caret beside a picture lies above or below it and stays in view
// however tall the picture is, in typewriter mode too.
func TestCaretBesideTallImage(t *testing.T) {
	for _, typewriter := range []bool{false, true} {
		a := &album{sizes: map[string][2]int{"p": {400, 2400}}}
		v, tt := imagePage(t, strings.Repeat("行\n", 8)+"![](p)\n下", a, 900, 700)
		c := settings.Default()
		c.Writing.Typewriter = typewriter
		v.SetSettings(c)
		tt.Frame()
		for step := range 14 {
			if step < 11 {
				press(tt, moveDown, false)
			} else {
				press(tt, moveUp, false)
			}
			settle(tt)
			r := v.caret.Value()
			if y := r[1] + v.top - v.scroll; y < 0 || y+r[3] > 700 {
				t.Fatalf("typewriter %v step %d: caret at %v", typewriter, step, y)
			}
		}
		row := imageRow(t, v, 0)
		at := row.line.Start
		v.Engine.Select(at, at)
		tt.Frame()
		settle(tt)
		if r := v.caret.Value(); r[2] != 400 || r[3] != caretWidth || r[1] >= row.top+row.image.Y {
			t.Fatal("before", r)
		}
		v.Engine.Select(at+len("![](p)"), at+len("![](p)"))
		v.RevealCaret()
		tt.Frame()
		settle(tt)
		if r := v.caret.Value(); r[1] <= row.top+row.image.Y+row.image.H {
			t.Fatal("after", r)
		}
		// Paging gets past it.
		v.Engine.Select(at, at)
		press(tt, movePageDown, false)
		press(tt, movePageDown, false)
		if v.Engine.Selection().Head < at+len("![](p)") {
			t.Fatal("stuck before it")
		}
	}
}

// Composing beside a picture shows on the line the text will take, and
// the picture stays.
func TestComposeBesideImage(t *testing.T) {
	for _, c := range []struct {
		a, b     int
		want     string
		pictures int
	}{
		{len("上\n"), len("上\n"), "上\n好\n![](p)\n下", 1},
		{len("上\n![](p)"), len("上\n![](p)"), "上\n![](p)\n好\n下", 1},
		{len("上\n"), len("上\n![](p)"), "上\n好\n下", 0},
		{len("上\n![](p)"), len("上\n![](p)\n下"), "上\n![](p)\n好", 1},
		{0, len("上\n"), "好\n![](p)\n下", 1},
	} {
		a := &album{sizes: map[string][2]int{"p": {400, 100}}}
		v, tt := imagePage(t, "上\n![](p)\n下", a, 900, 700)
		v.Engine.Select(c.a, c.b)
		tt.Frame()
		tt.Compose("hao", 3)
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		n := 0
		var composed *paragraph
		for _, row := range v.layout.rows {
			if row.line.Kind == editor.ImageLine {
				n++
			}
			if row.text != noText && row.length >= 3 {
				composed = row
			}
		}
		if n != c.pictures || composed == nil {
			t.Fatalf("%q: %d pictures", c.want, n)
		}
		caret := v.layout.caret(v.visual(v.Selection().Caret()))
		if caret.Y < composed.top || caret.Y+caret.H > composed.top+composed.height+1 || caret.X == 0 {
			t.Fatalf("%q: the caret is off what is composed: %v in %v+%v", c.want, caret, composed.top, composed.height)
		}
		tt.Type("好")
		tt.Frame()
		if v.Engine.Text() != c.want || len(v.layout.rows) != v.Engine.LineCount() {
			t.Fatalf("%q, want %q", v.Engine.Text(), c.want)
		}
	}
}

func TestPasteImages(t *testing.T) {
	data := pngOf(4, 4, blue)
	files := func(paths ...string) transfer.Data {
		d, err := transfer.FileData(paths...)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	v := newPage("正文")
	var got []ImageInput
	v.OnImages = func(in ImageInput) { got = append(got, in) }
	v.SetImages(&Images{})
	tt := ui.NewTester(v.host, 800, 600)
	v.Engine.Clock = v.ctx.Now
	tt.Frame()

	tt.SetClipboardData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, data))))
	tt.Command("paste")
	if len(got) != 1 || !bytes.Equal(got[0].PNG, data) || got[0].Dropped || v.Engine.Text() != "正文" {
		t.Fatal(len(got), v.Engine.Text())
	}
	// The host answers later, off the UI thread, once more was typed.
	tt.Type("后")
	v.ctx.Post(func() { v.InsertImages(got[0].At, editor.Image{Alt: "图", Address: "m/1.png"}) })
	tt.Frame()
	if v.Engine.Text() != "正文后\n![图](m/1.png)" {
		t.Fatalf("%q", v.Engine.Text())
	}
	tt.Command("undo")
	if v.Engine.Text() != "正文后" {
		t.Fatalf("%q", v.Engine.Text())
	}

	tt.SetClipboardData(files("/tmp/a.PNG", "/tmp/b.txt", "/tmp/c.jpeg"))
	tt.Command("paste")
	if len(got) != 2 || !slices.Equal(got[1].Files, []string{"/tmp/a.PNG", "/tmp/c.jpeg"}) {
		t.Fatal(got[1:])
	}
	// Text with a picture of itself is text, and so is a plain paste.
	tt.SetClipboardData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.Text, []byte("字")), transfer.Bytes(transfer.PNG, data))))
	tt.Command("paste")
	if len(got) != 2 || v.Engine.Text() != "正文后字" {
		t.Fatalf("%q", v.Engine.Text())
	}
	// Another document came before the host answered.
	v.Engine.Document = "乙"
	v.Engine.Load("别的")
	tt.Frame()
	if v.InsertImages(got[1].At, editor.Image{Address: "a"}) || v.Engine.Text() != "别的" {
		t.Fatalf("%q", v.Engine.Text())
	}
	v.Engine.ReadOnly = true
	tt.SetClipboardData(files("/tmp/a.png"))
	tt.Command("paste")
	if len(got) != 2 || v.InsertImages(nil, editor.Image{Address: "a"}) {
		t.Fatal("read-only")
	}
}

func TestDropImages(t *testing.T) {
	v := newPage("一\n二\n三\n```\n码\n```")
	var got []ImageInput
	v.OnImages = func(in ImageInput) { got = append(got, in) }
	v.SetImages(&Images{Size: func(string) (int, int, bool) { return 100, 40, true }})
	tt := ui.NewTester(v.host, 800, 600)
	v.Engine.Clock = v.ctx.Now
	tt.Frame()
	at := func(row int, down float32) ui.Point {
		r := v.layout.rows[row]
		return ui.Point{X: 300, Y: v.top + r.top + r.height*down - v.scroll}
	}
	tt.DragFiles(at(1, 0.8))
	if !v.dropping {
		t.Fatal("no line shows where they go")
	}
	if off, y := v.dropSpot(); off != len("一\n二") || y != v.layout.rows[2].top {
		t.Fatal(off, y)
	}
	tt.DragFilesOut()
	if v.dropping {
		t.Fatal("the line stayed")
	}
	if !tt.DropFiles(at(1, 0.2), "/x/a.png", "/x/readme.md") || len(got) != 1 || !got[0].Dropped || !slices.Equal(got[0].Files, []string{"/x/a.png"}) {
		t.Fatal(got)
	}
	v.InsertImages(got[0].At, editor.Image{Address: "a"})
	tt.Frame()
	if want := "一\n![](a)\n二\n三\n```\n码\n```"; v.Engine.Text() != want || v.dropping {
		t.Fatalf("%q", v.Engine.Text())
	}
	// A code block is one thing to drop beside.
	for _, c := range []struct {
		row  int
		want string
	}{{4, "三\n![](a)\n```\n码\n```"}, {6, "三\n```\n码\n```\n![](a)"}} {
		tt.Command("undo")
		tt.Frame()
		tt.DropFiles(at(c.row-1, 0.5), "/x/a.png")
		v.InsertImages(got[len(got)-1].At, editor.Image{Address: "a"})
		tt.Frame()
		if !strings.HasSuffix(v.Engine.Text(), c.want) {
			t.Fatalf("%q", v.Engine.Text())
		}
	}
	n := len(got)
	tt.DropFiles(at(1, 0.2), "/x/readme.md")
	v.Engine.ReadOnly = true
	tt.DropFiles(at(1, 0.2), "/x/a.png")
	if len(got) != n || v.dropping {
		t.Fatal("handed over what it should not")
	}
}

// A picture stored late and put in above the reader leaves the page where
// it is; one the caret waits for is followed.
func TestLateImageKeepsThePage(t *testing.T) {
	v := newPage(strings.Repeat("一行文字\n", 80))
	v.SetImages(&Images{Size: func(string) (int, int, bool) { return 300, 500, true }})
	tt := ui.NewTester(v.host, 900, 700)
	v.Engine.Clock = v.ctx.Now
	v.Engine.Select(0, 0)
	tt.Frame()
	at := v.Engine.Place()
	mid := 50 * len("一行文字\n")
	v.Engine.Select(mid, mid)
	v.RevealCaret()
	tt.Frame()
	settle(tt)
	y := lineTop(v, mid)
	if !v.InsertImages(at, editor.Image{Address: "p"}) {
		t.Fatal("refused")
	}
	tt.Frame()
	settle(tt)
	head := v.Engine.Selection().Head
	if head != mid+len("![](p)\n") || abs(lineTop(v, head)-y) > 0.01 {
		t.Fatal("the reader's line moved", y, lineTop(v, head))
	}
	if !v.InsertImages(nil, editor.Image{Address: "p"}) {
		t.Fatal("refused")
	}
	tt.Frame()
	settle(tt)
	if r := v.caret.Value(); r[1]+v.top-v.scroll > 700 {
		t.Fatal("not followed", r[1]+v.top-v.scroll)
	}
}

// An input method finishes what it composes before a picture goes in.
func TestLateImageWaitsForComposition(t *testing.T) {
	v := newPage("正文")
	v.SetImages(&Images{})
	tt := ui.NewTester(v.host, 900, 700)
	v.Engine.Clock = v.ctx.Now
	tt.Frame()
	at := v.Engine.Place()
	tt.Compose("hao", 3)
	if !v.InsertImages(at, editor.Image{Address: "p"}) || v.Engine.Text() != "正文" || !v.composing() {
		t.Fatalf("%q", v.Engine.Text())
	}
	tt.Type("好")
	tt.Frame()
	if v.Engine.Text() != "正文好\n![](p)" {
		t.Fatalf("%q", v.Engine.Text())
	}
	// The view goes while one waits: the picture is not lost.
	tt.Compose("ni", 2)
	v.InsertImages(nil, editor.Image{Address: "q"})
	v.unmount()
	if v.Engine.Text() != "正文好\n![](q)\n![](p)" {
		t.Fatalf("%q", v.Engine.Text())
	}
	// And one stored after it went still finds its text.
	if !v.InsertImages(nil, editor.Image{Address: "r"}) || v.Engine.Text() != "正文好\n![](q)\n![](r)\n![](p)" {
		t.Fatalf("%q", v.Engine.Text())
	}
}

// Written by hand, a picture stays text until the caret leaves it, and
// then moves nothing the reader looks at.
func TestImageByHand(t *testing.T) {
	a := &album{sizes: map[string][2]int{"p": {300, 200}}}
	v, tt := imagePage(t, "\n下面\n"+strings.Repeat("再下\n", 60), a, 900, 700)
	for _, r := range "![猫](p" {
		tt.Type(string(r))
	}
	tt.Frame()
	if !strings.HasPrefix(v.Engine.Text(), "![猫](p)\n下面\n") || v.layout.rows[0].line.Kind != editor.Paragraph {
		t.Fatalf("%q %s", v.Engine.Text(), v.layout.rows[0].line.Kind)
	}
	at := len("![猫](p)\n下")
	c := clickAt(v, tt, ui.Point{X: v.left + 20, Y: lineTop(v, at) + 8}, 1, 0, 20)
	if v.layout.rows[0].line.Kind != editor.ImageLine {
		t.Fatal(v.layout.rows[0].line.Kind)
	}
	if c.drift() > 0.01 || v.scroll < 150 {
		t.Fatal("moved", c.drift(), v.scroll)
	}
}

// Rows spliced after edits match rows laid out from scratch, pictures
// among them.
func TestSplicedImagesMatchFresh(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	start := strings.Repeat("一段文字\n![](p)\n- 项\n![](q)\n![](p)\n```\n码\n```\n", 4)
	a := &album{sizes: map[string][2]int{"p": {300, 200}, "q": {2000, 500}}}
	v, tt := imagePage(t, start, a, 700, 500)
	for round := range 300 {
		e := v.Engine
		for !e.Select(r.IntN(e.Len()+1), e.Selection().Head) {
		}
		if r.IntN(3) > 0 {
			e.Select(e.Selection().Anchor, e.Selection().Anchor)
		}
		switch r.IntN(9) {
		case 0, 1:
			tt.Type("字")
		case 8:
			for i, n := r.IntN(e.LineCount()), 0; n < e.LineCount(); i, n = (i+1)%e.LineCount(), n+1 {
				if e.SetImageWidth(i, []int{0, 120, 5000}[r.IntN(3)]) {
					break
				}
			}
		case 2:
			press(tt, deleteBackward, false)
		case 3:
			press(tt, deleteForward, false)
		case 4:
			tt.Key(0, ui.KeyEnter)
		case 5:
			v.InsertImages(nil, editor.Image{Address: "q"})
		case 6:
			tt.Command("undo")
		case 7:
			tt.Command("redo")
		}
		tt.Advance(time.Second)
		tt.Frame()
		settle(tt)
		if round%10 > 0 {
			continue
		}
		b := &album{sizes: a.sizes}
		fresh, ft := imagePage(t, e.Text(), b, 700, 500)
		fresh.Engine.Select(e.Selection().Anchor, e.Selection().Head)
		ft.Frame()
		settle(ft)
		sameRows(t, round, v, fresh)
	}
}

func BenchmarkTypingAmongImages(b *testing.B) {
	v := newPage(strings.Repeat("一段文字，写在两张图之间。\n![](p)\n", 2500))
	v.SetImages(&Images{Size: func(string) (int, int, bool) { return 1200, 800, true }})
	tt := ui.NewTester(v.host, 900, 700)
	v.Engine.Clock = v.ctx.Now
	at := strings.Index(v.Engine.Text()[v.Engine.Len()/2:], "\n一") + v.Engine.Len()/2 + 1
	v.Engine.Select(at, at)
	v.follow = true
	tt.Frame()
	settle(tt)
	b.ResetTimer()
	for range b.N {
		tt.Type("字")
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
}
