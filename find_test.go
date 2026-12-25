package editor

import (
	"math/rand"
	"slices"
	"strings"
	"testing"
)

// bracketed is the text with each match in brackets.
func bracketed(e *Editor) string {
	text := e.Text()
	list := e.Matches()
	for i := len(list) - 1; i >= 0; i-- {
		start := e.doc.start(list[i].Row)
		from, to := start+list[i].From, start+list[i].To
		text = text[:from] + "[" + text[from:to] + "]" + text[to:]
	}
	return text
}

func TestFindMatches(t *testing.T) {
	for _, c := range []struct{ query, text, want string }{
		{"tides", "Tides rise, TIDES fall", "[Tides] rise, [TIDES] fall"},
		{"数据库", "设计关系数据库的索引", "设计关系[数据库]的索引"},
		{"哈", "哈哈", "[哈][哈]"},
		{"ABC", "ａｂｃ ABC", "[ａｂｃ] [ABC]"},
		{"ａｂｃ", "abc", "[abc]"},
		{"cafe", "Café cafe\u0301s", "[Café] [cafe\u0301]s"},
		{"か", "がか", "が[か]"},
		{"ガ", "ｶﾞ", "ｶﾞ"},
		// Words each on its own, phrases as they are.
		{"rise 潮", "潮 rise", "[潮] [rise]"},
		{`"tides rise"`, "tides rise, tides", "[tides rise], tides"},
		{`"tides r`, "tides rise, tides", "[tides r]ise, tides"},
		{"“潮 水” 起", "潮 水起 潮", "[潮 水][起] 潮"},
		{"abc bcd", "abcd", "[abcd]"},
		{`""`, `a""`, `a""`},
		// The text as read, not its markers.
		{"中间重点", "## 中间**重点**", "## [中间**重点]**"},
		{"#", "# 标题 #1", "# 标题 [#]1"},
		{"example", "见 [example](https://example.org)", "见 [[example]](https://example.org)"},
		{"**", "**a**\n```\n**\n```", "**a**\n```\n[**]\n```"},
		{"a", "一\r\na\r\n", "一\r\n[a]\r\n"},
		// Never part of what reads as one character.
		{"👨", "👨‍👩‍👧 好", "[👨‍👩‍👧] 好"},
		{"没有", "什么也不是", "什么也不是"},
	} {
		e := New(c.text)
		e.Find(c.query)
		if got := bracketed(e); got != c.want {
			t.Errorf("%q in %q: %q, want %q", c.query, c.text, got, c.want)
		}
	}
}

func TestFindRules(t *testing.T) {
	const text = "Go go gone 去go吧"
	e := New(text)
	e.Find("go")
	for _, c := range []struct {
		matchCase, whole bool
		want             string
	}{
		{false, false, "[Go] [go] [go]ne 去[go]吧"},
		{true, false, "Go [go] [go]ne 去[go]吧"},
		{false, true, "[Go] [go] gone 去[go]吧"},
		{true, true, "Go [go] gone 去[go]吧"},
	} {
		e.Rules.MatchCase, e.Rules.WholeWords = c.matchCase, c.whole
		if got := bracketed(e); got != c.want {
			t.Errorf("%+v: %q", c, got)
		}
	}
	e.Rules.Find = false
	if e.FindNext(1) || len(e.Matches()) != 0 || e.Found().Total != 0 {
		t.Error("found with the find off")
	}
	e.EndFind()
	e.Find("go")
	if e.Rules.Find = true; len(e.Matches()) != 0 {
		t.Error("began with the find off")
	}
}

