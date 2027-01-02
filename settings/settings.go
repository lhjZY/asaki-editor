// Package settings is the editor's configuration as one value: what the
// host shows on its settings page, stores and hands to each editor.
//
// The editor never reads or writes a file. The host keeps a Settings,
// persists it as it likes (JSON works: Decode reads what encoding/json
// writes), and passes it to each editor, which may each have their own.
// Changing settings never touches the text, the selection or the undo
// history.
package settings

import (
	"encoding/json"
	"fmt"
	"math"
	"time"

	"github.com/lhjZY/asaki-editor"
	"github.com/lhjZY/asaki-editor/motion"
)

// Settings groups the choices as the settings page does.
type Settings struct {
	Typography Typography `json:"typography"`
	Motion     Motion     `json:"motion"`
	Writing    Writing    `json:"writing"`
	Typing     Typing     `json:"typing"`
	Markdown   Markdown   `json:"markdown"`
	History    History    `json:"history"`
	Find       Find       `json:"find"`
}

// Typography is D23, D24 and D40. An empty font is the system's own.
type Typography struct {
	CJKFont    string  `json:"cjkFont,omitempty"`
	LatinFont  string  `json:"latinFont,omitempty"`
	CodeFont   string  `json:"codeFont,omitempty"`
	Size       float32 `json:"size"`       // prose, in points; headings follow (D17)
	LineHeight float32 `json:"lineHeight"` // a multiple of the size
	Width      Width   `json:"width"`
	// HeadingMarks keeps a heading's number signs in view, not only while
	// the caret is on it, so its text stands in from the prose and stays.
	HeadingMarks bool `json:"headingMarks"`
	// ListSteps sets a list in from the prose, and each level from the one
	// above, by set steps rather than by the spaces written before it.
	ListSteps bool `json:"listSteps"`
}

// Width is the writing width of D24.
type Width string

const (
	Compact  Width = "compact"  // 560px
	Standard Width = "standard" // 720px
	Wide     Width = "wide"     // 900px
	Full     Width = "full"     // all the room there is
)

// Widths lists the widths in the order the settings page shows them.
var Widths = []Width{Compact, Standard, Wide, Full}

// Pixels is the width's largest text width; 0 for Full.
func (w Width) Pixels() float32 {
	switch w {
	case Compact:
		return 560
	case Wide:
		return 900
	case Full:
		return 0
	}
	return 720
}

// The range of sizes and line heights a setting may take.
const (
	DefaultSize       = 17
	MinSize, MaxSize  = 12, 28
	DefaultLineHeight = 1.85
	MinLineHeight     = 1.2
	MaxLineHeight     = 2.4
)

// Motion is D13: the master switch and its six items, and the pace of the
// caret's slide (D34).
type Motion struct {
	Enabled     bool `json:"enabled"`
	CaretSlide  bool `json:"caretSlide"`
	CaretFast   bool `json:"caretFast"` // the slide is quicker; nothing without it
	CaretBreath bool `json:"caretBreath"`
	Selection   bool `json:"selection"`
	Markers     bool `json:"markers"`
	Headings    bool `json:"headings"`
	Scroll      bool `json:"scroll"`
}

// Writing holds the switches beside motion: typewriter mode, visual
// feedback for automatic corrections, the selection toolbar (D22), the
// key hints (D33) and the outline beside the text (D37).
type Writing struct {
	Typewriter bool `json:"typewriter"`
	Feedback   bool `json:"feedback"`
	Toolbar    bool `json:"toolbar"`
	Guides     bool `json:"guides"`
	Outline    bool `json:"outline"`
}

// Typing is D10–D12: four groups, each with a switch of its own over its
// items, and what the keys do. Turning a group off keeps its items' values
// for when it is back.
type Typing struct {
	Pairs    Pairs    `json:"pairs"`
	Deletion Deletion `json:"deletion"`
	CJK      CJK      `json:"cjk"`
	Western  Western  `json:"western"`
	Keys     Keys     `json:"keys"`
}

