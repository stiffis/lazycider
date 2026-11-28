package lyricsvc

import (
	"context"

	"github.com/stiffis/lazycider/internal/clock"
	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/lyrics"
	"github.com/stiffis/lazycider/internal/svc"
)

type Deps struct {
	Ctx   context.Context
	Chain *lyrics.Chain
	Clock clock.Clock
}

type Service struct {
	deps Deps
}

func New(d Deps) *Service { return &Service{deps: d} }

func (s *Service) ID() svc.ID { return svc.Lyrics }

func (s *Service) Start() svc.Out { return svc.Out{} }

func (s *Service) Handle(m svc.Addressed) svc.Out { return svc.Out{} }

func (s *Service) OnEvent(e event.Event) svc.Out { return svc.Out{} }

func (s *Service) Stop() {}

func (s *Service) SetVisible(v bool) svc.Out { return svc.Out{} }

func (s *Service) Refresh() svc.Out { return svc.Out{} }

var _ svc.Service = (*Service)(nil)
