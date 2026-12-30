package mygoeditor

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"
	"unicode"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"
)

func readMessages(t *testing.T, tag string) map[string]string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("messages", tag+".json"))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func hasHan(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return unicode.Is(unicode.Han, r) })
}

// Every message the code says is there in both languages, and no other.
func TestMessagesAreInEveryLanguage(t *testing.T) {
	zh, en := readMessages(t, "zh-Hans"), readMessages(t, "en")
	for key := range zh {
		if en[key] == "" || hasHan(en[key]) {
			t.Errorf("%s is %q in English", key, en[key])
		}
	}
	if len(en) != len(zh) {
		t.Errorf("%d messages in English, %d in Chinese", len(en), len(zh))
	}
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	var code strings.Builder
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		code.Write(b)
	}
	for _, m := range regexp.MustCompile(`\b(?:says?|sayWith)\("(\w+)"`).FindAllStringSubmatch(code.String(), -1) {
		if zh[m[1]] == "" {
			t.Errorf("no message %q", m[1])
		}
	}
	for key := range zh {
		if !strings.Contains(code.String(), `"`+key+`"`) {
			t.Errorf("nothing says %q", key)
		}
	}
}

// registerApp makes the test an app with messages of its own: only
// such an app changes its language.
func registerApp(t *testing.T) {
	t.Helper()
	app, err := i18n.NewCatalog(fstest.MapFS{"zh-Hans.json": {Data: []byte("{}")}, "en.json": {Data: []byte("{}")}}, "en")
	if err != nil {
		t.Fatal(err)
	}
	i18n.Register(app)
	t.Cleanup(func() { i18n.Unregister(app) })
}

// What the view shows by itself changes with the app's language, in place.
func TestViewSpeaksTheAppsLanguage(t *testing.T) {
	registerApp(t)
	names := func(tt *ui.Tester) (out []string) {
		for _, n := range tt.AccessAll() {
			out = append(out, n.Name)
		}
		return append(out, tt.Texts()...)
	}
	for _, c := range []struct {
		what, text string
		do         func(*testView, *ui.Tester)
		zh, en     []string
	}{
		{"a selection's toolbar", "some words", func(v *testView, tt *ui.Tester) {
			a, b := pointAt(t, v, 0), pointAt(t, v, 4)
			tt.Press(ui.Point{X: a.X, Y: a.Y}, 0)
			tt.MoveTo(ui.Point{X: b.X, Y: b.Y})
			tt.Release(ui.Point{X: b.X, Y: b.Y})
			if err := tt.Click("更多"); err != nil {
				t.Fatal(err)
			}
		}, []string{"粗体", "斜体", "代码", "链接", "更多", "复制", "剪切", "全选"}, []string{"Bold", "Italic", "Code", "Link", "More", "Copy", "Cut", "Select all"}},
		{"the link dialog", "[words](https://example.com)", func(v *testView, tt *ui.Tester) {
			v.Engine.Select(2, 2)
			v.editLink()
		}, []string{"编辑链接", "链接文字", "链接地址", "移除链接", "取消", "确定"}, []string{"Edit link", "Link text", "Link address", "Remove link", "Cancel", "OK"}},
		{"an address that runs a script", "words", func(v *testView, tt *ui.Tester) {
			v.Engine.Select(0, 5)
			v.editLink()
			v.linkURL.Set("javascript:x")
		}, []string{"添加链接", "不支持会运行脚本的地址"}, []string{"Add link", "Addresses that run scripts aren't supported"}},
		{"a code block", "```\nx\n```\n", func(v *testView, tt *ui.Tester) {
			tt.MoveTo(pointAt(t, v, len("```\n")))
		}, []string{"语言", "代码语言", "复制代码"}, []string{"Language", "Code language", "Copy code"}},
	} {
		v, tt := newTester(t, c.text, 800, 600)
		tt.SetLocale("zh-Hans")
		c.do(v, tt)
		tt.Advance(time.Second)
		for _, w := range c.zh {
			if !slices.Contains(names(tt), w) {
				t.Errorf("%s in Chinese has no %q: %q", c.what, w, names(tt))
			}
		}
		tt.SetLocale("en")
		tt.Advance(time.Second)
		for _, w := range c.en {
			if !slices.Contains(names(tt), w) {
				t.Errorf("%s in English has no %q: %q", c.what, w, names(tt))
			}
		}
		if i := slices.IndexFunc(names(tt), hasHan); i >= 0 {
			t.Errorf("%s in English says %q", c.what, names(tt)[i])
		}
		tt.SetLocale("")
	}
}

// The menu a right click opens, and the languages of code, are said as they
// open.
func TestMenusSpeakTheAppsLanguage(t *testing.T) {
	registerApp(t)
	v, tt := newTester(t, "some words", 800, 600)
	defer tt.SetLocale("")
	for _, c := range []struct {
		tag, want string
	}{
		{"zh-Hans", "剪切 拷贝 粘贴 - 粗体 斜体 删除线 行内代码 链接… - 全选"},
		{"en", "Cut Copy Paste - Bold Italic Strikethrough Inline code Link… - Select all"},
	} {
		tt.SetLocale(c.tag)
		tt.RightClickAt(pointAt(t, v, 2))
		if got := strings.Join(tt.Menu(), " "); got != c.want {
			t.Errorf("the menu in %s is %q", c.tag, got)
		}
		tt.CloseMenu()
	}
	for tag, want := range map[string]string{"zh-Hans": "纯文本", "en": "Plain text"} {
		tt.SetLocale(tag)
		if got := languageLabel("plain"); got != want {
			t.Errorf("plain is %q in %s", got, tag)
		}
	}
}

// An app without messages of its own hears Chinese, as it always has,
// though MyGo takes it to be in English.
func TestAppWithoutMessagesHearsChinese(t *testing.T) {
	_, tt := newTester(t, "some words", 800, 600)
	defer tt.SetLocale("")
	tt.SetLocale("en")
	if got := say("cancel"); got != "取消" {
		t.Errorf("cancel is %q", got)
	}
}