// Keys is what keys and clicks do by where the caret is: D33 and D36.
type Keys struct {
	Leave         bool `json:"leave"`         // Tab leaves a pair, format or link; Shift+Tab returns
	GrowSelection bool `json:"growSelection"` // select-all takes one scope at a time
	Words         bool `json:"words"`         // keys and clicks go by word, sentence and paragraph (D36)
}

type Pairs struct {
	Enabled    bool `json:"enabled"`
	Brackets   bool `json:"brackets"`
	Quotes     bool `json:"quotes"`
	SkipCloser bool `json:"skipCloser"`
	DeletePair bool `json:"deletePair"` // one Backspace removes an empty pair
}

type Deletion struct {
	Enabled   bool `json:"enabled"`
	EmptyPair bool `json:"emptyPair"` // an empty pair takes two Backspaces
}

type CJK struct {
	Enabled   bool `json:"enabled"`
	FullWidth bool `json:"fullWidth"`
	Spacing   bool `json:"spacing"`
}

type Western struct {
	Enabled     bool `json:"enabled"`
	Symbols     bool `json:"symbols"`
	Punctuation bool `json:"punctuation"`
	Quotes      bool `json:"quotes"`
}

// Markdown holds D19 and D21.
type Markdown struct {
	Highlight      bool `json:"highlight"`
	DetectLanguage bool `json:"detectLanguage"`
	Renumber       bool `json:"renumber"`
}

// History is D34: how undo steps are made.
type History struct {
	// MergeWindow is the longest pause, in milliseconds, in typing or
	// deleting that keeps to one undo step; 0 makes every edit a step.
	MergeWindow int `json:"mergeWindow"`
}

// MaxMergeWindow is the longest pause a setting may take, in milliseconds.
const MaxMergeWindow = int(editor.MaxMergeWindow / time.Millisecond)

// Find is D38: whether there is a find in the text, and what it takes for a
// match.
type Find struct {
	Enabled    bool `json:"enabled"`
	MatchCase  bool `json:"matchCase"`
	WholeWords bool `json:"wholeWords"`
}

// Default is what a new installation starts with.
func Default() Settings {
	r := editor.DefaultRules()
	m := motion.DefaultSettings()
	return Settings{
		Typography: Typography{Size: DefaultSize, LineHeight: DefaultLineHeight, Width: Standard},
		Motion:     Motion{m.Enabled, m.CaretSlide, m.CaretFast, m.CaretBreath, m.Selection, m.Markers, m.Headings, m.Scroll},
		Writing:    Writing{Feedback: true, Toolbar: true, Guides: true, Outline: true},
		Typing: Typing{
			Pairs:    Pairs{r.Pairs, r.Brackets, r.QuotePairs, r.SkipCloser, r.DeletePair},
			Deletion: Deletion{r.DeletionProtection, r.ProtectEmptyPair},
			CJK:      CJK{r.CJK, r.FullWidth, r.Spacing},
			Western:  Western{r.Western, r.Symbols, r.Punctuation, r.Quotes},
			Keys:     Keys{r.Leave, r.GrowSelection, r.Words},
		},
		Markdown: Markdown{Highlight: true, DetectLanguage: true, Renumber: r.Renumber},
		History:  History{int(r.MergeWindow / time.Millisecond)},
		Find:     Find{r.Find, r.MatchCase, r.WholeWords},
	}
}

// Rules is what the editor core reads.
func (s Settings) Rules() editor.Rules {
	t := s.Typing
	return editor.Rules{
		CJK: t.CJK.Enabled, FullWidth: t.CJK.FullWidth, Spacing: t.CJK.Spacing,
		Western: t.Western.Enabled, Symbols: t.Western.Symbols, Punctuation: t.Western.Punctuation, Quotes: t.Western.Quotes,
		Pairs: t.Pairs.Enabled, Brackets: t.Pairs.Brackets, QuotePairs: t.Pairs.Quotes, SkipCloser: t.Pairs.SkipCloser, DeletePair: t.Pairs.DeletePair,
		DeletionProtection: t.Deletion.Enabled, ProtectEmptyPair: t.Deletion.EmptyPair,
		Renumber: s.Markdown.Renumber,
		Leave:    t.Keys.Leave, GrowSelection: t.Keys.GrowSelection, Words: t.Keys.Words,
		Find: s.Find.Enabled, MatchCase: s.Find.MatchCase, WholeWords: s.Find.WholeWords,
		MergeWindow: time.Duration(s.History.MergeWindow) * time.Millisecond,
	}
}

