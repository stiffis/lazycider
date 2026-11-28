package playback

import (
	"time"

	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/music"
)

const failuresShown = 2

func (s *Service) connection() event.ConnectionChanged {
	return event.ConnectionChanged{Health: s.health, Backend: s.info.Name}
}

func (s *Service) succeeded(evs []event.Event) []event.Event {
	flipped := !s.health.Connected
	s.health.Connected, s.health.EverConnected = true, true
	s.health.Failures = 0
	s.health.RetryAt = time.Time{}
	s.step = 0
	if flipped {
		evs = append(evs, s.connection())
	}
	return evs
}

func (s *Service) failed(evs []event.Event) []event.Event {
	flipped := s.health.Connected
	s.health.Connected = false
	s.health.Failures++
	s.step = min(s.step+1, maxBackoff)
	if flipped || s.health.Failures == failuresShown {
		evs = append(evs, s.connection())
	}
	if !s.health.EverConnected && s.status.State != music.StateStopped {
		s.status.State = music.StateStopped
		evs = append(evs, event.PlaybackChanged{Changed: music.FieldState, Status: s.status})
	}
	return evs
}

func (s *Service) resetBackoff() bool {
	if !s.disconnected() || s.step <= 1 {
		return false
	}
	s.step = 1
	return true
}
