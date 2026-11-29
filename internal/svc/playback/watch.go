package playback

import (
	"context"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/svc"
)

const WatchAnchor = 10 * time.Second

type watcher struct {
	seq  uint64
	open bool
	on   bool
}

type watchMsg struct {
	seq    uint64
	ch     <-chan music.Change
	change music.Change
	ok     bool
	err    error
}

func (watchMsg) To() svc.ID { return svc.Playback }

func (s *Service) Watching() bool { return s.w.on }

func (s *Service) watchCmd() tea.Cmd {
	w := s.facets.Watch
	if w == nil || s.w.open {
		return nil
	}
	s.w.seq++
	s.w.open = true
	seq, ctx := s.w.seq, s.ctx
	return func() tea.Msg {
		ch, err := w.Watch(ctx)
		if err != nil {
			return watchMsg{seq: seq, err: err}
		}
		return receive(ctx, seq, ch)
	}
}

func receive(ctx context.Context, seq uint64, ch <-chan music.Change) tea.Msg {
	select {
	case c, ok := <-ch:
		return watchMsg{seq: seq, ch: ch, change: c, ok: ok}
	case <-ctx.Done():
		return watchMsg{seq: seq, err: ctx.Err()}
	}
}

func (s *Service) onWatch(m watchMsg) svc.Out {
	if m.seq != s.w.seq || !s.started {
		return svc.Out{}
	}
	if m.err != nil || !m.ok {
		s.w.open, s.w.on = false, false
		return svc.Out{}
	}
	s.w.on = true
	ctx, seq, ch := s.ctx, m.seq, m.ch
	next := func() tea.Msg { return receive(ctx, seq, ch) }
	want := m.change.Fields & music.FieldsAll
	queue := m.change.Queue && s.vis.Queue
	if m.change.Queue && !s.vis.Queue {
		s.queueStale = true
	}
	if want == 0 && !queue {
		return svc.Out{Cmd: next}
	}
	s.quiet = 0
	if s.disconnected() {
		return svc.Out{Cmd: next}
	}
	if s.lane.busy {
		s.lane.refresh |= want
		s.lane.queue = s.lane.queue || queue
		return svc.Out{Cmd: next}
	}
	return svc.Out{Cmd: tea.Batch(next, s.arm(0, plan{req: backend.StatusRequest{Want: want}, queue: queue}))}
}

func (s *Service) anchored(d time.Duration) time.Duration {
	if s.w.on && !s.disconnected() {
		return max(d, WatchAnchor)
	}
	return d
}
