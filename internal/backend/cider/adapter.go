package cider

import (
	"sync"

	"github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/caps"
	"github.com/stiffis/lazycider/internal/clock"
)

const (
	kindName    = "cider"
	displayName = "Cider"
)

type Adapter struct {
	c      *Client
	clock  clock.Clock
	volMu  sync.Mutex
	facets backend.Facets
}

func NewAdapter(c *Client, clk clock.Clock) *Adapter {
	if c == nil {
		c = NewFromEnv()
	}
	if clk == nil {
		clk = clock.Real{}
	}
	a := &Adapter{c: c, clock: clk}
	a.facets = a.buildFacets()
	return a
}

func (a *Adapter) buildFacets() backend.Facets {
	return backend.Facets{
		Player:   a,
		Volume:   a,
		Modes:    a,
		Autoplay: a,
		Starter:  a,
		Queue:    a,
		Library:  a,
		Catalog:  a,
		Lyrics:   a,
	}
}

func (a *Adapter) Info() backend.Info {
	return backend.Info{Kind: kindName, Name: displayName, Endpoint: a.c.base.String()}
}

func (a *Adapter) Facets() backend.Facets { return a.facets }

func (a *Adapter) Caps() caps.Set { return a.facets.Caps() }

func (a *Adapter) Close() error {
	a.c.http.CloseIdleConnections()
	return nil
}

func (a *Adapter) Warning() string { return a.c.Warning() }
