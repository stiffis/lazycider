package persistsvc

import (
	"context"

	"github.com/stiffis/lazycider/internal/persist"
)

type Deps struct {
	Ctx   context.Context
	Store *persist.Store
}
