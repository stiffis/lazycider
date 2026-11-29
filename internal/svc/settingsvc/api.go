package settingsvc

import (
	"context"

	"github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/clock"
	"github.com/stiffis/lazycider/internal/config"
	"github.com/stiffis/lazycider/internal/secret"
)

type Deps struct {
	Ctx      context.Context
	Eff      *config.Effective
	Store    *config.Store
	Secrets  *secret.Store
	Backends []backend.Descriptor
	Clock    clock.Clock
}
