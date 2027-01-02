package main

import (
	"fmt"
	"strconv"
	"strings"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lhjZY/asaki-editor/settings"
)

// The panel's colours are Radix gray: its background, text and secondary
// text, light and dark.
var (
	panelSurface = s.LightDark(s.Hex("#F9F9F9"), s.Hex("#191919"))
	panelInk     = s.LightDark(s.Hex("#202020"), s.Hex("#EEEEEE"))
	panelMuted   = s.LightDark(s.Hex("#646464"), s.Hex("#B4B4B4"))
	heading      = s.Of(s.FontSize(14), s.FontWeight(600), s.TextColor(panelInk))
	line         = s.Of(s.FontSize(13), s.TextColor(panelMuted))
)

// Labels of settings.Widths, in its order.
var columns = []string{"紧凑", "标准", "宽松", "全宽"}

var leadings = []float32{1.6, 1.75, 1.85, 2}

const systemFont = "系统默认"

// fontLists are read once, when the panel first needs them: the first
// query may take tens of milliseconds on a Mac with many fonts.
var fontLists = sync.OnceValues(func() (all, mono []string) {
	all, mono = []string{systemFont}, []string{systemFont}
	for _, f := range ui.FontFamilies() {
		if strings.HasPrefix(f.Name, ".") {
			continue
		}
		all = append(all, f.Name)
		if f.Monospaced {
			mono = append(mono, f.Name)
		}
	}
	return all, mono
})

// panel shows the source, the selection, the settings and the latest
// events. The settings write through the view as a host's would.
func (p *playground) panel() {
	ui.ScrollView().KeepFocus().Style(s.Width(276), s.MaxWidth(s.Percent(45)), s.Height(s.Fill), s.Background(panelSurface)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(18), s.Gap(10)).Children(func() {
			ui.Text(func() string {
				p.tick.Get()
				state := "已保存"
				if p.Engine.Modified() {
					state = "未保存"
				}
				return fmt.Sprintf("原文   v%d   %s", p.Engine.Version(), state)
			}).Style(heading)
			ui.ScrollView().KeepFocus().Style(s.Width(s.Fill), s.Height(124)).Children(func() {
				ui.Text(func() string { p.tick.Get(); return p.Engine.Text() }).Style(s.Width(s.Fill), s.FontSize(13), s.TextColor(panelInk))
			})
			ui.Text(func() string {
				p.tick.Get()
				sel := p.Engine.Selection()
				return fmt.Sprintf("选区   %d → %d", sel.Anchor, sel.Head)
			}).Style(line)
			composition := func() string {
				p.tick.Get()
				r, ok := p.MarkedRange()
				if !ok {
					return ""
				}
				// What the input method shows, for checking a real one.
				text, _ := p.TextForRange(r)
				return fmt.Sprintf("组字   %q   %d → %d", text, r.Start, r.End)
			}
			ui.Show(func() bool { return composition() != "" }, func() { ui.Text(composition).Style(line) })
			p.typography()
			p.switches()
			ui.Button("恢复默认设置").KeepFocus().Style(s.Width(s.Fill)).
				Disabled(func() bool { return p.config.Get() == settings.Default() }).
				OnClick(func() { p.config.Set(settings.Default()) })
			c := ui.Current()
			ui.Show(func() bool { return c.Preferences().ReduceMotion }, func() {
				ui.Text("系统已减弱动态效果").Style(line)
			})
			ui.Text("最近事件").Style(heading)
			ui.Text(func() string {
				p.tick.Get()
				var lines []string
				for i := len(p.recent) - 1; i >= 0; i-- {
					ev := p.recent[i]
					lines = append(lines, fmt.Sprintf("v%d   %s   %s", ev.Version, ev.Kind, ev.Source))
				}
				return strings.Join(lines, "\n")
			}).Style(line, s.LineHeight(1.6))
		})
	})
}

// bind is a control's value as a signal that follows the setting both
// ways: a change of either shows in the other.
func bind[T comparable](config *ui.Signal[settings.Settings], get func(settings.Settings) T, set func(*settings.Settings, T)) *ui.Signal[T] {
	value := ui.NewSignal(get(config.Peek()))
	ui.Watch(value.Get, func(v, _ T) {
		if c := config.Peek(); get(c) != v {
			set(&c, v)
			config.Set(c)
		}
	})
	ui.Watch(func() T { return get(config.Get()) }, func(v, _ T) { value.Set(v) })
	return value
}

