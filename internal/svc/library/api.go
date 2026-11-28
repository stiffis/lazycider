package library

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

func (s *Service) ID() svc.ID { return svc.Library }

func (s *Service) Start() svc.Out { return svc.Out{} }

func (s *Service) Handle(m svc.Addressed) svc.Out { return svc.Out{} }

func (s *Service) OnEvent(e event.Event) svc.Out { return svc.Out{} }

func (s *Service) Stop() {}

func (s *Service) LoadPlaylists() svc.Out { return svc.Out{} }

func (s *Service) Open(ref music.ItemRef) svc.Out { return svc.Out{} }

func (s *Service) LoadMore(ref music.ItemRef, token music.PageToken) svc.Out { return svc.Out{} }

func (s *Service) LoadSongs(token music.PageToken) svc.Out { return svc.Out{} }

func (s *Service) LoadSection(sec music.Section, token music.PageToken) svc.Out { return svc.Out{} }

func (s *Service) LoadRecentlyPlayed() svc.Out { return svc.Out{} }

func (s *Service) Pin(ref music.ItemRef, mark rune, on bool) svc.Out { return svc.Out{} }

func (s *Service) SetContextCursor(i int) svc.Out { return svc.Out{} }

var _ svc.Service = (*Service)(nil)
