package catalog

import (
	"context"

	"github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/clock"
	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/svc"
)

type Deps struct {
	Ctx     context.Context
	Backend backend.Backend
	Clock   clock.Clock
}

type Service struct {
	deps Deps
}

func New(d Deps) *Service { return &Service{deps: d} }

func (s *Service) ID() svc.ID { return svc.Catalog }

func (s *Service) Start() svc.Out { return svc.Out{} }

func (s *Service) Handle(m svc.Addressed) svc.Out { return svc.Out{} }

func (s *Service) OnEvent(e event.Event) svc.Out { return svc.Out{} }

func (s *Service) Stop() {}

func (s *Service) Search(text string) svc.Out { return svc.Out{} }

func (s *Service) Open(ref music.ItemRef) svc.Out { return svc.Out{} }

func (s *Service) Preview(ref music.ItemRef) svc.Out { return svc.Out{} }

func (s *Service) Browse(page music.BrowsePage) svc.Out { return svc.Out{} }

var _ svc.Service = (*Service)(nil)
