package artsvc

import (
	"context"

	"github.com/stiffis/lazycider/internal/artwork"
	"github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/svc"
)

type Deps struct {
	Ctx     context.Context
	Store   *artwork.Store
	Backend backend.Backend
}

type Service struct {
	deps Deps
}

func New(d Deps) *Service { return &Service{deps: d} }

func (s *Service) ID() svc.ID { return svc.Art }

func (s *Service) Start() svc.Out { return svc.Out{} }

func (s *Service) Handle(m svc.Addressed) svc.Out { return svc.Out{} }

func (s *Service) OnEvent(e event.Event) svc.Out { return svc.Out{} }

func (s *Service) Stop() {}

type Request struct {
	Token uint16
	Ref   music.ArtworkRef
	Px    int
}

func (s *Service) Want(reqs []Request) svc.Out { return svc.Out{} }

func (s *Service) Drop(tokens []uint16) svc.Out { return svc.Out{} }

var _ svc.Service = (*Service)(nil)
