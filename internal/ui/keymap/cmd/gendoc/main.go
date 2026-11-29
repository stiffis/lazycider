package main

import (
	"fmt"
	"strings"

	"github.com/stiffis/lazycider/internal/caps"
	"github.com/stiffis/lazycider/internal/i18n"
	"github.com/stiffis/lazycider/internal/ui/keymap"
)

func main() {
	contexts := [keymap.ContextCount]string{
		"Global", "Sidebar", "Track list", "Details", "Grid", "Queue", "History",
		"Lyrics", "Now playing", "Settings", "Help", "Command line", "Confirmation",
	}
	table, cat := keymap.DefaultVim(), i18n.Load("en")
	fmt.Println("# Keyboard reference\n\nGenerated from the default Vim bindings. Context-specific entries apply while the named pane or prompt has focus.")
	for ctx, name := range contexts {
		var rows []string
		for _, b := range keymap.Bindings(table, keymap.Context(ctx), ^caps.Set(0)) {
			if (b.Ctx == keymap.CtxAll) != (ctx == int(keymap.CtxNone)) {
				continue
			}
			seq := strings.ReplaceAll(keymap.SeqString(b.Seq), "|", `\|`)
			rows = append(rows, fmt.Sprintf("| `%s` | %s |", seq, strings.ReplaceAll(cat.T(b.Help), "|", `\|`)))
		}
		if len(rows) != 0 {
			fmt.Printf("\n## %s\n\n| Keys | Action |\n| --- | --- |\n%s\n", name, strings.Join(rows, "\n"))
		}
	}
}
