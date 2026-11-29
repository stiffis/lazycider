package lyricsvc

import (
	"context"

	"github.com/stiffis/lazycider/internal/clock"
	"github.com/stiffis/lazycider/internal/lyrics"
)

type Deps struct {
	Ctx   context.Context
	Chain *lyrics.Chain
	Clock clock.Clock
}
