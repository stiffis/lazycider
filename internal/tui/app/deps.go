package app

import (
	"github.com/muesli/termenv"

	"github.com/stiffis/lazycider/internal/artwork"
	"github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/clock"
	"github.com/stiffis/lazycider/internal/config"
	"github.com/stiffis/lazycider/internal/lyrics"
	"github.com/stiffis/lazycider/internal/persist"
	"github.com/stiffis/lazycider/internal/secret"
	"github.com/stiffis/lazycider/internal/term/probe"
	"github.com/stiffis/lazycider/internal/ui/image"
)

type Deps struct {
	Backend        backend.Backend
	Backends       []backend.Descriptor
	Config         *config.Effective
	Store          *config.Store
	Secrets        *secret.Store
	Lyrics         *lyrics.Chain
	Artwork        *artwork.Store
	Image          image.Renderer
	Probe          probe.Result
	Profile        termenv.Profile
	State          *persist.Store
	StateOpenError error
	Clock          clock.Clock
	Rand           func() float64
	Version        string
	Strict         bool
	Clipboard      func(string)
}
