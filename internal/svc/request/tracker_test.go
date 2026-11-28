package request

import (
	"context"
	"testing"

	"github.com/stiffis/lazycider/internal/svc"
)

type pending struct {
	release chan struct{}
	done    chan Result
}

func start(t *testing.T, tr *Tracker, k Key) pending {
	t.Helper()
	p := pending{release: make(chan struct{}), done: make(chan Result, 1)}
	cmd := tr.Start(k, func(ctx context.Context) any {
		<-p.release
		return ctx.Err()
	})
	if cmd == nil {
		t.Fatal("nil cmd")
	}
	go func() { p.done <- cmd().(Result) }()
	return p
}

func (p pending) finish() Result {
	close(p.release)
	return <-p.done
}

func TestInvariantS1_StaleResultIsRejected(t *testing.T) {
	tr := NewTracker(svc.Library, context.Background())
	first := start(t, tr, 1)
	second := start(t, tr, 1)
	old := first.finish()
	if old.Msg != context.Canceled {
		t.Fatalf("previous context must be cancelled on restart, got %v", old.Msg)
	}
	if tr.Accept(old) {
		t.Fatal("stale generation accepted")
	}
	if !tr.InFlight(1) {
		t.Fatal("a rejected stale result must not clear the in-flight flag")
	}
	cur := second.finish()
	if cur.Msg != nil || !tr.Accept(cur) || cur.To() != svc.Library {
		t.Fatalf("current result refused: %+v", cur)
	}
	if tr.InFlight(1) || tr.Accept(cur) {
		t.Fatal("a result is accepted once and clears the flag")
	}
}

func TestInvariantS2_InvalidateCancelsAndDropsInFlight(t *testing.T) {
	tr := NewTracker(svc.Catalog, context.Background())
	a := start(t, tr, 2)
	b := start(t, tr, 3)
	tr.Invalidate(2)
	ra := a.finish()
	if ra.Msg != context.Canceled || tr.Accept(ra) || tr.InFlight(2) {
		t.Fatalf("invalidated key: %+v", ra)
	}
	tr.InvalidateAll()
	rb := b.finish()
	if rb.Msg != context.Canceled || tr.Accept(rb) {
		t.Fatal("InvalidateAll must cancel and reject every key")
	}
}

func TestKeysAreIndependentAndOwnerChecked(t *testing.T) {
	tr := NewTracker(svc.Art, context.Background())
	b := start(t, tr, 5)
	a := start(t, tr, 4)
	ra, rb := a.finish(), b.finish()
	if rb.Msg != nil {
		t.Fatal("starting key 4 cancelled key 5")
	}
	foreign := ra
	foreign.Owner = svc.Library
	if tr.Accept(foreign) {
		t.Fatal("foreign owner accepted")
	}
	if !tr.Accept(ra) || !tr.Accept(rb) {
		t.Fatal("independent keys must both be accepted")
	}
	if tr.Start(MaxKeys, func(context.Context) any { return nil }) != nil || tr.InFlight(MaxKeys) {
		t.Fatal("out-of-range key must be refused")
	}
}

func TestParentCancelReachesRequests(t *testing.T) {
	parent, cancel := context.WithCancel(context.Background())
	tr := NewTracker(svc.Lyrics, parent)
	a := start(t, tr, 0)
	cancel()
	if r := a.finish(); r.Msg != context.Canceled {
		t.Fatalf("parent cancel must reach the request context, got %v", r.Msg)
	}
}
