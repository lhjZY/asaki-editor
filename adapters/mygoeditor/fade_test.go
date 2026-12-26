package mygoeditor

import (
	"bytes"
	"math/rand/v2"
	"reflect"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lhjZY/asaki-editor"
	"github.com/lhjZY/asaki-editor/settings"
	"github.com/lhjZY/asaki-editor/theme"
)

const fadeNote = "# 主题 **粗** 与 [链接](https://example.org)\n" +
	"正文 **加粗**、*斜体*、~~删除~~、`代码` 和 [排版规范](https://example.org/type) 😀，写得长一些，让它在栏宽里换到下一行去。\n" +
	"![图](a.png)\n" +
	"- [ ] 待办 `x`\n- [x] 做完 **了**\n1. 第一\n- 列表 *项*\n> 引用 **里** 的字\n###### 小标题 [六](https://example.org)\n" +
	"```go\n// 注释\nfunc main() {\n\tconst n = 42\n\tfmt.Println(\"你好\", n)\n}\n```\n" +
	"![晚到](b.png)\n![缺](c.png)\n```\nplain := true\n```\n\n尾 ~~a~~ **b**"

// between is the theme a fade shows at at, from 0, a, to 1, b.
func between(a, b theme.Theme, at float64) theme.Theme {
	var mix func(a, b reflect.Value)
	mix = func(a, b reflect.Value) {
		for i := range a.NumField() {
			switch x, y := a.Field(i), b.Field(i); x.Kind() {
			case reflect.Struct:
				mix(x, y)
			case reflect.Uint8:
				x.SetUint(uint64(float64(x.Uint()) + (float64(y.Uint())-float64(x.Uint()))*at + 0.5))
			case reflect.Bool:
				x.SetBool(at > 0.5 && y.Bool() || at <= 0.5 && x.Bool())
			}
		}
	}
	mix(reflect.ValueOf(&a).Elem(), reflect.ValueOf(&b).Elem())
	return a
}

func fadePage(t *testing.T) (*testView, *ui.Tester, *album) {
	a := &album{
		sizes: map[string][2]int{"a.png": {90, 40}, "b.png": {60, 50}, "c.png": {300, 60}},
		data:  map[string][]byte{"a.png": pngOf(90, 40, blue), "b.png": pngOf(60, 50, blue)},
	}
	v, tt := imagePage(t, fadeNote, a, 620, 1100)
	return v, tt, a
}

// A theme is only paint: through a fade every row keeps its layout, and
// what sets the text otherwise lays it out again.
func TestFadeKeepsLayouts(t *testing.T) {
	v, tt, _ := fadePage(t)
	tt.Advance(time.Second)
	// Copies, as MyGo would hand back the very layouts it keeps itself.
	layouts := func() (out []*ui.TextLayout) {
		for _, row := range v.layout.rows {
			l := *row.text
			row.text = &l
			out = append(out, row.text)
		}
		return out
	}
	was := layouts()
	for i := range 11 {
		th := between(theme.Light(), theme.Dark(), float64(i)/10)
		v.SetTheme(&th)
		tt.Frame()
		for k, row := range v.layout.rows {
			if row.text != was[k] && row.line.Kind != editor.ImageLine {
				t.Fatalf("step %d: %q was laid out again", i, row.line.Text)
			}
		}
		if ink := v.layout.rows[7].runs[0].ink; ink != color(th.Secondary) {
			t.Fatalf("step %d: the quote is in %v", i, ink)
		}
	}
	for name, change := range map[string]func(*settings.Settings){
		"size":    func(s *settings.Settings) { s.Typography.Size++ },
		"leading": func(s *settings.Settings) { s.Typography.LineHeight += 0.1 },
	} {
		was = layouts()
		s := v.Settings()
		change(&s)
		v.SetSettings(s)
		th := between(theme.Light(), theme.Dark(), 0.5)
		v.SetTheme(&th)
		tt.Frame()
		for k, row := range v.layout.rows {
			if row.text == was[k] && row.line.Kind != editor.ImageLine {
				t.Fatalf("%s: %q kept its layout", name, row.line.Text)
			}
		}
		v.SetTheme(nil)
		tt.Frame()
	}
}

