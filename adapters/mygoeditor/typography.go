package mygoeditor

import (
	"math"
	"strings"

	"github.com/lhjZY/asaki-editor/settings"
)

const (
	defaultSize = settings.DefaultSize
	minSize     = settings.MinSize
	maxSize     = settings.MaxSize
)

// typography holds the D23 and D24 settings. An empty family is the
// system's own font. The struct is comparable, so a change is detected by
// comparing it with the copy the layout was made from.
type typography struct {
	cjk, latin, code string
	size, leading    float32
	column           int
	// Whether headings always show their marks, and lists are set in by
	// level (D40).
	headingMarks, listSteps bool
}

// headingSize keeps D17's ratios: with 17px prose, H1–H3 are 28, 24 and
// 20px and H4–H6 share the prose size.
func (t typography) headingSize(level int) float32 {
	ratio := [...]float32{1, 28.0 / 17, 24.0 / 17, 20.0 / 17, 1, 1, 1}[level]
	return float32(math.Round(float64(t.size * ratio)))
}

// prose lists the Latin family before the CJK one. Text takes each
// character from the first family that has it, so Latin letters, digits
// and punctuation come from the Latin font and Han, kana, Hangul and
// full-width punctuation fall through to the CJK font, then the system's.
func (t typography) prose() string {
	if t.cjk == "" && t.latin == "" {
		return ""
	}
	return families(or(t.latin, "system-ui"), t.cjk)
}

// mono serves inline code and code blocks. CJK in comments and strings
// still uses the chosen CJK font.
func (t typography) mono() string {
	return families(t.code, "monospace", t.cjk)
}

func or(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}

func families(names ...string) string {
	var out []string
	for _, n := range names {
		if n != "" {
			out = append(out, n)
		}
	}
	return strings.Join(out, ", ")
}

// margin centers the writing column in a window of the given width,
// keeping at least 24px on either side, or 12 when embedded in a page.
func (t typography) margin(width float32, embedded bool) float32 {
	least := float32(24)
	if embedded {
		least = 12
	}
	column := settings.Widths[t.column].Pixels()
	if column == 0 {
		return least
	}
	return max(least, (width-column)/2)
}

// zoom steps the prose size like ⌘+ and ⌘−. The result stays in range.
func (t *typography) zoom(step float32) bool {
	next := t.size + step
	if step == 0 {
		next = defaultSize
	}
	next = min(maxSize, max(minSize, next))
	if next == t.size {
		return false
	}
	t.size = next
	return true
}
