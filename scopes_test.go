package editor_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/lhjZY/asaki-editor"
)

func TestLeaveAndReturn(t *testing.T) {
	for _, c := range []struct{ from, left string }{
		{"a (b|)", "a (b)|"},
		{"a (|b) c", "a (b)| c"},
		{"（中|文）后", "（中文）|后"},
		{"他说“你|好”。", "他说“你好”|。"},
		{"他说\"你|好\"。", "他说\"你好\"|。"},
		{"「一『二|』」", "「一『二』|」"},
		{"a **b|** c", "a **b**| c"},
		{"***b|***", "***b***|"},
		{"***b**|*", "***b***|"},
		{"*a **b|***", "*a **b**|*"},
		{"~~b|~~", "~~b~~|"},
		{"`f(x|)` y", "`f(x)`| y"},
		{"[文字|](https://a.b/c_(d)) 后", "[文字](https://a.b/c_(d))| 后"},
		{"(a **b|** c)", "(a **b**| c)"},
		{"(a **b**| c)", "(a **b** c)|"},
		{"- 项 (b|)", "- 项 (b)|"},
		{"(|)", "()|"},
		// A selection within one scope leaves it as a caret does.
		{"a («b») c", "a (b)| c"},
	} {
		e := selecting(c.from)
		text := e.Text()
		if !e.Leave() || marked(e) != c.left || e.Text() != text || e.CanUndo() {
			t.Errorf("%s: left to %s, want %s", c.from, marked(e), c.left)
		}
	}
	for _, c := range []struct{ from, back string }{
		{"a (b)|", "a (b|)"},
		{"a (b)| c", "a (b|) c"},
		{"a **b**|", "a **b|**"},
		{"[文字](https://a.b)|", "[文字|](https://a.b)"},
		{"(a **b**|)", "(a **b|**)"},
		{"()|", "(|)"},
		{"***b***|", "***b|***"},
	} {
		e := selecting(c.from)
		if !e.Return() || marked(e) != c.back {
			t.Errorf("%s: back to %s, want %s", c.from, marked(e), c.back)
		}
	}
}

func TestNothingToLeave(t *testing.T) {
	for _, s := range []string{
		"plain|", "(a|", "a)|", "|(a)", "(a)|", "don't| won't", "don’t| won’t", "the dogs'| and cats'",
		"\\(a|\\)", "- [ ]| 待办", "```\nf(x|)\n```", "(a\nb|)", "(a«\nb»)",
	} {
		e := selecting(s)
		if e.Leave() || marked(e) != s {
			t.Errorf("%s: left to %s", s, marked(e))
		}
	}
	for _, s := range []string{"(a|)", "(a) |", "|(a)", "```\nf(x)|\n```", "«(a)»"} {
		e := selecting(s)
		if e.Return() || marked(e) != s {
			t.Errorf("%s: back to %s", s, marked(e))
		}
	}
	e := selecting("(a|)")
	e.Rules.Leave = false
	if e.Leave() || len(e.Guides()) != 0 {
		t.Error("left with the rule off")
	}
	// Without pairs only formats are scopes; without quotes, straight
	// quotes are text.
	e = selecting("(a|) \"b\"")
	e.Rules.Pairs = false
	if e.Leave() {
		t.Error("left a pair with pairs off")
	}
	e = selecting("\"a|\"")
	e.Rules.QuotePairs = false
	if e.Leave() {
		t.Error("left a straight quote with quotes off")
	}
}

// Tab in an opening fence goes on into the code, from its language too.
func TestLeaveAnOpeningFence(t *testing.T) {
	for _, s := range []string{"```|\nx\n```", "```go|\nx\n```"} {
		e := selecting(s)
		if !e.Leave() || e.Selection().Head != strings.Index(e.Text(), "x") {
			t.Errorf("%q: %q", s, marked(e))
		}
	}
	for _, s := range []string{"|```\nx\n```", "```|\n```", "```\nx\n```|"} {
		if e := selecting(s); e.Leave() {
			t.Errorf("%q: left to %q", s, marked(e))
		}
	}
}

