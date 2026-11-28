package pages

import (
	"github.com/stiffis/lazycider/internal/caps"
	"github.com/stiffis/lazycider/internal/clock"
	"github.com/stiffis/lazycider/internal/i18n"
	"github.com/stiffis/lazycider/internal/intent"
	"github.com/stiffis/lazycider/internal/tui/comp"
)

type Section uint8

const (
	SecAppleMusic Section = iota
	SecLibrary
	SecPins
	SecAppleMusicPlaylists
	SecPlaylists
	SecNone
)

type Deps struct {
	Env   *comp.Env
	Clock clock.Clock
}

type Spec struct {
	ID    intent.PageID
	Sec   Section
	Title i18n.Key
	Needs caps.Set
	New   func(d Deps, r intent.Route) comp.Component
}
