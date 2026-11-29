package library

import (
	"context"

	"github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/clock"
)

type Deps struct {
	Ctx     context.Context
	Backend backend.Backend
	Clock   clock.Clock
}