func TestSelectScopeGrows(t *testing.T) {
	for name, steps := range map[string][]string{
		"pair":    {"a (b|c) d\n尾", "a («bc») d\n尾", "«a (bc) d»\n尾", "«a (bc) d\n尾»"},
		"nested":  {"(a **b|c**)", "(a **«bc»**)", "(«a **bc**»)", "«(a **bc**)»"},
		"format":  {"**粗|体**", "**«粗体»**", "«**粗体**»"},
		"heading": {"# 标|题\n正文", "«# 标题»\n正文", "«# 标题\n正文»"},
		"quote":   {"前\n> a\n> b|\n后", "前\n> a\n«> b»\n后", "前\n«> a\n> b»\n后", "«前\n> a\n> b\n后»"},
		"code": {"前\n```go\na|\nb\n```\n后", "前\n```go\n«a\nb»\n```\n后",
			"前\n«```go\na\nb\n```»\n后", "«前\n```go\na\nb\n```\n后»"},
		"open code": {"前\n```\na|\nb", "前\n```\n«a\nb»", "前\n«```\na\nb»", "«前\n```\na\nb»"},
		"list": {"前\n- a\n  - b|\n    - c\n  - d\n- e\n后",
			"前\n- a\n«  - b»\n    - c\n  - d\n- e\n后",
			"前\n- a\n«  - b\n    - c»\n  - d\n- e\n后",
			"前\n- a\n«  - b\n    - c\n  - d»\n- e\n后",
			"前\n«- a\n  - b\n    - c\n  - d»\n- e\n后",
			"前\n«- a\n  - b\n    - c\n  - d\n- e»\n后",
			"«前\n- a\n  - b\n    - c\n  - d\n- e\n后»"},
		"empty line": {"a\n|\nb", "«a\n\nb»"},
		"empty pair": {"a (|)\nb", "«a ()»\nb", "«a ()\nb»"},
		// A selection that is no scope takes the smallest one around it.
		"a range":     {"a (b«c»d) e\nf", "a («bcd») e\nf", "«a (bcd) e»\nf"},
		"across rows": {"- a«b\n- c»d\n\n尾", "«- ab\n- cd»\n\n尾"},
		"across text": {"a«b\nc»d\n尾", "«ab\ncd\n尾»"},
	} {
		t.Run(name, func(t *testing.T) {
			e := selecting(steps[0])
			for _, want := range steps[1:] {
				if !e.SelectScope() || marked(e) != want {
					t.Fatalf("got\n%s\nwant\n%s", marked(e), want)
				}
			}
		})
	}
	e := selecting("«全部»")
	if e.SelectScope() {
		t.Error("grew past the whole text")
	}
	e = selecting("(a|)\nb")
	e.Rules.GrowSelection = false
	if !e.SelectScope() || marked(e) != "«(a)\nb»" {
		t.Errorf("with growing off, selected %s", marked(e))
	}
	// It goes on from a selection made backwards.
	e = editor.New("a (bc) d\ne")
	e.Select(5, 3)
	if e.SelectScope(); marked(e) != "«a (bc) d»\ne" {
		t.Errorf("from a backward selection: %s", marked(e))
	}
}

func TestExpandAndShrinkSelection(t *testing.T) {
	for name, steps := range map[string][]string{
		"text": {"一句。two wo|rds here。\n尾", "一句。two «words» here。\n尾",
			"一句。«two words here。»\n尾", "«一句。two words here。»\n尾", "«一句。two words here。\n尾»"},
		"word's end":  {"one two|, x. Y", "one «two», x. Y", "«one two, x.» Y", "«one two, x. Y»"},
		"no word":     {"one , |, x. Y", "«one , , x.» Y", "«one , , x. Y»"},
		"in a pair":   {"One (two th|ree). Y", "One (two «three»). Y", "One («two three»). Y", "«One (two three).» Y", "«One (two three). Y»"},
		"in a format": {"**one t|wo** z", "**one «two»** z", "**«one two»** z", "«**one two** z»"},
		"list":        {"- on|e. B\n- c", "- «one». B\n- c", "- «one.» B\n- c", "«- one. B»\n- c", "«- one. B\n- c»"},
		"code":        {"```\na. b|b\nc\n```", "```\na. «bb»\nc\n```", "```\n«a. bb\nc»\n```", "«```\na. bb\nc\n```»"},
		"a selection": {"one «two» x. Y", "«one two x.» Y"},
	} {
		t.Run(name, func(t *testing.T) {
			e := selecting(steps[0])
			e.Rules.GrowSelection = false // ⌘A's alone
			for _, want := range steps[1:] {
				if !e.ExpandSelection() || marked(e) != want {
					t.Fatalf("got\n%s\nwant\n%s", marked(e), want)
				}
			}
			for i := len(steps) - 2; i >= 0; i-- {
				if !e.ShrinkSelection() || marked(e) != steps[i] {
					t.Fatalf("back to\n%s\nwant\n%s", marked(e), steps[i])
				}
			}
			if e.ShrinkSelection() || e.CanUndo() {
				t.Error("shrank past where it began, or left a step to undo")
			}
		})
	}
	// Both ways of growing share the steps.
	e := selecting("a b|. (c)\nd")
	e.ExpandSelection()
	e.SelectScope()
	if marked(e) != "«a b. (c)»\nd" || !e.ShrinkSelection() || marked(e) != "a «b». (c)\nd" {
		t.Error(marked(e))
	}
	// Nothing to go back to once something else selected, or was written.
	at := e.Selection()
	e.Select(0, 0)
	e.Select(at.Anchor, at.Head)
	if e.ShrinkSelection() {
		t.Error("shrank a selection made anew")
	}
	e.ExpandSelection()
	e.Load("text")
	if e.ShrinkSelection() {
		t.Error("shrank into another text")
	}
}