// A page that keeps its layouts through fades shows, pixel for pixel, what
// one that lays every line out anew each frame does, whatever is done
// meanwhile.
func TestFadeShowsWhatShapingShows(t *testing.T) {
	kept, keptWindow, keptAlbum := fadePage(t)
	fresh, freshWindow, freshAlbum := fadePage(t)
	both := func(do func(v *testView, tt *ui.Tester)) {
		do(kept, keptWindow)
		for _, row := range fresh.layout.rows {
			row.moving, row.width = true, -1 // as if nothing of its layout held
		}
		do(fresh, freshWindow)
	}
	typed := func(s string) func(*testView, *ui.Tester) {
		return func(_ *testView, tt *ui.Tester) { tt.Type(s) }
	}
	key := func(mods ui.Modifiers, k ui.Key) func(*testView, *ui.Tester) {
		return func(_ *testView, tt *ui.Tester) { tt.Key(mods, k) }
	}
	r := rand.New(rand.NewPCG(67, 6))
	var at, to int
	actions := []func(*testView, *ui.Tester){
		typed("字"), typed("a"), typed("😀"), typed("*"), typed("`"),
		key(0, ui.KeyEnter), key(0, ui.KeyBackspace), key(0, ui.KeyDown), key(ui.Shift, ui.KeyUp), key(ui.Cmd, ui.KeyB), key(ui.Cmd, ui.KeyZ),
		func(v *testView, tt *ui.Tester) { v.Engine.Select(at, at); tt.Frame() },
		func(v *testView, tt *ui.Tester) { v.Engine.Select(at, to); tt.Frame() },
		func(_ *testView, tt *ui.Tester) { tt.Compose("shu ru", 6) },
		func(_ *testView, tt *ui.Tester) { tt.Type("输入") },
		func(v *testView, tt *ui.Tester) { v.Engine.Find("a"); tt.Frame() },
		func(v *testView, tt *ui.Tester) { v.Engine.FindNext(1); tt.Frame() },
		func(v *testView, tt *ui.Tester) { v.Engine.Find(""); tt.Frame() },
		func(_ *testView, tt *ui.Tester) { tt.Scroll(ui.Point{X: 300, Y: 300}, 0, float32(at%80-40)) },
		func(_ *testView, tt *ui.Tester) { tt.Resize(float32(560+at%80), 1100) },
		func(v *testView, tt *ui.Tester) {
			s := v.Settings()
			s.Typography.Size = float32(15 + at%4)
			s.Markdown.Highlight = at%3 > 0
			v.SetSettings(s)
			tt.Frame()
		},
	}
	light, dark := theme.Light(), theme.Dark()
	var shown [][]byte
	const steps = 120
	for i := range steps {
		leg := i % 40
		th := between(light, dark, min(1, float64(min(leg, 40-leg))/16))
		at, to = r.IntN(kept.Engine.Len()+1), r.IntN(kept.Engine.Len()+1)
		do := func(_ *testView, tt *ui.Tester) { tt.Frame() }
		if r.IntN(3) == 0 {
			do = actions[r.IntN(len(actions))]
		}
		both(func(v *testView, tt *ui.Tester) { v.SetTheme(&th); do(v, tt) })
		if i == 10 {
			keptAlbum.arrive(t, kept, keptWindow, 3)
			freshAlbum.arrive(t, fresh, freshWindow, 3)
		}
		if kept.Engine.Text() != fresh.Engine.Text() {
			t.Fatalf("step %d: the pages hold different text", i)
		}
		sameRows(t, i, kept, fresh)
		a, b := keptWindow.Image(), freshWindow.Image()
		if a.Rect != b.Rect || !bytes.Equal(a.Pix, b.Pix) {
			t.Fatalf("step %d: the pictures differ\n%q", i, kept.Engine.Text())
		}
		shown = append(shown, a.Pix)
	}
	if bytes.Equal(shown[0], shown[8]) || bytes.Equal(shown[8], shown[20]) {
		t.Fatal("the fade changed nothing")
	}
}
