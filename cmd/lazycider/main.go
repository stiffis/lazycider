package main

import (
	"context"
	"fmt"
	"io"
	"os"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/term"

	"github.com/stiffis/lazycider/internal/clock"
	"github.com/stiffis/lazycider/internal/secret"
	"github.com/stiffis/lazycider/internal/term/kitty"
	"github.com/stiffis/lazycider/internal/term/probe"
	"github.com/stiffis/lazycider/internal/term/ttyin"
	"github.com/stiffis/lazycider/internal/tui"
)

const (
	schemeReportsOff = "\x1b[?2031l"
	exposedWarning   = "lazycider: the Cider token was readable by other users; regenerate it in Cider\n"
)

type session struct {
	stores stores
	probe  probe.Result
	in     *ttyin.Filter
}

func prepare(getenv func(string) string) session {
	s := session{stores: loadStores(getenv)}
	s.probe = probe.Run(getenv, probe.Budget)
	lipgloss.SetHasDarkBackground(s.probe.Dark)
	s.in = ttyin.New(os.Stdin, nil)
	return s
}

func finish(out io.Writer, s session, tty bool) {
	_ = kitty.Clear()
	if tty {
		_, _ = io.WriteString(out, schemeReportsOff)
	}
}

func warnings(errOut io.Writer, s session) {
	if s.stores.secrets.Has(secret.ProblemExposed) {
		_, _ = io.WriteString(errOut, exposedWarning)
	}
}

func main() { os.Exit(run()) }

func run() int {
	s := prepare(os.Getenv)
	tty := term.IsTerminal(os.Stdout.Fd())
	defer finish(os.Stdout, s, tty)
	defer warnings(os.Stderr, s)
	defer s.stores.config.Close()
	d, err := compose(context.Background(), os.Getenv, s.stores, s.probe, lipgloss.ColorProfile(), clock.Real{})
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return 1
	}
	if d.State != nil {
		defer d.State.Close()
	}
	if tty {
		d.Clipboard = func(seq string) { _, _ = io.WriteString(os.Stdout, seq) }
	}
	model := tui.New(d)
	defer model.Close()
	p := tea.NewProgram(model, tea.WithAltScreen(), tea.WithReportFocus(), tea.WithInput(s.in))
	s.in.OnScheme(func(dark bool) { p.Send(probe.SchemeChanged{Dark: dark}) })
	if tty && s.probe.SchemeNotify {
		_, _ = io.WriteString(os.Stdout, "\x1b[?2031h")
	}
	_, err = p.Run()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return 1
	}
	return 0
}
