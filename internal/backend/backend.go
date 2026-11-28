package backend

import (
	"github.com/stiffis/lazycider/internal/caps"
	"github.com/stiffis/lazycider/internal/music"
)

type Info struct {
	Kind     string
	Name     string
	Endpoint string
}

type StatusRequest struct {
	Want   music.FieldMask
	Expect *music.Expectation
}

type Backend interface {
	Info() Info
	Facets() Facets
	Caps() caps.Set
	Close() error
}