func TestFindGoesRound(t *testing.T) {
	e := New("one two\none two one")
	e.ReadOnly = true
	e.Select(e.Len(), e.Len())
	e.Drain()
	at := func() [3]int {
		f := e.Found()
		return [3]int{f.Current, f.Total, int(f.Steps)}
	}
	// From the end it goes round to the first.
	e.Find("one")
	if at() != [3]int{1, 3, 1} || e.Selected() != "one" {
		t.Fatal(at(), e.Selection())
	}
	if ev := e.Drain(); len(ev) != 2 || ev[0].Kind != SelectionChanged || ev[1].Kind != FindChanged {
		t.Fatal(ev)
	}
	var went []int
	for _, d := range []int{1, 1, 1, -1, -1} {
		if !e.FindNext(d) {
			t.Fatal("no step")
		}
		went = append(went, e.Found().Current)
	}
	if !slices.Equal(went, []int{2, 3, 1, 3, 2}) {
		t.Fatal(went)
	}
	// A longer query keeps to the match it is on, or goes on to the next.
	if e.Find("one t"); e.Found().Current == 0 || e.Selected() != "one" {
		t.Fatal(e.Selected())
	}
	e.Find(`"two one`)
	if e.Selected() != "two one" || at() != [3]int{1, 1, 8} {
		t.Fatal(e.Selected(), at())
	}
	// With nothing found the selection stays, and nothing is gone to.
	sel := e.Selection()
	e.Find("three")
	if e.Selection() != sel || at() != [3]int{0, 0, 8} || e.FindNext(1) {
		t.Fatal(e.Selection(), at())
	}
	e.Find("two")
	sel = e.Selection()
	e.Drain()
	e.Find("  ")
	if e.Selection() != sel || e.Found().Total != 0 || e.FindNext(-1) {
		t.Fatal("a blank query goes on")
	}
	e.EndFind()
	if ev := e.Drain(); len(ev) != 1 || ev[0].Kind != FindChanged {
		t.Fatal(ev)
	}
}

func TestSelectedQuery(t *testing.T) {
	for _, c := range []struct{ selected, query string }{
		{"潮水", "潮水"},
		{" 潮水 ", "潮水"},
		{"tides rise", `"tides rise"`},
		{`"quoted"`, `“"quoted"”`},
		{`a "b" c`, `“a "b" c”`},
		{"“引用”", `"“引用”"`},
		{"中间**重点**", "中间重点"},
		{"[文档](https://example.org)", "文档"},
		{"", ""},
		{"一\n二", ""},
	} {
		e := New("x " + c.selected + " y")
		e.Select(len("x "), len("x "+c.selected))
		if got := e.SelectedQuery(); got != c.query {
			t.Errorf("%q: %q, want %q", c.selected, got, c.query)
			continue
		}
		if e.Find(c.query); c.query != "" && e.Found() != (Found{1, 1, 1}) {
			t.Errorf("%q finds %+v", c.query, e.Found())
		}
	}
}

// However the text changes, the matches kept are what reading the whole
// text again gives.
func TestFindFollowsEdits(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	pieces := []string{"潮", "潮水\n", "\n", "**潮**", "```\n", "# 潮\n\n", " ", "水", "a潮b"}
	e := New(strings.Repeat("潮水\n文字\n## 潮\n", 5))
	e.Find("潮 水")
	for i := range 4000 {
		at := func() int { return e.doc.start(r.Intn(e.LineCount())) }
		switch r.Intn(6) {
		case 0:
			e.Undo()
		case 1:
			e.Redo()
		case 2:
			e.Select(at(), at())
			e.Replace("")
		default:
			p := at()
			e.Select(p, p)
			e.Replace(pieces[r.Intn(len(pieces))])
		}
		if r.Intn(3) == 0 {
			continue // several edits between two looks
		}
		fresh := New(e.Text())
		fresh.Find("潮 水")
		if got, want := e.Matches(), fresh.Matches(); !slices.Equal(got, want) {
			t.Fatalf("edit %d: %+v, want %+v in %q", i, got, want, e.Text())
		}
	}
	e.Load("新的潮水")
	if got := bracketed(e); got != "新的[潮][水]" {
		t.Fatal(got)
	}
}

// Finding in a very long text, and typing with the find open.
func BenchmarkFind(b *testing.B) {
	text := strings.Repeat("潮水每天涨落两次，the tides rise and fall，**月亮**拉着海。\n", 10000)
	b.Run("query", func(b *testing.B) {
		e := New(text)
		for i := range b.N {
			e.Find([]string{"tides", "月亮"}[i%2])
		}
	})
	b.Run("type", func(b *testing.B) {
		e := New(text)
		e.Find("潮")
		for range b.N {
			e.Replace("潮")
			e.Matches()
		}
	})
}
