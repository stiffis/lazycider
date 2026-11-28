package comp

import (
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/stiffis/lazycider/internal/caps"
	"github.com/stiffis/lazycider/internal/clock"
	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/i18n"
	"github.com/stiffis/lazycider/internal/intent"
	"github.com/stiffis/lazycider/internal/persist"
	"github.com/stiffis/lazycider/internal/ui/image"
	"github.com/stiffis/lazycider/internal/ui/keymap"
	"github.com/stiffis/lazycider/internal/ui/theme"
)

type Env struct {
	Theme *theme.Theme
	Text  *i18n.Catalog
	Caps  caps.Set
	Hints *keymap.Hints
	Img   image.Renderer
	Clock clock.Clock
	Rev   uint64
}

type Box struct {
	W, H    int
	Focused bool
}

type Effect struct {
	Intent intent.Intent
	Cmd    tea.Cmd
}

type Outcome struct {
	Handled bool
	Effect
}

type Component interface {
	Rev() uint64
	View(env *Env, box Box) []string
}

type Resizer interface{ Resize(env *Env, box Box) }

type Handler interface {
	Handle(env *Env, ev event.Event) Effect
}

type Subscriber interface {
	Handler
	Kinds() []event.Kind
}

type Actor interface {
	Context() keymap.Context
	Act(env *Env, inv keymap.Invocation) Outcome
}

type Ticker interface {
	Deadline() (time.Time, bool)
	Tick(env *Env, now time.Time)
}

type Persister interface {
	SaveUI(ui *persist.UI)
	LoadUI(ui persist.UI)
}

type Imager interface {
	Slots() []image.Slot
}
