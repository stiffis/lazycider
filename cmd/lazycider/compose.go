package main

import (
	"context"
	"math/rand/v2"
	"path/filepath"

	"github.com/muesli/termenv"

	"github.com/stiffis/lazycider/internal/artwork"
	"github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/backend/all"
	"github.com/stiffis/lazycider/internal/clock"
	"github.com/stiffis/lazycider/internal/config"
	"github.com/stiffis/lazycider/internal/lyrics"
	lyricsall "github.com/stiffis/lazycider/internal/lyrics/all"
	"github.com/stiffis/lazycider/internal/persist"
	"github.com/stiffis/lazycider/internal/secret"
	"github.com/stiffis/lazycider/internal/svc/settingsvc"
	"github.com/stiffis/lazycider/internal/term/probe"
	"github.com/stiffis/lazycider/internal/tui/app"
	"github.com/stiffis/lazycider/internal/ui/image"
)

const version = "dev"

type stores struct {
	dir     string
	config  *config.Store
	eff     *config.Effective
	secrets *secret.Store
}

func loadStores(getenv func(string) string) stores {
	dir, err := config.Dir()
	parent := ""
	if err == nil {
		parent = filepath.Dir(dir)
	}
	st := config.OpenStore(parent, getenv)
	eff := st.Load()
	return stores{dir: dir, config: st, eff: eff, secrets: secret.Load(secret.Options{Dir: dir, Getenv: getenv})}
}

func compose(ctx context.Context, getenv func(string) string, s stores, pr probe.Result, prof termenv.Profile, clk clock.Clock) (app.Deps, error) {
	eff := s.eff
	origin, _ := secret.NormalizeOrigin(eff.Backend.Cider.APIBase)
	d, ok := all.Lookup(eff.Backend.Kind)
	if !ok {
		return app.Deps{}, backend.NewError("open", backend.KindUnsupported, 0, "backend unavailable in this build")
	}
	b, err := d.Open(ctx, settingsvc.Options(eff), backend.Env{Secret: settingsvc.SecretFor(s.secrets, origin), Clock: clk})
	if err != nil {
		return app.Deps{}, err
	}
	info := b.Info()
	chain := lyrics.NewChain(lyricsall.Providers(), lyrics.Env{Backend: b.Facets().Lyrics, Name: info.Name, Clock: clk}, app.LyricsConfig(eff))
	art, err := artwork.NewStore(artwork.StoreOptions{
		Clock: clk, DiskBytes: int64(eff.Artwork.CacheMaxMB) << 20,
		FileRoots: []string{getenv("XDG_RUNTIME_DIR")},
	})
	if err != nil {
		art = nil
	}
	mode := image.Mode(eff.Artwork.Mode)
	state, stateErr := persist.Open()
	return app.Deps{
		Backend:        b,
		Backends:       all.Backends(),
		Config:         eff,
		Store:          s.config,
		Secrets:        s.secrets,
		Lyrics:         chain,
		Artwork:        art,
		Image:          image.NewRenderer(mode, image.Detect(getenv, mode, pr)),
		Probe:          pr,
		Profile:        prof,
		State:          state,
		StateOpenError: stateErr,
		Clock:          clk,
		Rand:           rand.Float64,
		Version:        version,
	}, nil
}
