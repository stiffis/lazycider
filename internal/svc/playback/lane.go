package playback

import (
	"context"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/svc"
)

type lane struct {
	pending []Action
	busy    bool
	seq     uint64
	refresh music.FieldMask
	queue   bool
	failed  bool
}

type laneMsg struct {
	seq    uint64
	act    Action
	volume int
	err    error
}

func (laneMsg) To() svc.ID { return svc.Playback }

func (s *Service) enqueue(a Action) svc.Out {
	run := s.runner(a)
	if run == nil {
		return svc.Out{Events: []event.Event{event.ControlFailed{Action: a.Kind.String(), Err: backend.ErrUnsupported, Backend: s.info.Name}}}
	}
	if !s.lane.busy {
		cmd := s.begin(a, run)
		return svc.Out{Cmd: cmd, Events: []event.Event{event.LaneChanged{Busy: true, Pending: s.Pending()}}}
	}
	limit := s.opts.LaneCap
	if limit <= 0 {
		s.lane.pending = append(s.lane.pending, a)
		return svc.Out{}
	}
	if s.coalesce(a) {
		return svc.Out{}
	}
	var evs []event.Event
	if len(s.lane.pending) >= limit {
		dropped := s.lane.pending[0]
		s.lane.pending = append(s.lane.pending[:0], s.lane.pending[1:]...)
		evs = append(evs,
			event.ControlFailed{Action: dropped.Kind.String(), Err: backend.ErrBusy, Backend: s.info.Name},
			event.LaneOverflowNotice())
	}
	s.lane.pending = append(s.lane.pending, a)
	return svc.Out{Events: evs}
}

func (s *Service) dropLast(n int) {
	s.lane.pending = s.lane.pending[:len(s.lane.pending)-n]
}

func (s *Service) coalesce(a Action) bool {
	p := s.lane.pending
	if len(p) == 0 {
		return false
	}
	last := &p[len(p)-1]
	switch a.Kind {
	case ActVolume:
		switch last.Kind {
		case ActVolume:
			last.Delta += a.Delta
			return true
		case ActSetVolume:
			last.Value = clampPercent(last.Value + a.Delta)
			return true
		}
	case ActSetVolume:
		if last.Kind == ActVolume || last.Kind == ActSetVolume {
			*last = a
			return true
		}
	case ActToggleShuffle, ActToggleAutoplay:
		if last.Kind == a.Kind {
			s.dropLast(1)
			return true
		}
	case ActCycleRepeat:
		if len(p) >= 2 && last.Kind == ActCycleRepeat && p[len(p)-2].Kind == ActCycleRepeat {
			s.dropLast(2)
			return true
		}
	case ActSeek:
		if last.Kind == ActSeek {
			*last = a
			return true
		}
	}
	return false
}

func clampPercent(p int) int { return max(0, min(100, p)) }

func (s *Service) begin(a Action, run func(context.Context) (int, error)) tea.Cmd {
	s.gen.Add(1)
	s.lane.busy = true
	s.lane.seq++
	seq, ctx := s.lane.seq, s.ctx
	return func() tea.Msg {
		v, err := run(ctx)
		return laneMsg{seq: seq, act: a, volume: v, err: err}
	}
}

func (s *Service) onLane(m laneMsg) svc.Out {
	if m.seq != s.lane.seq || !s.lane.busy {
		return svc.Out{}
	}
	s.lane.busy = false
	var evs []event.Event
	name := m.act.Kind.String()
	if m.err != nil {
		s.lane.failed = true
		evs = append(evs, event.ControlFailed{Action: name, Err: m.err, Backend: s.info.Name})
	} else {
		evs = append(evs, event.ControlDone{Action: name, Ref: m.act.Req.Item})
		if m.act.Kind == ActVolume || m.act.Kind == ActSetVolume {
			evs, _ = s.apply(music.Status{Volume: m.volume, Known: music.FieldVolume}, evs)
		}
		f, q := refreshSet(m.act.Kind)
		s.lane.refresh |= f
		s.lane.queue = s.lane.queue || q
	}
	for len(s.lane.pending) > 0 {
		a := s.lane.pending[0]
		s.lane.pending = append(s.lane.pending[:0], s.lane.pending[1:]...)
		if run := s.runner(a); run != nil {
			return svc.Out{Cmd: s.begin(a, run), Events: evs}
		}
		evs = append(evs, event.ControlFailed{Action: a.Kind.String(), Err: backend.ErrUnsupported, Backend: s.info.Name})
	}
	refresh, queue := s.lane.refresh, s.lane.queue
	if s.lane.failed {
		refresh, queue = music.FieldsAll, true
	}
	s.lane.refresh, s.lane.queue, s.lane.failed = 0, false, false
	evs = append(evs, event.LaneChanged{Busy: false})
	return svc.Out{Cmd: s.arm(0, s.planAt(s.clk.Now(), refresh, queue)), Events: evs}
}

