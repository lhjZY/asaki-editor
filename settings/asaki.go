package settings

// Asaki holds the writing preferences of Asaki's settings file, under the
// keys it stores them by (app-go/prefs), for FromAsaki.
type Asaki struct {
	WritingFont    string         `json:"writingFont,omitempty"`
	WritingSize    float64        `json:"writingSize,omitempty"`
	WritingSpacing float64        `json:"writingLineSpacing,omitempty"` // a multiple of the size
	WritingRules   map[string]any `json:"writingRules,omitempty"`       // "policy.option": value
	// The five switches of 输入 from before writingRules; false turns a
	// group off.
	TypingPairs       *bool `json:"typingPairs,omitempty"`
	TypingSymbols     *bool `json:"typingSymbols,omitempty"`
	TypingPunctuation *bool `json:"typingPunctuation,omitempty"`
	TypingSpacing     *bool `json:"typingSpacing,omitempty"`
	TypingDeletion    *bool `json:"typingDeletion,omitempty"`
}

// FromAsaki starts the editor's settings from Asaki's, as a first launch
// after the update would: the one writing font serves both Chinese and
// Latin text (code keeps the system's monospace), the size and line
// spacing carry over, and each typing rule Asaki stored keeps its value.
// The rest, which Asaki has no setting for, are the defaults.
func FromAsaki(a Asaki) Settings {
	s := Default()
	if a.WritingFont != "" && a.WritingFont != "serif" {
		s.Typography.CJKFont, s.Typography.LatinFont = a.WritingFont, a.WritingFont
	}
	if a.WritingSize > 0 {
		s.Typography.Size = float32(a.WritingSize)
	}
	if a.WritingSpacing > 0 {
		s.Typography.LineHeight = float32(a.WritingSpacing)
	}
	t := &s.Typing
	// The old switches first, as Asaki itself read them into its rules.
	off := func(b *bool) bool { return b != nil && !*b }
	if off(a.TypingPairs) {
		t.Pairs.Brackets, t.Pairs.SkipCloser, t.Pairs.Quotes = false, false, false
	}
	if off(a.TypingSymbols) {
		t.Western.Enabled = false
	}
	if off(a.TypingPunctuation) {
		t.CJK.FullWidth = false
	}
	if off(a.TypingSpacing) {
		t.CJK.Spacing = false
	}
	if off(a.TypingDeletion) {
		t.Pairs.DeletePair, t.Deletion.Enabled = false, false
	}
	rules := map[string]*bool{
		"pairs.enabled":             &t.Pairs.Enabled,
		"pairs.autoClose":           &t.Pairs.Brackets,
		"pairs.quotes":              &t.Pairs.Quotes,
		"pairs.overtype":            &t.Pairs.SkipCloser,
		"pairs.mates":               &t.Pairs.DeletePair,
		"deletion.enabled":          &t.Deletion.Enabled,
		"cjk.enabled":               &t.CJK.Enabled,
		"cjk.punctuation":           &t.CJK.FullWidth,
		"cjk.spacing":               &t.CJK.Spacing,
		"typography.enabled":        &t.Western.Enabled,
		"typography.symbols":        &t.Western.Symbols,
		"typography.punctuation":    &t.Western.Punctuation,
		"typography.quotePlacement": &t.Western.Quotes,
	}
	for key, v := range a.WritingRules {
		if b, ok := v.(bool); ok && rules[key] != nil {
			*rules[key] = b
		}
	}
	return s.Normalize()
}
