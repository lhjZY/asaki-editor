package editor

import (
	"github.com/ekesti/limn"
	"github.com/ekesti/limn/lang"
)

// Token covers bytes of the code body, excluding the Markdown fences.
type Token struct {
	From, To int
	Category string
}

// Highlight can be called outside the editor on a snapshot of one block.
// Inferred languages are presentation hints and never mutate Markdown.
func Highlight(code, language string, detect bool) (string, []Token) {
	if language == "" && detect {
		language = limn.Detect(code)
	}
	registry := lang.All()
	if language == "" || language == "plain" || registry.Lookup(language) == nil {
		return language, nil
	}
	var tokens []Token
	registry.EachToken(code, language, func(t limn.Token) {
		if t.Kind != limn.Plain {
			tokens = append(tokens, Token{int(t.Start), int(t.End), t.Kind.String()})
		}
	})
	return language, tokens
}
