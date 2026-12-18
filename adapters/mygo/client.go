// Package mygo bridges MyGo text services to the Markdown engine.
package mygo

import (
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/lhjZY/asaki-editor"
)

var _ ui.TextInputClient = (*Client)(nil)

// Client belongs to one view. Geometry callbacks operate in UTF-16 display
// coordinates and must use the current layout, including provisional text.
type Client struct {
	Engine  *editor.Editor
	Bounds  func(ui.TextInputRange) (ui.Rect, ui.TextInputRange, bool)
	HitTest func(ui.Point) (int, bool)
	mark    *composition
}

type composition struct {
	version  uint64
	original editor.Selection
	from, to int // byte range in the unchanged source
	text     string
	selected ui.TextInputRange // UTF-16 within text
}

func (c *Client) current() *composition {
	if m := c.mark; m != nil && (m.version != c.Engine.Version() || m.original != c.Engine.Selection()) {
		return nil
	}
	return c.mark
}

// Display includes the composition. For copying or saving use Engine instead.
func (c *Client) Display() string {
	s := c.Engine.Text()
	if m := c.current(); m != nil {
		return s[:m.from] + m.text + s[m.to:]
	}
	return s
}

func byteRange(s string, r ui.TextInputRange) (int, int) {
	a := ui.UTF16ByteOffset(s, max(0, r.Start))
	return a, max(a, ui.UTF16ByteOffset(s, max(0, r.End)))
}

func units(s string, a, b int) ui.TextInputRange {
	start := ui.UTF16Len(s[:a])
	return ui.TextInputRange{Start: start, End: start + ui.UTF16Len(s[a:b])}
}

func (c *Client) TextForRange(r ui.TextInputRange) (string, ui.TextInputRange) {
	s := c.Display()
	a, b := byteRange(s, r)
	return s[a:b], units(s, a, b)
}

func (c *Client) MarkedRange() (ui.TextInputRange, bool) {
	m := c.current()
	if m == nil {
		return ui.TextInputRange{}, false
	}
	start := c.Engine.UTF16Offset(m.from)
	return ui.TextInputRange{Start: start, End: start + ui.UTF16Len(m.text)}, true
}

func (c *Client) Selection() ui.TextInputSelection {
	if r, ok := c.MarkedRange(); ok {
		sel := c.mark.selected
		sel.Start += r.Start
		sel.End += r.Start
		return ui.TextInputSelection{Range: sel}
	}
	sel := c.Engine.Selection()
	a, b := sel.Bounds()
	start := c.Engine.UTF16Offset(a)
	end := start
	if a != b {
		end = c.Engine.UTF16Offset(b)
	}
	return ui.TextInputSelection{Range: ui.TextInputRange{Start: start, End: end}, Reversed: sel.Anchor > sel.Head}
}

// A replacement may target only part of the marked text. Keep the rest of
// the preview and map the union back to a single source replacement.
func (c *Client) replacement(r *ui.TextInputRange, text string) (from, to int, insert string, prefix int) {
	m := c.mark
	if r == nil {
		if m != nil {
			return m.from, m.to, text, 0
		}
		a, b := c.Engine.Selection().Bounds()
		return a, b, text, 0
	}
	s := c.Display()
	a, b := byteRange(s, *r)
	if m == nil {
		return a, b, text, 0
	}
	end := m.from + len(m.text)
	left, right := min(a, m.from), max(end, b)
	return left, m.to + right - end, s[left:a] + text + s[b:right], ui.UTF16Len(s[left:a])
}

func (c *Client) SetMarkedText(r *ui.TextInputRange, text string, selected ui.TextInputRange) {
	if !utf8.ValidString(text) {
		return
	}
	if c.mark != nil && c.current() == nil {
		c.Cancel()
		return
	}
	if text == "" && r == nil {
		c.Cancel()
		return
	}
	a, b, insert, prefix := c.replacement(r, text)
	x, y := byteRange(text, selected)
	sel := units(text, x, y)
	sel.Start += prefix
	sel.End += prefix
	// Composition owns Backspace while it lasts, so a pending pair deletion
	// from before it can no longer be confirmed.
	c.Engine.CancelProtection()
	c.mark = &composition{version: c.Engine.Version(), original: c.Engine.Selection(), from: a, to: b, text: insert, selected: sel}
}

func (c *Client) ReplaceText(r *ui.TextInputRange, text string) {
	if c.mark != nil && c.current() == nil {
		c.Cancel()
		return
	}
	if c.mark != nil && r == nil && text == "" {
		c.Cancel()
		return
	}
	a, b, insert, _ := c.replacement(r, text)
	c.mark = nil
	c.Engine.Commit(a, b, insert)
}

func (c *Client) UnmarkText() {
	if m := c.current(); m != nil {
		c.ReplaceText(nil, m.text)
	} else {
		c.Cancel()
	}
}

// Cancel discards provisional text and preserves the original selection.
func (c *Client) Cancel() { c.mark = nil }

func (c *Client) BoundsForRange(r ui.TextInputRange) (ui.Rect, ui.TextInputRange, bool) {
	if c.Bounds != nil {
		return c.Bounds(r)
	}
	return ui.Rect{}, ui.TextInputRange{}, false
}

func (c *Client) IndexForPoint(p ui.Point) (int, bool) {
	if c.HitTest != nil {
		return c.HitTest(p)
	}
	return 0, false
}

// Preedit describes a temporary replacement in source bytes for renderers
// that retain existing styles while the input method is composing.
func (c *Client) Preedit() (from, to int, text string, active bool) {
	if m := c.current(); m != nil {
		return m.from, m.to, m.text, true
	}
	return 0, 0, "", false
}