// What a guide shows is what its key then does.
func TestGuides(t *testing.T) {
	for _, c := range []struct {
		text string
		want []editor.GuideCommand
	}{
		{"plain|", nil},
		{"a (b|)", []editor.GuideCommand{editor.GuideLeave}},
		{"a (b)|", []editor.GuideCommand{editor.GuideReturn}},
		{"(a (b)|)", []editor.GuideCommand{editor.GuideLeave, editor.GuideReturn}},
		{"- a|", nil},
		{"- a\n- b|", []editor.GuideCommand{editor.GuideNest}},
		{"- a\n  - b|", []editor.GuideCommand{editor.GuideOutdent}},
		{"- a\n  - b\n  - c|", []editor.GuideCommand{editor.GuideNest, editor.GuideOutdent}},
		// Tab leaves before it nests, and Shift+Tab returns before it outdents.
		{"- a\n  - b\n  - (c|)", []editor.GuideCommand{editor.GuideLeave, editor.GuideOutdent}},
		{"- a\n  - b\n  - (c)|", []editor.GuideCommand{editor.GuideNest, editor.GuideReturn}},
		{"```|\nx\n```", []editor.GuideCommand{editor.GuideLeave}},
		{"```\nf(x|)\n```", nil},
		{"a «b» c\nd", []editor.GuideCommand{editor.GuideSelectScope}},
		{"«全部»", nil},
	} {
		e := selecting(c.text)
		guides := e.Guides()
		var got []editor.GuideCommand
		for _, g := range guides {
			got = append(got, g.Command)
		}
		slices.Sort(got)
		slices.Sort(c.want)
		if !slices.Equal(got, c.want) {
			t.Errorf("%q shows %v, want %v", c.text, got, c.want)
			continue
		}
		if marked(e) != c.text || e.Version() != 0 {
			t.Errorf("%q: previewing changed it to %q", c.text, marked(e))
		}
		for _, g := range guides {
			e := selecting(c.text)
			switch g.Command {
			case editor.GuideLeave:
				e.Leave()
			case editor.GuideReturn:
				e.Return()
			case editor.GuideSelectScope:
				if e.SelectScope(); e.Selection() != g.Range {
					t.Errorf("%q: %+v selects %+v", c.text, g, e.Selection())
				}
				continue
			case editor.GuideNest, editor.GuideOutdent:
				if !e.Nest(g.Command == editor.GuideOutdent) {
					t.Errorf("%q: %s does nothing", c.text, g.Command)
				}
				continue
			}
			if e.Selection().Head != g.At {
				t.Errorf("%q: %+v goes to %+v", c.text, g, e.Selection())
			}
		}
	}
	e := selecting("a (b|)")
	e.ReadOnly = true
	if len(e.Guides()) != 0 {
		t.Error("guides in text that cannot be edited")
	}
}

// A list item's guides stand at its marker and at the level it moves to.
func TestNestGuidesStandAtTheItemsEdge(t *testing.T) {
	e := selecting("- a\n  - b\n  - 一段很长的|文字")
	row := strings.LastIndex(e.Text(), "  - ")
	for _, g := range e.Guides() {
		want := map[editor.GuideCommand]int{editor.GuideNest: row + 2, editor.GuideOutdent: row}[g.Command]
		if g.At != want {
			t.Errorf("%s stands at %d, want %d", g.Command, g.At, want)
		}
	}
}
