package persistsvc

import (
	"context"

	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/persist"
	"github.com/stiffis/lazycider/internal/svc"
)

type Deps struct {
	Ctx   context.Context
	Store *persist.Store
}

type Service struct {
	deps Deps
}

func New(d Deps) *Service { return &Service{deps: d} }

func (s *Service) ID() svc.ID { return svc.Persist }

func (s *Service) Start() svc.Out { return svc.Out{} }

func (s *Service) Handle(m svc.Addressed) svc.Out { return svc.Out{} }

func (s *Service) OnEvent(e event.Event) svc.Out { return svc.Out{} }

func (s *Service) Stop() {}

func (s *Service) Load() svc.Out { return svc.Out{} }

func (s *Service) Save() svc.Out { return svc.Out{} }

func (s *Service) SaveAndQuit() svc.Out { return svc.Out{} }

func (s *Service) SetUI(ui persist.UI) {}

var _ svc.Service = (*Service)(nil)