func (p *playground) typography() {
	ui.Text("排版").Style(heading)
	column := bind(p.config, func(c settings.Settings) int {
		for i, w := range settings.Widths {
			if w == c.Typography.Width {
				return i
			}
		}
		return 0
	}, func(c *settings.Settings, i int) { c.Typography.Width = settings.Widths[i] })
	ui.Segmented(column, columns...).FillEqually().KeepFocus().Label("书写宽度")
	var sizes []string
	for n := settings.MinSize; n <= settings.MaxSize; n++ {
		sizes = append(sizes, fmt.Sprint(n))
	}
	p.pick("正文字号", sizes, func(c settings.Settings) string { return fmt.Sprint(c.Typography.Size) }, func(c *settings.Settings, v string) {
		if n, err := strconv.Atoi(v); err == nil {
			c.Typography.Size = float32(n)
		}
	})
	var heights []string
	for _, h := range leadings {
		heights = append(heights, fmt.Sprint(h))
	}
	p.pick("行高", heights, func(c settings.Settings) string { return fmt.Sprint(c.Typography.LineHeight) }, func(c *settings.Settings, v string) {
		if h, err := strconv.ParseFloat(v, 32); err == nil {
			c.Typography.LineHeight = float32(h)
		}
	})
	all, mono := fontLists()
	for _, f := range []struct {
		label   string
		options []string
		field   func(*settings.Settings) *string
	}{
		{"中文字体", all, func(c *settings.Settings) *string { return &c.Typography.CJKFont }},
		{"西文字体", all, func(c *settings.Settings) *string { return &c.Typography.LatinFont }},
		{"代码字体", mono, func(c *settings.Settings) *string { return &c.Typography.CodeFont }},
	} {
		p.pick(f.label, f.options, func(c settings.Settings) string {
			if v := *f.field(&c); v != "" {
				return v
			}
			return systemFont
		}, func(c *settings.Settings, v string) {
			if v == systemFont {
				v = ""
			}
			*f.field(c) = v
		})
	}
}

// pick is one setting chosen from a list: its name, then the select.
func (p *playground) pick(label string, options []string, get func(settings.Settings) string, set func(*settings.Settings, string)) {
	value := bind(p.config, get, set)
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.Text(label).Style(s.Grow(1), s.FontSize(13), s.TextColor(panelInk), s.SingleLine(true))
		ui.Select(value, options).KeepFocus().Label(label).Style(s.MaxWidth(150))
	})
}

// The pauses that may keep to one undo step; 0 makes every edit a step.
const mergeUnit = " 毫秒"

var mergeWindows = []string{"0" + mergeUnit, "500" + mergeUnit, "750" + mergeUnit, "1000" + mergeUnit, "2000" + mergeUnit, "5000" + mergeUnit}

type toggle struct {
	label string
	field func(*settings.Settings) *bool
	// on, when set, is the group switch the item follows: off, it is
	// disabled and keeps its value for when the group is on again.
	on func(settings.Settings) bool
}

