package mygoeditor

import (
	"embed"
	"io/fs"

	"github.com/egoist/mygo/i18n"
)

//go:embed messages/*.json
var messageFiles embed.FS

// messages are what the view itself says, in the languages of messages/. It
// speaks the one shown by an app with catalogs of its own, which change a
// message with the key "asakiEditor.<key>".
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

func say(key string) string { return sayWith(key, nil) }

// sayWith is say for a message with args. An app without catalogs hears
// Chinese: MyGo takes it to be in English, whatever it is written in.
func sayWith(key string, args map[string]any) string {
	if i18n.Languages() == nil {
		return messages.Format(messages.Source(), key, args)
	}
	return messages.Say(key, args)
}

// says is the message of key as a binding: what shows it follows the
// language in place, where a message said once would have the app's window
// made anew.
func says(key string) func() string { return func() string { return say(key) } }
