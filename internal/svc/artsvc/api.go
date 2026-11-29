package artsvc

import (
	"context"

	"github.com/stiffis/lazycider/internal/artwork"
	"github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/music"
)

type Deps struct {
	Ctx     context.Context
	Store   *artwork.Store
	Backend backend.Backend
}

type Request struct {
	Token uint16
	Ref   music.ArtworkRef
	Px    int
}
