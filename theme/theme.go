// Package theme is the editor's colours as one value. The defaults are
// Radix Colors (gray, blue, grass, violet, orange, red and amber), light
// and dark; a host may start from either and change any colour.
//
// A theme is only paint: switching it never reparses the Markdown or
// touches the text, the selection or the undo history.
package theme

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// Color is sRGB with an alpha byte, 255 opaque. Its text form is
// "#RRGGBB" or, when not opaque, "#RRGGBBAA".
type Color struct{ R, G, B, A uint8 }

// Hex parses "#RGB", "#RRGGBB" or "#RRGGBBAA".
func Hex(s string) (Color, error) {
	h := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(h) == 3 {
		h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
	}
	if len(h) != 6 && len(h) != 8 {
		return Color{}, fmt.Errorf("theme: %q is not a colour", s)
	}
	n, err := strconv.ParseUint(h, 16, 32)
	if err != nil {
		return Color{}, fmt.Errorf("theme: %q is not a colour", s)
	}
	if len(h) == 6 {
		return Color{uint8(n >> 16), uint8(n >> 8), uint8(n), 255}, nil
	}
	return Color{uint8(n >> 24), uint8(n >> 16), uint8(n >> 8), uint8(n)}, nil
}

func mustHex(s string) Color {
	c, err := Hex(s)
	if err != nil {
		panic(err)
	}
	return c
}

// Alpha is c at alpha a, from 0 to 1.
func (c Color) Alpha(a float32) Color {
	c.A = uint8(min(1, max(0, a))*255 + 0.5)
	return c
}

// Opacity is the alpha from 0 to 1.
func (c Color) Opacity() float32 { return float32(c.A) / 255 }

func (c Color) String() string {
	if c.A == 255 {
		return fmt.Sprintf("#%02X%02X%02X", c.R, c.G, c.B)
	}
	return fmt.Sprintf("#%02X%02X%02X%02X", c.R, c.G, c.B, c.A)
}

func (c Color) MarshalText() ([]byte, error) { return []byte(c.String()), nil }

func (c *Color) UnmarshalText(b []byte) error {
	v, err := Hex(string(b))
	if err == nil {
		*c = v
	}
	return err
}

// Theme names each colour by what it is for.
type Theme struct {
	Dark bool `json:"dark"` // for the system's own controls and scrollbars

	Background Color `json:"background"`
	Text       Color `json:"text"`
	Secondary  Color `json:"secondary"` // markers, quotes, H6, struck text, language hints

	Caret       Color `json:"caret"`     // also the composition underline
	Selection   Color `json:"selection"` // drawn over text, so not opaque
	Unfocused   Color `json:"unfocused"` // the selection while focus is elsewhere
	Link        Color `json:"link"`
	TaskBorder  Color `json:"taskBorder"`
	TaskChecked Color `json:"taskChecked"`
	TaskCheck   Color `json:"taskCheck"` // the tick on a checked box

	CodeBackground   Color  `json:"codeBackground"`
	CodeBorder       Color  `json:"codeBorder"`
	InlineBackground Color  `json:"inlineBackground"` // inline code
	Syntax           Syntax `json:"syntax"`

	Correction Color `json:"correction"` // the flash after an automatic correction
	Deletion   Color `json:"deletion"`   // a pair the next Backspace removes
	Error      Color `json:"error"`      // problems in dialogs

	Overlay Overlay `json:"overlay"`
}

// Syntax colours code tokens; each keeps 4.5:1 on CodeBackground.
type Syntax struct {
	Keyword  Color `json:"keyword"`
	Function Color `json:"function"` // and types
	String   Color `json:"string"`
	Comment  Color `json:"comment"`
	Number   Color `json:"number"` // and constants and escapes
	Invalid  Color `json:"invalid"`
}

