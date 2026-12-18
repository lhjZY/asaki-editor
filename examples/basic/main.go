// Command basic exercises the public API without a UI or application host.
package main

import (
	"fmt"

	"github.com/lhjZY/asaki-editor"
)

func main() {
	e := editor.New("今天写计划")
	e.Select(len("今天写"), e.Len())
	e.Toggle(editor.Strong)
	fmt.Println(e.Text())
	for _, event := range e.Drain() {
		if event.Kind == editor.Changed {
			fmt.Printf("v%d %s [%d,%d) → %q\n", event.Version, event.Source, event.Start, event.End, event.Insert)
		}
	}
	e.Undo()
	fmt.Printf("撤销后 %s，选中 %q\n", e.Text(), e.Selected())
}
