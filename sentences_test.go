package editor_test

import (
	"strings"
	"testing"

	"github.com/lhjZY/asaki-editor"
)

func TestSentenceAt(t *testing.T) {
	for _, c := range []struct{ text, want string }{
		{"今|天很好。我们去散步。", "今天很好。"},
		{"今天很好。|我们去散步。", "我们去散步。"},
		{"今天很好。我们去散步。|", "我们去散步。"},
		{"真的吗？|真的！好……吧", "真的！"},
		{"他说：“走|吧。”然后走了。", "他说：“走吧。”"},
		{"One here. | Two is 3.5 here. Three", "One here."},
		{"One here. T|wo is 3.5 here. Three", "Two is 3.5 here."},
		{"没有|句号", "没有句号"},
		// Not the prefix, wherever in the line it is asked for.
		{"|# 标题。后文", "标题。"},
		{"- [ ] 买|菜。做饭。", "买菜。"},
		{"> 引用|。", "引用。"},
		// Markers go with a sentence that holds their text, and come
		// between no stop and its closing quote.
		{"**很|好。**后文。", "**很好。**"},
		{"**很好。**后|文。", "后文。"},
		{"**一|。二。**三。", "一。"},
		{"“**走吧。**”然|后", "然后"},
		{"“**走|吧。**”然后", "“**走吧。**”"},
		{"***很|好。***后文。", "***很好。***"},
		{"见[文|档。](https://a.b/c?d=e)后文。", "见[文档。](https://a.b/c?d=e)"},
		// The stops in code end nothing.
		{"运行 `a。b! C` 再|看。后文。", "运行 `a。b! C` 再看。"},
		{"\\*很|好。后文", "\\*很好。"},
		// Without sentences, the line.
		{"```\na. |B. c\n```", "a. B. c"},
		{"- |\n后", "- "},
		{"前\n|\n后", ""},
	} {
		off := strings.Index(c.text, "|")
		e := editor.New(strings.Replace(c.text, "|", "", 1))
		if a, b := e.SentenceAt(off); e.Text()[a:b] != c.want {
			t.Errorf("%s: %q, want %q", c.text, e.Text()[a:b], c.want)
		}
	}
}