// Overlay colours what floats over the text: the toolbar, the link
// dialog, menus' buttons and the link tooltip.
type Overlay struct {
	Background  Color `json:"background"`
	Text        Color `json:"text"`
	Hover       Color `json:"hover"`
	Border      Color `json:"border"`
	Tooltip     Color `json:"tooltip"`
	TooltipText Color `json:"tooltipText"`
	Shadow      Color `json:"shadow"`
}

// Light is Radix's light scale: gray 1 page, gray 12 text, blue 9 accent.
func Light() Theme {
	return Theme{
		Background: mustHex("#FCFCFC"), Text: mustHex("#202020"), Secondary: mustHex("#646464"),
		Caret: mustHex("#0090FF"), Selection: mustHex("#0090FF").Alpha(0.17), Unfocused: mustHex("#8D8D8D").Alpha(0.2),
		Link: mustHex("#0D74CE"), TaskBorder: mustHex("#8D8D8D"), TaskChecked: mustHex("#0090FF"), TaskCheck: mustHex("#FCFCFC"),
		CodeBackground: mustHex("#F9F9F9"), CodeBorder: mustHex("#D9D9D9"), InlineBackground: mustHex("#F0F0F0"),
		Syntax: Syntax{
			Keyword: mustHex("#6550B9"), Function: mustHex("#0D74CE"), String: mustHex("#2A7E3B"),
			Comment: mustHex("#646464"), Number: mustHex("#AB4A00"), Invalid: mustHex("#CE2C31"),
		},
		Correction: mustHex("#FFC53D"), Deletion: mustHex("#E5484D").Alpha(0.22), Error: mustHex("#CE2C31"),
		Overlay: Overlay{
			Background: mustHex("#FFFFFF"), Text: mustHex("#202020"), Hover: mustHex("#F0F0F0"), Border: mustHex("#D9D9D9"),
			Tooltip: mustHex("#202020"), TooltipText: mustHex("#FCFCFC"), Shadow: mustHex("#000000").Alpha(0.1),
		},
	}
}

// Dark is Radix's dark scale, the same steps as Light.
func Dark() Theme {
	return Theme{
		Dark:       true,
		Background: mustHex("#111111"), Text: mustHex("#EEEEEE"), Secondary: mustHex("#B4B4B4"),
		Caret: mustHex("#70B8FF"), Selection: mustHex("#70B8FF").Alpha(0.17), Unfocused: mustHex("#6E6E6E").Alpha(0.25),
		Link: mustHex("#70B8FF"), TaskBorder: mustHex("#6E6E6E"), TaskChecked: mustHex("#70B8FF"), TaskCheck: mustHex("#111111"),
		CodeBackground: mustHex("#222222"), CodeBorder: mustHex("#3A3A3A"), InlineBackground: mustHex("#2A2A2A"),
		Syntax: Syntax{
			Keyword: mustHex("#BAA7FF"), Function: mustHex("#70B8FF"), String: mustHex("#71D083"),
			Comment: mustHex("#B4B4B4"), Number: mustHex("#FFAE56"), Invalid: mustHex("#FF9592"),
		},
		Correction: mustHex("#FFC53D"), Deletion: mustHex("#E5484D").Alpha(0.22), Error: mustHex("#FF9592"),
		Overlay: Overlay{
			Background: mustHex("#222222"), Text: mustHex("#EEEEEE"), Hover: mustHex("#313131"), Border: mustHex("#484848"),
			Tooltip: mustHex("#202020"), TooltipText: mustHex("#FCFCFC"), Shadow: mustHex("#000000").Alpha(0.1),
		},
	}
}

// For is Dark when dark is true, else Light.
func For(dark bool) Theme {
	if dark {
		return Dark()
	}
	return Light()
}

// Decode reads a host's theme over base: colours the data leaves out keep
// base's. A colour that does not parse is an error and nothing changes.
func Decode(data []byte, base Theme) (Theme, error) {
	t := base
	if err := json.Unmarshal(data, &t); err != nil {
		return base, err
	}
	return t, nil
}
