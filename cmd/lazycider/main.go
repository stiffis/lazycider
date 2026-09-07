package main

import (
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
	"lazycider/internal/term/kitty"
	"lazycider/internal/tui"
)

func main() {
	p := tea.NewProgram(tui.NewModel(), tea.WithAltScreen())
	_, err := p.Run()
	_ = kitty.Clear()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}
