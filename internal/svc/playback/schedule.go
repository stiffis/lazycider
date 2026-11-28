package playback

import (
	"context"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/svc"
)

type plan struct {
	req   backend.StatusRequest
	queue bool
}

type cycleMsg struct {
	gen    uint64
	plan   plan
	status music.Status
	err    error
	queue  *music.Queue
	qerr   error
}

func (cycleMsg) To() svc.ID { return svc.Playback }

type tickMsg struct {
	gen  uint64
	plan plan
}

func (tickMsg) To() svc.ID { return svc.Playback }

func (s *Service) arm(d time.Duration, p plan) tea.Cmd {
	if s.facets.Player == nil {
		return nil
	}
	gen := s.gen.Add(1)
	if d <= 0 {
		return s.fetch(gen, p)
	}
	return tea.Tick(d, func(time.Time) tea.Msg { return tickMsg{gen: gen, plan: p} })
}

func (s *Service) onTick(m tickMsg) svc.Out {
	if m.gen != s.gen.Load() {
		return svc.Out{}
	}
	return svc.Out{Cmd: s.fetch(m.gen, m.plan)}
}

func (s *Service) fetch(gen uint64, p plan) tea.Cmd {
	if s.facets.Queue == nil {
		p.queue = false
	}
	player, queue, ctx, live, timeout := s.facets.Player, s.facets.Queue, s.ctx, &s.gen, s.timeout()
	return func() tea.Msg {
		if live.Load() != gen {
			return nil
		}
		return runCycle(ctx, timeout, player, queue, gen, p)
	}
}

func runCycle(ctx context.Context, timeout time.Duration, p backend.Player, q backend.QueueReader, gen uint64, pl plan) tea.Msg {
	if timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	m := cycleMsg{gen: gen, plan: pl}
	if pl.req.Want != 0 {
		m.status, m.err = p.Status(ctx, pl.req)
	}
	if pl.queue {
		qq, err := q.Queue(ctx)
		m.queue, m.qerr = &qq, err
	}
	return m
}

func (s *Service) timeout() time.Duration {
	if !s.health.Connected && s.health.Failures > 0 {
		return s.prof.ProbeTimeout
	}
	return 0
}

func (s *Service) rand() float64 {
	if s.opts.Rand == nil {
		return 0.5
	}
	return s.opts.Rand()
}

func (s *Service) next(now time.Time) (time.Duration, plan) {
	if !s.health.Connected {
		if d, ok := s.prof.backoff(s.health.Failures); ok {
			d = s.prof.jitter(d, s.rand())
			return d, plan{req: backend.StatusRequest{Want: music.FieldTrack | music.FieldPosition | music.FieldState}}
		}
	}
	st := s.status.State
	if !s.status.HasTrack && s.status.Known&music.FieldTrack != 0 {
		st = music.StateStopped
	}
	d := s.prof.base(st)
	if s.prof.StretchAfter > 0 && s.quiet >= s.prof.StretchAfter && now.Sub(s.lastInput) > quietInput {
		if st != music.StateStopped {
			if sd := s.prof.stretched(st); sd > 0 {
				d = sd
			}
		}
	}
	if s.prof.EndWake > 0 && st == music.StatePlaying && s.status.Duration > 0 {
		left := s.status.Duration - s.status.PositionAt(now)
		if left > 0 && left+s.prof.EndWake < d {
			d = left + s.prof.EndWake
		}
	}
	d = s.prof.jitter(d, s.rand())
	return d, s.planAt(now.Add(d), 0, false)
}

func (s *Service) planAt(at time.Time, extra music.FieldMask, queue bool) plan {
	want := music.FieldsFast | extra
	if slow := s.prof.slow(s.status.HasTrack); slow <= 0 || at.Sub(s.lastSlow) >= slow {
		want |= music.FieldsSlow
	}
	p := plan{req: backend.StatusRequest{Want: want}}
	if s.vis.Queue && (queue || s.queueStale || at.Sub(s.lastQueue) >= s.prof.QueueVisible) {
		p.queue = true
	}
	if s.opts.Infer && s.status.Known&music.FieldState != 0 {
		p.req.Expect = &music.Expectation{TrackID: s.status.Track.Ref.ID, State: s.status.State, Position: s.status.PositionAt(at), At: at}
	}
	return p
}

func (s *Service) armNext(now time.Time) tea.Cmd {
	d, p := s.next(now)
	if !s.health.Connected && s.health.Failures > 0 {
		s.health.RetryAt = now.Add(d)
	}
	return s.arm(d, p)
}

func (s *Service) onCycle(m cycleMsg) svc.Out {
	if m.gen != s.gen.Load() {
		return svc.Out{}
	}
	now := s.clk.Now()
	var evs []event.Event
	before := len(evs)
	if m.plan.req.Want != 0 {
		if m.err != nil {
			evs = s.failed(evs)
		} else {
			evs = s.succeeded(evs)
			if m.plan.req.Want&music.FieldsSlow == music.FieldsSlow {
				s.lastSlow = now
			}
			var changed bool
			evs, changed = s.apply(m.status, evs)
			if changed && !m.plan.queue {
				s.queueStale = true
			}
		}
	}
	if m.queue != nil {
		s.lastQueue = now
		evs = s.applyQueue(*m.queue, m.qerr, evs)
	}
	if len(evs) == before {
		s.quiet++
	} else {
		s.quiet = 0
	}
	return svc.Out{Cmd: s.armNext(now), Events: evs}
}

func trackID(st music.Status) string { return strings.TrimSpace(st.Track.Ref.ID) }
