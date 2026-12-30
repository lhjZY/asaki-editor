package mygoeditor

import (
	"embed"
	"io/fs"

	"github.com/egoist/mygo/i18n"
)

//go:embed messages/*.json
var messageFiles embed.FS

// messages are what the view itself says, in the languages of messages/. It
// speaks the one the app shows (mygo.App.Locale), Chinese in an app of none
// of them; an app changes a message with the key "asakiEditor.<key>" of its
// own catalogs.
var messages = func() *i18n.Catalog {
	files, err := fs.Sub(messageFiles, "messages")
	if err != nil {
		panic(err)
	}
	c, err := i18n.NewLibraryCatalog(files, "zh-Hans", "asakiEditor")
	if err != nil {
		panic(err)
	}
	return c
}()

func say(key string) string { return messages.Say(key, nil) }

// says is the message of key as a binding: what shows it follows the
// language in place, where a message said once would have the app's window
// made anew.
func says(key string) func() string { return func() string { return say(key) } }
