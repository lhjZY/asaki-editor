package main

import "github.com/lhjZY/asaki-editor/wordseg"

// segment is the editor's Segmenter: ICU's Chinese and Japanese dictionary
// engine, as Incipit uses it. The dictionary is embedded and read in place,
// so nothing loads when the window opens.
func segment(run string) []string {
	var out []string
	for s := range wordseg.Segments(run) {
		out = append(out, s.Text)
	}
	return out
}