// WithRules is s with the typing choices, renumbering, undo steps and find of r,
// as from a panel that edits editor.Rules directly.
func (s Settings) WithRules(r editor.Rules) Settings {
	s.Typing = Typing{
		Pairs:    Pairs{r.Pairs, r.Brackets, r.QuotePairs, r.SkipCloser, r.DeletePair},
		Deletion: Deletion{r.DeletionProtection, r.ProtectEmptyPair},
		CJK:      CJK{r.CJK, r.FullWidth, r.Spacing},
		Western:  Western{r.Western, r.Symbols, r.Punctuation, r.Quotes},
		Keys:     Keys{r.Leave, r.GrowSelection, r.Words},
	}
	s.Markdown.Renumber = r.Renumber
	s.History.MergeWindow = int(r.MergeWindow / time.Millisecond)
	s.Find = Find{r.Find, r.MatchCase, r.WholeWords}
	return s
}

// MotionSettings is what the motion package reads.
func (s Settings) MotionSettings() motion.Settings {
	m := s.Motion
	return motion.Settings{Enabled: m.Enabled, CaretSlide: m.CaretSlide, CaretFast: m.CaretFast, CaretBreath: m.CaretBreath, Selection: m.Selection, Markers: m.Markers, Headings: m.Headings, Scroll: m.Scroll}
}

// WithMotion is s with the motion choices of m.
func (s Settings) WithMotion(m motion.Settings) Settings {
	s.Motion = Motion{m.Enabled, m.CaretSlide, m.CaretFast, m.CaretBreath, m.Selection, m.Markers, m.Headings, m.Scroll}
	return s
}

// Problem names one value Validate found out of range.
type Problem struct {
	Field string
	Value any
}

func (p Problem) Error() string { return fmt.Sprintf("settings: %s cannot be %v", p.Field, p.Value) }

// Validate lists the values out of range: sizes and line heights past
// their limits or not numbers, widths that are none of the four, and
// pauses past theirs.
func (s Settings) Validate() []Problem {
	var out []Problem
	t := s.Typography
	if !(t.Size >= MinSize && t.Size <= MaxSize) {
		out = append(out, Problem{"typography.size", t.Size})
	}
	if !(t.LineHeight >= MinLineHeight && t.LineHeight <= MaxLineHeight) {
		out = append(out, Problem{"typography.lineHeight", t.LineHeight})
	}
	if t.Width.Pixels() == 720 && t.Width != Standard {
		out = append(out, Problem{"typography.width", t.Width})
	}
	if w := s.History.MergeWindow; w < 0 || w > MaxMergeWindow {
		out = append(out, Problem{"history.mergeWindow", w})
	}
	return out
}

// Normalize puts each value Validate would list back in range: a size or
// line height or pause past a limit stops at it, one that is not a number (or was
// left out) and an unknown width take the default's.
func (s Settings) Normalize() Settings {
	d := Default().Typography
	t := &s.Typography
	t.Size = clamp(t.Size, MinSize, MaxSize, d.Size)
	t.LineHeight = clamp(t.LineHeight, MinLineHeight, MaxLineHeight, d.LineHeight)
	if t.Width.Pixels() == 720 {
		t.Width = Standard
	}
	s.History.MergeWindow = min(MaxMergeWindow, max(0, s.History.MergeWindow))
	return s
}

func clamp(v, lo, hi, fallback float32) float32 {
	if v == 0 || math.IsNaN(float64(v)) {
		return fallback
	}
	return min(hi, max(lo, v))
}

// Decode reads settings as encoding/json wrote them. What the data leaves
// out keeps its default, so settings from an older version gain the new
// choices at their defaults; values out of range are normalized. Only data
// that is not JSON of this shape is an error.
func Decode(data []byte) (Settings, error) {
	s := Default()
	if err := json.Unmarshal(data, &s); err != nil {
		return Default(), err
	}
	return s.Normalize(), nil
}
