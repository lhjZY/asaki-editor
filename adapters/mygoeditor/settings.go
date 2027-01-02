package mygoeditor

import (
	"github.com/lhjZY/asaki-editor/settings"
)

// Settings is the page's configuration as a host stores it. The debug
// panel edits the same values, so this reads them back as they are.
func (v *View) Settings() settings.Settings {
	s := settings.Default().WithRules(v.Engine.Rules).WithMotion(v.options)
	t := v.typo
	s.Typography = settings.Typography{CJKFont: t.cjk, LatinFont: t.latin, CodeFont: t.code, Size: t.size, LineHeight: t.leading, Width: settings.Widths[t.column],
		HeadingMarks: t.headingMarks, ListSteps: t.listSteps}
	w := v.writing
	s.Writing = settings.Writing{Typewriter: w.typewriter, Feedback: w.feedback, Toolbar: w.toolbar, Guides: w.guides, Outline: w.outline}
	s.Markdown.Highlight, s.Markdown.DetectLanguage = w.highlight, w.detect
	return s
}

// SetSettings applies s, normalized, and repaints. The text, the
// selection and the undo history stay as they are; a pending deletion is
// dropped, as any change of rules drops it.
func (v *View) SetSettings(s settings.Settings) {
	s = s.Normalize()
	t := s.Typography
	v.typo.cjk, v.typo.latin, v.typo.code = t.CJKFont, t.LatinFont, t.CodeFont
	v.typo.size, v.typo.leading = t.Size, t.LineHeight
	v.typo.headingMarks, v.typo.listSteps = t.HeadingMarks, t.ListSteps
	for i, w := range settings.Widths {
		if w == t.Width {
			v.typo.column = i
		}
	}
	v.options = s.MotionSettings()
	v.writing = writingSettings{
		toolbar: s.Writing.Toolbar, typewriter: s.Writing.Typewriter, feedback: s.Writing.Feedback, guides: s.Writing.Guides, outline: s.Writing.Outline,
		highlight: s.Markdown.Highlight, detect: s.Markdown.DetectLanguage,
	}
	if rules := s.Rules(); rules != v.Engine.Rules {
		v.Engine.Rules = rules
		v.Engine.CancelProtection()
	}
	v.repaint()
}
