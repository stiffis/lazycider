package app

import (
	"os"
	"time"

	"github.com/stiffis/lazycider/internal/config"
	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/i18n"
	"github.com/stiffis/lazycider/internal/lyrics"
	lyricsall "github.com/stiffis/lazycider/internal/lyrics/all"
	"github.com/stiffis/lazycider/internal/svc"
	"github.com/stiffis/lazycider/internal/svc/playback"
	"github.com/stiffis/lazycider/internal/term/probe"
	"github.com/stiffis/lazycider/internal/ui/keymap"
	"github.com/stiffis/lazycider/internal/ui/theme"
)

const liveAreas = config.AreaSet(config.AreaLocale | config.AreaKeys | config.AreaLayout | config.AreaLyrics | config.AreaArtwork | config.AreaPolling)

func themeSpec(c *config.Effective, p probe.Result) theme.Spec {
	return theme.Spec{Mode: uint8(c.Theme.Mode), Family: uint8(c.Theme.Family), Background: uint8(c.Theme.Background), Probe: p}
}

func language(c *config.Effective) string { return i18n.Detect(c.Language, os.Getenv) }

func keyOptions(c *config.Effective) keymap.Options {
	return keymap.Options{Timeout: time.Duration(c.Keys.TimeoutLen) * time.Millisecond, WhichKey: c.Keys.WhichKey}
}

func keyPrefs(c *config.Effective) event.KeyPrefs {
	k := c.Keys
	return event.KeyPrefs{
		TimeoutMS: k.TimeoutLen, WhichKey: k.WhichKey, LegacyHints: k.LegacyHints,
		IgnoreCase: k.IgnoreCase, SmartCase: k.SmartCase, WrapScan: k.WrapScan, HLSearch: k.HLSearch, IncSearch: k.IncSearch,
	}
}

func widthCols(w config.Width) int {
	if w.Auto {
		return 0
	}
	return w.Cols
}

func layoutPrefs(c *config.Effective) event.LayoutPrefs {
	l := c.Layout
	p := event.LayoutPrefs{SidebarCols: widthCols(l.SidebarWidth), RightCols: widthCols(l.RightWidth), SearchBox: l.SearchBox, Cover: l.Cover}
	for _, s := range l.Sections {
		if s.On {
			p.Sections = append(p.Sections, s.ID)
		}
	}
	return p
}

func lyricsOrder(c *config.Effective) ([]string, []bool) {
	ts := c.LyricsProviders()
	order := make([]string, len(ts))
	on := make([]bool, len(ts))
	for i, t := range ts {
		order[i], on[i] = t.ID, t.On
	}
	return order, on
}

func LyricsConfig(c *config.Effective) lyrics.ChainConfig {
	cfg := lyricsall.Defaults(c.Backend.Kind)
	order, on := lyricsOrder(c)
	cfg.Order = order
	cfg.Disabled = make(map[string]bool, len(order))
	for i, id := range order {
		if !on[i] {
			cfg.Disabled[id] = true
		}
	}
	return cfg
}

func profileFor(c *config.Effective) playback.Profile {
	if c.Polling.Profile == config.ProfileSaver {
		return playback.Saver()
	}
	return playback.Normal()
}

func (a *App) onConfig(e event.ConfigChanged) {
	if e.Eff == nil {
		return
	}
	a.deps.Config = e.Eff
	a.applyAreas(e.Areas, e.Eff)
}

func (a *App) applyAreas(areas config.AreaSet, c *config.Effective) {
	if areas == 0 {
		return
	}
	cold := false
	if areas.Has(config.AreaTheme) {
		a.env.Theme = theme.Compile(themeSpec(c, a.deps.Probe), a.deps.Profile)
		cold = true
	}
	if areas.Has(config.AreaLocale) {
		if lang := language(c); lang != a.env.Text.Lang() {
			a.env.Text = i18n.Load(lang)
			a.announceRoute()
			cold = true
		}
	}
	var evs []event.Event
	if areas.Has(config.AreaKeys) {
		a.keys.SetOptions(keyOptions(c))
		evs = append(evs, event.KeyOptionsChanged{Opts: keyPrefs(c)})
	}
	if areas.Has(config.AreaArtwork) {
		evs = append(evs, event.ArtworkModeChanged{Mode: uint8(c.Artwork.Mode)})
		cold = true
	}
	if areas.Has(config.AreaLyrics) {
		if a.deps.Lyrics != nil {
			a.deps.Lyrics.Reconfigure(LyricsConfig(c))
		}
		order, on := lyricsOrder(c)
		evs = append(evs, event.LyricsProvidersChanged{Order: order, Enabled: on})
	}
	if areas.Has(config.AreaLayout) {
		evs = append(evs, event.LayoutOptionsChanged{Opts: layoutPrefs(c)})
	}
	if cold {
		a.env.Rev++
		a.frame.Reset()
	}
	if areas.Has(config.AreaPolling) && a.play != nil {
		a.pump(a.play.SetProfile(profileFor(c)))
	}
	a.pump(svc.Out{Events: evs})
	if areas.Has(config.AreaLayout) && a.size.W > 0 {
		a.relayout()
	}
}

func (a *App) bootConfig() {
	c := a.deps.Config
	if c == nil {
		return
	}
	areas := liveAreas
	if c.Polling.Profile == config.ProfileNormal {
		areas &^= config.AreaSet(config.AreaPolling)
	}
	a.applyAreas(areas, c)
}
