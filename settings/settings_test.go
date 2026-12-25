package settings

import (
	"encoding/json"
	"math"
	"testing"

	"github.com/lhjZY/asaki-editor"
	"github.com/lhjZY/asaki-editor/motion"
)

func TestDefaultsMatchThePackages(t *testing.T) {
	d := Default()
	if d.Rules() != editor.DefaultRules() || d.MotionSettings() != motion.DefaultSettings() {
		t.Fatal(d.Rules(), d.MotionSettings())
	}
	if len(d.Validate()) != 0 || d.Normalize() != d {
		t.Fatal(d.Validate())
	}
	r := editor.DefaultRules()
	r.CJK, r.Renumber, r.ProtectEmptyPair = false, false, true
	r.MergeWindow = 0
	r.Find, r.WholeWords = false, true
	if got := d.WithRules(r).Rules(); got != r {
		t.Fatal(got)
	}
	m := motion.Settings{Enabled: true, CaretSlide: true, CaretFast: true, Scroll: true}
	if got := d.WithMotion(m).MotionSettings(); got != m {
		t.Fatal(got)
	}
}

func TestValidateAndNormalize(t *testing.T) {
	s := Default()
	s.Typography.Size, s.Typography.LineHeight, s.Typography.Width = 40, float32(math.NaN()), "huge"
	s.History.MergeWindow = MaxMergeWindow + 1
	if p := s.Validate(); len(p) != 4 || p[0].Field != "typography.size" {
		t.Fatal(p)
	}
	n := s.Normalize()
	if n.Typography.Size != MaxSize || n.Typography.LineHeight != DefaultLineHeight || n.Typography.Width != Standard || n.History.MergeWindow != MaxMergeWindow {
		t.Fatal(n.Typography)
	}
	s.Typography.Size, s.Typography.Width = 3, Full
	s.History.MergeWindow = -1
	if n := s.Normalize(); n.History.MergeWindow != 0 || n.Typography.Size != MinSize || n.Typography.Width != Full || n.Typography.Width.Pixels() != 0 {
		t.Fatal(n.Typography)
	}
}

func TestDecodeRoundTripAndOlderData(t *testing.T) {
	s := Default()
	s.Typography.CJKFont, s.Typography.Width = "霞鹜文楷", Wide
	s.Motion.Enabled = false
	s.Typing.CJK.Spacing = false
	s.History.MergeWindow = 0
	data, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := Decode(data); err != nil || got != s {
		t.Fatal(got, err)
	}
	// Data from a version that had only a few choices keeps the rest at
	// their defaults, and values out of range come back in range.
	got, err := Decode([]byte(`{"typography":{"size":99},"writing":{"typewriter":true}}`))
	want := Default()
	want.Typography.Size, want.Writing.Typewriter = MaxSize, true
	if err != nil || got != want {
		t.Fatal(got, err)
	}
	if got, err := Decode([]byte(`[1]`)); err == nil || got != Default() {
		t.Fatal(got, err)
	}
}

func TestFromAsaki(t *testing.T) {
	var a Asaki
	if err := json.Unmarshal([]byte(`{
		"writingFont": "Songti SC", "writingSize": 19, "writingLineSpacing": 1.9,
		"typingSpacing": false, "typingDeletion": false,
		"writingRules": {"cjk.spacing": true, "typography.symbols": false, "pairs.quotes": false, "unknown.rule": false, "cjk.enabled": 1}
	}`), &a); err != nil {
		t.Fatal(err)
	}
	s := FromAsaki(a)
	ty := s.Typography
	if ty.CJKFont != "Songti SC" || ty.LatinFont != "Songti SC" || ty.CodeFont != "" || ty.Size != 19 || ty.LineHeight != 1.9 || ty.Width != Standard {
		t.Fatal(ty)
	}
	tp := s.Typing
	switch {
	case !tp.CJK.Spacing: // the rules, written later, win over the old switch
		t.Fatal("cjk.spacing")
	case tp.Western.Symbols || tp.Pairs.Quotes:
		t.Fatal("rules not read")
	case tp.Deletion.Enabled || tp.Pairs.DeletePair:
		t.Fatal("old deletion switch not read")
	case !tp.CJK.Enabled || !tp.Pairs.Brackets:
		t.Fatal("unrelated values changed")
	}
	if FromAsaki(Asaki{}) != Default() || FromAsaki(Asaki{WritingFont: "serif", WritingSize: 40}).Typography.Size != MaxSize {
		t.Fatal("empty or serif")
	}
}
