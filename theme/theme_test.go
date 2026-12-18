package theme

import (
	"encoding/json"
	"math"
	"testing"
)

func TestHex(t *testing.T) {
	for in, want := range map[string]Color{
		"#0090FF":   {0, 0x90, 0xFF, 255},
		"0090ff":    {0, 0x90, 0xFF, 255},
		"#FFF":      {255, 255, 255, 255},
		"#0090FF2B": {0, 0x90, 0xFF, 0x2B},
	} {
		if got, err := Hex(in); err != nil || got != want {
			t.Errorf("%s: %v %v", in, got, err)
		}
	}
	for _, bad := range []string{"", "#12", "#GGGGGG", "blue"} {
		if _, err := Hex(bad); err == nil {
			t.Errorf("%q parsed", bad)
		}
	}
	if s := (Color{0, 0x90, 0xFF, 0}).Alpha(0.17).String(); s != "#0090FF2B" {
		t.Fatal(s)
	}
}

func luminance(c Color) float64 {
	ch := func(v uint8) float64 {
		x := float64(v) / 255
		if x <= 0.04045 {
			return x / 12.92
		}
		return math.Pow((x+0.055)/1.055, 2.4)
	}
	return 0.2126*ch(c.R) + 0.7152*ch(c.G) + 0.0722*ch(c.B)
}

func contrast(a, b Color) float64 {
	x, y := luminance(a)+0.05, luminance(b)+0.05
	return max(x, y) / min(x, y)
}

// Text colours keep WCAG's 4.5:1 on what they are drawn on.
func TestContrast(t *testing.T) {
	for _, th := range []Theme{Light(), Dark()} {
		s := th.Syntax
		for name, c := range map[string]Color{"keyword": s.Keyword, "function": s.Function, "string": s.String, "comment": s.Comment, "number": s.Number, "invalid": s.Invalid} {
			if r := contrast(c, th.CodeBackground); r < 4.5 {
				t.Errorf("dark %v %s: %.2f", th.Dark, name, r)
			}
		}
		for name, c := range map[string]Color{"text": th.Text, "secondary": th.Secondary, "link": th.Link, "error": th.Error} {
			if r := contrast(c, th.Background); r < 4.5 {
				t.Errorf("dark %v %s: %.2f", th.Dark, name, r)
			}
		}
		if r := contrast(th.Overlay.Text, th.Overlay.Background); r < 4.5 {
			t.Errorf("dark %v overlay: %.2f", th.Dark, r)
		}
		if r := contrast(th.Overlay.TooltipText, th.Overlay.Tooltip); r < 4.5 {
			t.Errorf("dark %v tooltip: %.2f", th.Dark, r)
		}
	}
}

func TestJSON(t *testing.T) {
	data, err := json.Marshal(Light())
	if err != nil {
		t.Fatal(err)
	}
	if got, err := Decode(data, Dark()); err != nil || got != Light() {
		t.Fatal(got, err)
	}
	got, err := Decode([]byte(`{"link":"#8E4EC6","syntax":{"string":"#30A46C"}}`), Light())
	want := Light()
	want.Link, want.Syntax.String = Color{0x8E, 0x4E, 0xC6, 255}, Color{0x30, 0xA4, 0x6C, 255}
	if err != nil || got != want {
		t.Fatal(got, err)
	}
	if got, err := Decode([]byte(`{"link":"purple"}`), Light()); err == nil || got != Light() {
		t.Fatal("bad colour accepted")
	}
	if For(true) != Dark() || For(false) != Light() {
		t.Fatal("For")
	}
}
