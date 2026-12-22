package main

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/egoist/mygo/ui"
	"github.com/lhjZY/asaki-editor"
	"github.com/lhjZY/asaki-editor/adapters/mygoeditor"
)

// shelf keeps the note's pictures in memory, by the address the note has
// for each, as a host keeps files. The view reads it off the main thread.
type shelf struct {
	mu       sync.Mutex
	pictures map[string]stored
}

type stored struct {
	width, height int
	data          []byte
}

func newShelf() *shelf {
	s := &shelf{pictures: map[string]stored{}}
	s.pictures["media/evening.png"] = evening()
	return s
}

func (s *shelf) get(address string) (stored, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.pictures[address]
	return p, ok
}

// add stores a picture and returns its address.
func (s *shelf) add(data []byte) (string, error) {
	b, err := ui.DecodeBitmap(data)
	if err != nil {
		return "", err
	}
	w, h := b.Size()
	address := fmt.Sprintf("media/%x", sha256.Sum256(data))
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pictures[address] = stored{w, h, data}
	return address, nil
}

func (s *shelf) images() *mygoeditor.Images {
	return &mygoeditor.Images{
		Size: func(address string) (int, int, bool) {
			p, ok := s.get(address)
			return p.width, p.height, ok
		},
		Read: func(address string) (mygoeditor.Picture, error) {
			p, ok := s.get(address)
			if !ok {
				return mygoeditor.Picture{}, errors.New("no such picture")
			}
			return mygoeditor.Picture{Data: p.data}, nil
		},
	}
}

// receive stores what was pasted or dropped off the main thread, then puts
// it in the note.
func (p *playground) receive(in mygoeditor.ImageInput) {
	post := p.ctx.Post
	go func() {
		var images []editor.Image
		if in.PNG != nil {
			if address, err := p.shelf.add(in.PNG); err == nil {
				images = append(images, editor.Image{Address: address})
			}
		}
		for _, path := range in.Files {
			data, err := os.ReadFile(path)
			if err != nil {
				continue
			}
			if address, err := p.shelf.add(data); err == nil {
				name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
				images = append(images, editor.Image{Alt: name, Address: address})
			}
		}
		post(func() { p.InsertImages(in.At, images...) })
	}()
}

// evening draws the sample's picture: hills under a low sun.
func evening() stored {
	const w, h = 1200, 640
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	mix := func(a, b color.NRGBA, t float64) color.NRGBA {
		t = min(1, max(0, t))
		f := func(x, y uint8) uint8 { return uint8(float64(x) + (float64(y)-float64(x))*t) }
		return color.NRGBA{f(a.R, b.R), f(a.G, b.G), f(a.B, b.B), 255}
	}
	high, low := color.NRGBA{0x3E, 0x63, 0xDD, 255}, color.NRGBA{0xFF, 0xBA, 0x18, 255}
	near, far := color.NRGBA{0x1D, 0x21, 0x40, 255}, color.NRGBA{0x5B, 0x5B, 0xD6, 255}
	for y := range h {
		for x := range w {
			c := mix(high, low, float64(y)/420)
			if d := math.Hypot(float64(x-820), float64(y-330)); d < 71 {
				c = mix(color.NRGBA{0xFF, 0xF7, 0xC2, 255}, c, d-70)
			}
			for i := range 3 {
				t := float64(i) / 2
				ridge := 360 + 90*t + 46*math.Sin(float64(x)/(170-40*t)+2.1*float64(i)) + 18*math.Sin(float64(x)/61+float64(i))
				if d := float64(y) - ridge; d > 0 {
					c = mix(c, mix(far, near, t), d)
				}
			}
			img.SetNRGBA(x, y, c)
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		panic(err)
	}
	return stored{w, h, b.Bytes()}
}
