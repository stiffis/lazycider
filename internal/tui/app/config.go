package app

import (
	"github.com/stiffis/lazycider/internal/config"
	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/term/probe"
	"github.com/stiffis/lazycider/internal/ui/theme"
)

func themeSpec(c *config.Effective, p probe.Result) theme.Spec {
	return theme.Spec{Mode: uint8(c.Theme.Mode), Family: uint8(c.Theme.Family), Background: uint8(c.Theme.Background), Probe: p}
}

func (a *App) onConfig(e event.ConfigChanged) {
	if e.Areas == 0 {
		return
	}
	a.env.Rev++
	a.frame.Reset()
}
