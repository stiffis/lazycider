package playback

import (
	"context"
	"slices"
	"sync/atomic"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/clock"
	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/svc"
)

type Visibility struct {
	Queue     bool
	Lyrics    bool
	TermFocus bool
}

type ActionKind uint8

const (
	ActPlayPause ActionKind = iota
	ActNext
	ActPrevious
	ActVolume
	ActSetVolume
	ActToggleShuffle
	ActCycleRepeat
	ActToggleAutoplay
	ActPlay
	ActSeek
	ActPlayNext
	ActPlayLater
	ActQueueClear
	ActQueueRemove
	ActQueueMove
	ActQueueRestore
	ActQueueDrop
	ActUndo
	ActRedo
)

func (k ActionKind) String() string {
	switch k {
	case ActPlayPause:
		return "playpause"
	case ActNext:
		return "next"
	case ActPrevious:
		return "previous"
	case ActVolume, ActSetVolume:
		return "volume"
	case ActToggleShuffle:
		return "shuffle"
	case ActCycleRepeat:
		return "repeat"
	case ActToggleAutoplay:
		return "autoplay"
	case ActPlay:
		return "play"
	case ActSeek:
		return "seek"
	case ActPlayNext:
		return "playnext"
	case ActPlayLater:
		return "playlater"
	case ActQueueClear:
		return "clear"
	case ActQueueRemove:
		return "remove"
	case ActQueueMove:
		return "move"
	case ActQueueRestore:
		return "restore"
	case ActQueueDrop:
		return "drop"
	case ActUndo:
		return "undo"
	case ActRedo:
		return "redo"
	}
	return "unknown"
}

type Action struct {
	Kind   ActionKind
	Delta  int
	Value  int
	Req    music.PlayRequest
	Refs   []music.ItemRef
	Anchor music.ItemRef
	From   int
	To     int
	N      int
	Next   bool
	Pos    time.Duration
	Ops    []Action
}

type Options struct {
	Profile Profile
	Clock   clock.Clock
	Rand    func() float64
	LaneCap int
	Infer   bool
}

type Service struct {
	opts   Options
	prof   Profile
	clk    clock.Clock
	facets backend.Facets
	info   backend.Info
	ctx    context.Context
	cancel context.CancelFunc
	gen    atomic.Uint64

	status     music.Status
	queue      music.Queue
	queueKnown bool
	queueErr   bool
	queueRev   uint64
	queueStale bool
	health     event.Health
	vis        Visibility

	lastQueue time.Time
	lastSlow  time.Time
	lastInput time.Time
	quiet     int
	step      int
	started   bool
	armed     plan
	armedIn   time.Duration

	lane lane
	w    watcher
}

func New(b backend.Backend, o Options) *Service {
	if o.Clock == nil {
		o.Clock = clock.Real{}
	}
	if o.Profile.Name == "" {
		o.Profile = Normal()
	}
	o.Profile = o.Profile.Clamped()
	s := &Service{opts: o, prof: o.Profile, clk: o.Clock, vis: Visibility{Queue: true, TermFocus: true}}
	s.bind(b)
	return s
}

func (s *Service) bind(b backend.Backend) {
	if s.cancel != nil {
		s.cancel()
	}
	s.ctx, s.cancel = context.WithCancel(context.Background())
	s.facets, s.info = backend.Facets{}, backend.Info{}
	if b != nil {
		s.facets, s.info = b.Facets(), b.Info()
	}
}

func (s *Service) ID() svc.ID { return svc.Playback }

func (s *Service) Start() svc.Out {
	s.started = true
	out := s.Refresh()
	if w := s.watchCmd(); w != nil {
		out.Cmd = tea.Batch(out.Cmd, w)
	}
	return out
}

func (s *Service) Handle(m svc.Addressed) svc.Out {
	switch m := m.(type) {
	case cycleMsg:
		return s.onCycle(m)
	case laneMsg:
		return s.onLane(m)
	case watchMsg:
		return s.onWatch(m)
	}
	return svc.Out{}
}

func (s *Service) OnEvent(e event.Event) svc.Out {
	if e, ok := e.(event.BackendSwapped); ok {
		return s.swap(e.B)
	}
	return svc.Out{}
}

func (s *Service) Stop() {
	s.gen.Add(1)
	s.lane = lane{seq: s.lane.seq + 1}
	s.w = watcher{seq: s.w.seq + 1}
	s.started = false
	if s.cancel != nil {
		s.cancel()
	}
}

func (s *Service) Do(a Action) svc.Out {
	s.quiet = 0
	a.Refs = slices.Clone(a.Refs)
	a.Ops = cloneOps(a.Ops)
	return s.enqueue(a)
}

func (s *Service) SetVisibility(v Visibility) svc.Out {
	prev := s.vis
	s.vis = v
	s.quiet = 0
	if !s.started || s.lane.busy {
		if v.Queue && !prev.Queue {
			s.queueStale = true
		}
		return svc.Out{}
	}
	if v.TermFocus && !prev.TermFocus && s.resetBackoff() {
		return svc.Out{Cmd: s.arm(0, s.probe())}
	}
	if v.Queue && !prev.Queue && !s.disconnected() {
		if s.queueStale || !s.queueKnown || s.clk.Now().Sub(s.lastQueue) >= s.prof.QueueVisible {
			return svc.Out{Cmd: s.arm(0, plan{queue: true})}
		}
	}
	return svc.Out{}
}

func (s *Service) SetProfile(p Profile) svc.Out {
	s.gen.Add(1)
	s.prof = p.Clamped()
	s.quiet = 0
	if !s.started || s.lane.busy {
		return svc.Out{}
	}
	return svc.Out{Cmd: s.armNext(s.clk.Now())}
}

func (s *Service) NoteInput() {
	s.lastInput = s.clk.Now()
	s.quiet = 0
	s.resetBackoff()
}

func (s *Service) Refresh() svc.Out {
	s.quiet = 0
	if s.disconnected() {
		s.step = min(s.step, 1)
	}
	if s.lane.busy {
		s.lane.refresh |= music.FieldsAll
		s.lane.queue = true
		return svc.Out{}
	}
	return svc.Out{Cmd: s.arm(0, plan{req: backend.StatusRequest{Want: music.FieldsAll}, queue: s.vis.Queue})}
}

func (s *Service) Status() music.Status { return s.status }

func (s *Service) Queue() music.Queue { return s.queue }

func (s *Service) Health() event.Health { return s.health }

func (s *Service) Pending() int {
	n := len(s.lane.pending)
	if s.lane.busy {
		n++
	}
	return n
}

func (s *Service) swap(b backend.Backend) svc.Out {
	wasStarted := s.started
	s.Stop()
	s.bind(b)
	s.status, s.queue, s.queueKnown, s.queueErr, s.queueStale = music.Status{}, music.Queue{}, false, false, false
	s.health = event.Health{}
	s.quiet, s.step = 0, 0
	if !wasStarted {
		return svc.Out{}
	}
	return s.Start()
}

var _ svc.Service = (*Service)(nil)