func (p *playground) switches() {
	m := func(f func(*settings.Motion) *bool) func(*settings.Settings) *bool {
		return func(c *settings.Settings) *bool { return f(&c.Motion) }
	}
	motionOn := func(c settings.Settings) bool { return c.Motion.Enabled }
	for _, t := range []toggle{
		{"书写动效   ⇧⌘M", m(func(x *settings.Motion) *bool { return &x.Enabled }), nil},
		{"光标滑动", m(func(x *settings.Motion) *bool { return &x.CaretSlide }), motionOn},
		{"光标快速跟随", m(func(x *settings.Motion) *bool { return &x.CaretFast }), func(c settings.Settings) bool { return motionOn(c) && c.Motion.CaretSlide }},
		{"光标呼吸", m(func(x *settings.Motion) *bool { return &x.CaretBreath }), motionOn},
		{"选区动画", m(func(x *settings.Motion) *bool { return &x.Selection }), motionOn},
		{"标记过渡", m(func(x *settings.Motion) *bool { return &x.Markers }), motionOn},
		{"标题过渡", m(func(x *settings.Motion) *bool { return &x.Headings }), motionOn},
		{"平滑滚动", m(func(x *settings.Motion) *bool { return &x.Scroll }), motionOn},
		{"选中文本工具栏", func(c *settings.Settings) *bool { return &c.Writing.Toolbar }, nil},
		{"语法高亮", func(c *settings.Settings) *bool { return &c.Markdown.Highlight }, nil},
		{"自动识别语言", func(c *settings.Settings) *bool { return &c.Markdown.DetectLanguage }, func(c settings.Settings) bool { return c.Markdown.Highlight }},
		{"打字机模式", func(c *settings.Settings) *bool { return &c.Writing.Typewriter }, nil},
		{"视觉反馈", func(c *settings.Settings) *bool { return &c.Writing.Feedback }, nil},
		{"按键提示", func(c *settings.Settings) *bool { return &c.Writing.Guides }, nil},
		{"目录", func(c *settings.Settings) *bool { return &c.Writing.Outline }, nil},
		{"标题井号常显", func(c *settings.Settings) *bool { return &c.Typography.HeadingMarks }, nil},
		{"列表按层缩进", func(c *settings.Settings) *bool { return &c.Typography.ListSteps }, nil},
	} {
		p.switchRow(t, false)
	}
	ui.Text("输入辅助").Style(heading)
	ty := func(f func(*settings.Typing) *bool) func(*settings.Settings) *bool {
		return func(c *settings.Settings) *bool { return f(&c.Typing) }
	}
	for _, g := range []struct {
		master toggle
		items  []toggle
	}{
		{toggle{"成对符号", ty(func(x *settings.Typing) *bool { return &x.Pairs.Enabled }), nil}, []toggle{
			{"括号配对", ty(func(x *settings.Typing) *bool { return &x.Pairs.Brackets }), nil},
			{"引号配对", ty(func(x *settings.Typing) *bool { return &x.Pairs.Quotes }), nil},
			{"越过右侧符号", ty(func(x *settings.Typing) *bool { return &x.Pairs.SkipCloser }), nil},
			{"空符号整对删除", ty(func(x *settings.Typing) *bool { return &x.Pairs.DeletePair }), nil},
		}},
		{toggle{"删除保护", ty(func(x *settings.Typing) *bool { return &x.Deletion.Enabled }), nil}, []toggle{
			{"空符号按两次删除", ty(func(x *settings.Typing) *bool { return &x.Deletion.EmptyPair }), nil},
		}},
		{toggle{"中日韩排版", ty(func(x *settings.Typing) *bool { return &x.CJK.Enabled }), nil}, []toggle{
			{"全角标点", ty(func(x *settings.Typing) *bool { return &x.CJK.FullWidth }), nil},
			{"与西文和数字间距", ty(func(x *settings.Typing) *bool { return &x.CJK.Spacing }), nil},
		}},
		{toggle{"西文排版", ty(func(x *settings.Typing) *bool { return &x.Western.Enabled }), nil}, []toggle{
			{"省略号与破折号", ty(func(x *settings.Typing) *bool { return &x.Western.Symbols }), nil},
			{"标点后空格", ty(func(x *settings.Typing) *bool { return &x.Western.Punctuation }), nil},
			{"撇号与引号内标点", ty(func(x *settings.Typing) *bool { return &x.Western.Quotes }), nil},
		}},
	} {
		p.switchRow(g.master, false)
		master := g.master.field
		for _, item := range g.items {
			item.on = func(c settings.Settings) bool { return *master(&c) }
			p.switchRow(item, true)
		}
	}
	p.switchRow(toggle{"Tab 跳出符号与格式", ty(func(x *settings.Typing) *bool { return &x.Keys.Leave }), nil}, false)
	p.switchRow(toggle{"逐级全选", ty(func(x *settings.Typing) *bool { return &x.Keys.GrowSelection }), nil}, false)
	p.switchRow(toggle{"词句", ty(func(x *settings.Typing) *bool { return &x.Keys.Words }), nil}, false)
	p.pick("连续输入合并间隔", mergeWindows, func(c settings.Settings) string {
		return strconv.Itoa(c.History.MergeWindow) + mergeUnit
	}, func(c *settings.Settings, v string) {
		c.History.MergeWindow, _ = strconv.Atoi(strings.TrimSuffix(v, mergeUnit))
	})
	p.switchRow(toggle{"有序列表自动编号", func(c *settings.Settings) *bool { return &c.Markdown.Renumber }, nil}, false)
}

// switchRow is one setting: its name on the left, a switch on the right.
// Items of a group are indented under the group's own switch.
func (p *playground) switchRow(t toggle, nested bool) {
	value := bind(p.config, func(c settings.Settings) bool { return *t.field(&c) }, func(c *settings.Settings, v bool) { *t.field(c) = v })
	disabled := func() bool { return t.on != nil && !t.on(p.config.Get()) }
	row := ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12))
	if nested {
		row.Style(s.Padding(0, 0, 0, 14))
	}
	row.Children(func() {
		// The name toggles the setting too, as a label does.
		ui.Text(t.label).Style(s.Grow(1), s.FontSize(13), s.TextColor(panelInk)).Disabled(disabled).
			OnClick(func() { value.Set(!value.Peek()) })
		ui.Switch(value, "").Label(t.label).KeepFocus().Disabled(disabled)
	})
}
