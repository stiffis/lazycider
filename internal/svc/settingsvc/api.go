package settingsvc

import (
	"context"

	"github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/clock"
	"github.com/stiffis/lazycider/internal/config"
	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/secret"
	"github.com/stiffis/lazycider/internal/svc"
)

type Deps struct {
	Ctx      context.Context
	Eff      *config.Effective
	Store    *config.Store
	Secrets  *secret.Store
	Backends []backend.Descriptor
	Clock    clock.Clock
}

type Service struct {
	deps Deps
}

func New(d Deps) *Service { return &Service{deps: d} }

func (s *Service) ID() svc.ID { return svc.Settings }

func (s *Service) Start() svc.Out { return svc.Out{} }

func (s *Service) Handle(m svc.Addressed) svc.Out { return svc.Out{} }

func (s *Service) OnEvent(e event.Event) svc.Out { return svc.Out{} }

func (s *Service) Stop() {}

func (s *Service) Effective() *config.Effective { return s.deps.Eff }

func (s *Service) Apply(p config.Patch) svc.Out { return svc.Out{} }

func (s *Service) Flush() svc.Out { return svc.Out{} }

var _ svc.Service = (*Service)(nil)
