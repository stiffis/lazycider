package cider

import (
	"context"
	"sync"
	"time"
)

type prio uint8

const (
	prioControl prio = iota
	prioPoll
	prioBulk
	prioCount
)

type slot struct {
	mu      sync.Mutex
	busy    bool
	waiting [prioCount][]chan struct{}
}

func (s *slot) acquire(ctx context.Context, p prio) error {
	s.mu.Lock()
	if !s.busy {
		s.busy = true
		s.mu.Unlock()
		return nil
	}
	ch := make(chan struct{}, 1)
	s.waiting[p] = append(s.waiting[p], ch)
	s.mu.Unlock()
	select {
	case <-ch:
		return nil
	case <-ctx.Done():
	}
	s.mu.Lock()
	if s.drop(p, ch) {
		s.mu.Unlock()
		return ctx.Err()
	}
	s.mu.Unlock()
	s.release()
	return ctx.Err()
}

func (s *slot) drop(p prio, ch chan struct{}) bool {
	q := s.waiting[p]
	for i, w := range q {
		if w == ch {
			copy(q[i:], q[i+1:])
			q[len(q)-1] = nil
			s.waiting[p] = q[:len(q)-1]
			return true
		}
	}
	return false
}

func (s *slot) release() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for p := range s.waiting {
		q := s.waiting[p]
		if len(q) == 0 {
			continue
		}
		ch := q[0]
		copy(q, q[1:])
		q[len(q)-1] = nil
		s.waiting[p] = q[:len(q)-1]
		ch <- struct{}{}
		return
	}
	s.busy = false
}

const (
	defaultSettle   = 150 * time.Millisecond
	defaultRetryGap = 100 * time.Millisecond
	defaultWire     = 8 * time.Second
	shapeAttempts   = 3
)

type transport struct {
	slot      slot
	now       func() time.Time
	sleep     func(ctx context.Context, d time.Duration) error
	settle    time.Duration
	retryGap  time.Duration
	wire      time.Duration
	settleEnd time.Time
}

func newTransport() *transport {
	return &transport{now: time.Now, sleep: sleepCtx, settle: defaultSettle, retryGap: defaultRetryGap, wire: defaultWire}
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (t *transport) waitSettle(ctx context.Context) error {
	if t.settleEnd.IsZero() {
		return nil
	}
	if d := t.settleEnd.Sub(t.now()); d > 0 {
		if err := t.sleep(ctx, d); err != nil {
			return err
		}
	}
	t.settleEnd = time.Time{}
	return nil
}

func (t *transport) settled() {
	if t.settle > 0 {
		t.settleEnd = t.now().Add(t.settle)
	}
}

func (t *transport) hold(ctx context.Context, p prio, fn func(context.Context) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := t.slot.acquire(ctx, p); err != nil {
		return err
	}
	if ctx.Done() == nil {
		defer t.slot.release()
		return fn(ctx)
	}
	done := make(chan error, 1)
	go func() {
		defer t.slot.release()
		done <- fn(ctx)
	}()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}