func refreshSet(k ActionKind) (music.FieldMask, bool) {
	switch k {
	case ActPlayPause:
		return music.FieldState | music.FieldPosition, false
	case ActNext, ActPrevious, ActPlay:
		return music.FieldsFast, true
	case ActToggleShuffle:
		return music.FieldShuffle, true
	case ActCycleRepeat:
		return music.FieldRepeat, false
	case ActToggleAutoplay:
		return music.FieldAutoplay, false
	case ActSeek:
		return music.FieldPosition, false
	case ActPlayNext, ActPlayLater, ActQueueClear, ActQueueRemove, ActQueueMove, ActQueueRestore, ActQueueDrop, ActUndo, ActRedo:
		return 0, true
	}
	return 0, false
}

func none(err error) (int, error) { return 0, err }

func (s *Service) runner(a Action) func(context.Context) (int, error) {
	f := s.facets
	switch a.Kind {
	case ActPlayPause, ActNext, ActPrevious:
		if f.Player == nil {
			return nil
		}
		p := f.Player
		switch a.Kind {
		case ActNext:
			return func(ctx context.Context) (int, error) { return none(p.Next(ctx)) }
		case ActPrevious:
			return func(ctx context.Context) (int, error) { return none(p.Previous(ctx)) }
		}
		return func(ctx context.Context) (int, error) { return none(p.PlayPause(ctx)) }
	case ActVolume, ActSetVolume:
		if f.Volume == nil {
			return nil
		}
		v := f.Volume
		if a.Kind == ActSetVolume {
			return func(ctx context.Context) (int, error) { return v.SetVolume(ctx, a.Value) }
		}
		return func(ctx context.Context) (int, error) { return v.AdjustVolume(ctx, a.Delta) }
	case ActToggleShuffle, ActCycleRepeat:
		if f.Modes == nil {
			return nil
		}
		md := f.Modes
		if a.Kind == ActCycleRepeat {
			return func(ctx context.Context) (int, error) { return none(md.CycleRepeat(ctx)) }
		}
		return func(ctx context.Context) (int, error) { return none(md.ToggleShuffle(ctx)) }
	case ActToggleAutoplay:
		if f.Autoplay == nil {
			return nil
		}
		ap := f.Autoplay
		return func(ctx context.Context) (int, error) { return none(ap.ToggleAutoplay(ctx)) }
	case ActPlay:
		if f.Starter == nil {
			return nil
		}
		st, req := f.Starter, a.Req
		return func(ctx context.Context) (int, error) { return none(st.Play(ctx, req)) }
	case ActSeek:
		if f.Seeker == nil {
			return nil
		}
		sk, pos := f.Seeker, a.Pos
		return func(ctx context.Context) (int, error) { return none(sk.Seek(ctx, pos)) }
	case ActPlayNext, ActPlayLater, ActQueueClear:
		if f.Enqueuer == nil {
			return nil
		}
		en, refs := f.Enqueuer, append([]music.ItemRef(nil), a.Refs...)
		switch a.Kind {
		case ActPlayNext:
			return func(ctx context.Context) (int, error) { return none(en.PlayNext(ctx, refs)) }
		case ActPlayLater:
			return func(ctx context.Context) (int, error) { return none(en.PlayLater(ctx, refs)) }
		}
		return func(ctx context.Context) (int, error) { return none(en.Clear(ctx)) }
	case ActQueueMove:
		if f.QueueEd == nil {
			return nil
		}
		qe, from, to := f.QueueEd, a.From, a.To
		return func(ctx context.Context) (int, error) { return none(qe.Move(ctx, from, to)) }
	case ActQueueRemove:
		if f.QueueEd == nil {
			return nil
		}
		qe, from, n := f.QueueEd, a.From, max(a.N, 1)
		return func(ctx context.Context) (int, error) {
			for range n {
				if err := qe.Remove(ctx, from); err != nil {
					return 0, err
				}
			}
			return 0, nil
		}
	case ActQueueRestore, ActQueueDrop, ActUndo, ActRedo:
		if f.Queue == nil || f.QueueEd == nil || f.Enqueuer == nil {
			return nil
		}
		ops := []Action{a}
		if a.Kind == ActUndo || a.Kind == ActRedo {
			ops = a.Ops
		}
		return func(ctx context.Context) (int, error) {
			for _, op := range ops {
				if err := runQueueOp(ctx, f, op); err != nil {
					return 0, err
				}
			}
			return 0, nil
		}
	}
	return nil
}
