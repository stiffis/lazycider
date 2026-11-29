package home

import (
	"github.com/stiffis/lazycider/internal/caps"
	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/i18n"
	"github.com/stiffis/lazycider/internal/intent"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/tui/comp"
	"github.com/stiffis/lazycider/internal/tui/comp/grid"
)

const TwoRowsBody = 26

type Model struct {
	*grid.Model
	caps   caps.Set
	pins   []music.Item
	recent []music.Item
	tall   bool
	text   *i18n.Catalog
}

func New(env *comp.Env) *Model {
	m := &Model{Model: grid.ForRoute(env, intent.Route{Page: intent.PageHome}), caps: env.Caps, text: env.Text}
	m.sync()
	return m
}

func (m *Model) Kinds() []event.Kind {
	return []event.Kind{event.KindPinsChanged, event.KindRecentlyPlayedLoaded, event.KindArtReady, event.KindCapsChanged, event.KindArtworkModeChanged}
}

func (m *Model) Resize(env *comp.Env, box comp.Box) {
	if tall := box.H >= TwoRowsBody; tall != m.tall {
		m.tall = tall
		m.sync()
	}
	m.Model.Resize(env, box)
}

func (m *Model) sync() {
	shelves := []grid.Shelf{{Title: m.text.T(i18n.ContentShelfPinned), Items: m.pins, Rows: 1, Empty: m.text.T(i18n.ContentPinsEmpty)}}
	if m.caps.Has(caps.RecentlyPlayed) {
		rows := 1
		if m.tall {
			rows = 2
		}
		shelves = append(shelves, grid.Shelf{Title: m.text.T(i18n.ContentPageRecentlyPlayed), Items: m.recent, Rows: rows})
	}
	m.Loaded(shelves)
}

func (m *Model) Handle(env *comp.Env, ev event.Event) comp.Effect {
	switch e := ev.(type) {
	case event.PinsChanged:
		m.pins = append(m.pins[:0:0], e.Pins...)
		m.text = env.Text
		m.sync()
		return m.WantArt(env)
	case event.RecentlyPlayedLoaded:
		if e.Err != nil {
			return comp.Effect{}
		}
		m.recent = append(m.recent[:0:0], e.Items...)
		m.text = env.Text
		m.sync()
		return m.WantArt(env)
	case event.CapsChanged:
		if e.Caps != m.caps {
			m.caps = e.Caps
			m.sync()
		}
	case event.ArtReady, event.ArtworkModeChanged:
		return m.Model.Handle(env, ev)
	}
	return comp.Effect{}
}

var _ comp.Subscriber = (*Model)(nil)
var _ comp.Actor = (*Model)(nil)
var _ comp.Resizer = (*Model)(nil)
var _ comp.Imager = (*Model)(nil)
