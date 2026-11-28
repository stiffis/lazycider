package request

import (
	"context"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/stiffis/lazycider/internal/svc"
)

type Key uint8

const MaxKeys = 32

type Result struct {
	Owner svc.ID
	Key   Key
	Gen   uint64
	Msg   any
}

func (r Result) To() svc.ID { return r.Owner }

type slot struct {
	gen      uint64
	cancel   context.CancelFunc
	inFlight bool
}

type Tracker struct {
	owner  svc.ID
	parent context.Context
	slots  [MaxKeys]slot
}

func NewTracker(owner svc.ID, parent context.Context) *Tracker {
	if parent == nil {
		parent = context.Background()
	}
	return &Tracker{owner: owner, parent: parent}
}

func (t *Tracker) Start(k Key, fn func(ctx context.Context) any) tea.Cmd {
	if int(k) >= MaxKeys || fn == nil {
		return nil
	}
	s := &t.slots[k]
	if s.cancel != nil {
		s.cancel()
	}
	s.gen++
	ctx, cancel := context.WithCancel(t.parent)
	s.cancel, s.inFlight = cancel, true
	owner, gen := t.owner, s.gen
	return func() tea.Msg {
		defer cancel()
		return Result{Owner: owner, Key: k, Gen: gen, Msg: fn(ctx)}
	}
}

func (t *Tracker) invalidate(k Key) {
	s := &t.slots[k]
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
	s.gen++
	s.inFlight = false
}

func (t *Tracker) Invalidate(keys ...Key) {
	for _, k := range keys {
		if int(k) < MaxKeys {
			t.invalidate(k)
		}
	}
}

func (t *Tracker) InvalidateAll() {
	for k := range t.slots {
		t.invalidate(Key(k))
	}
}

func (t *Tracker) Accept(r Result) bool {
	if r.Owner != t.owner || int(r.Key) >= MaxKeys {
		return false
	}
	s := &t.slots[r.Key]
	if r.Gen != s.gen || !s.inFlight {
		return false
	}
	s.inFlight = false
	s.cancel = nil
	return true
}

func (t *Tracker) InFlight(k Key) bool { return int(k) < MaxKeys && t.slots[k].inFlight }
