package playback

import (
	"errors"
	"strings"
	"testing"

	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/svc"
)

func ids(t *testing.T, r *rig) string {
	t.Helper()
	q, err := r.be.Queue(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	out := make([]string, len(q.Items))
	for i, it := range q.Items {
		out[i] = it.Ref.ID
	}
	return strings.Join(out, " ")
}

func refs(names ...string) []music.ItemRef {
	out := make([]music.ItemRef, len(names))
	for i, n := range names {
		out[i] = song(n).Ref
	}
	return out
}

func editRig(t *testing.T, cap int, names ...string) *rig {
	t.Helper()
	r := newRig(t, V1())
	r.s = New(r.be, Options{Profile: V1(), Clock: r.clk, LaneCap: cap})
	items := make([]music.Track, len(names))
	for i, n := range names {
		items[i] = song(n)
	}
	r.be.Control().SetQueue(items, 0)
	return r
}

func (r *rig) drain(out svc.Out) []event.Event {
	var evs []event.Event
	evs = append(evs, out.Events...)
	for out.Cmd != nil {
		m := r.plain(out.Cmd)
		if _, ok := m.(laneMsg); !ok {
			break
		}
		out = r.s.Handle(m)
		evs = append(evs, out.Events...)
	}
	return evs
}

func failure(evs []event.Event) error {
	for _, e := range evs {
		if f, ok := e.(event.ControlFailed); ok {
			return f.Err
		}
	}
	return nil
}

func TestCountedRemovalTakesOneLaneSlot(t *testing.T) {
	names := []string{"c"}
	for i := range 30 {
		names = append(names, string(rune('A'+i%26))+string(rune('a'+i/26)))
	}
	r := editRig(t, 2, names...)
	evs := r.drain(r.s.Do(Action{Kind: ActQueueRemove, From: 1, N: 20}))
	if err := failure(evs); err != nil {
		t.Fatalf("20 removals failed: %v", err)
	}
	if got := strings.Count(ids(t, r), " ") + 1; got != 11 {
		t.Fatalf("queue has %d items after removing 20 of 31", got)
	}
}

func TestUndoRestoresRemovedItemsWhereTheyWere(t *testing.T) {
	r := editRig(t, 16, "c", "a", "b", "x", "y", "z")
	r.drain(r.s.Do(Action{Kind: ActQueueRemove, From: 2, N: 2}))
	if got := ids(t, r); got != "c a y z" {
		t.Fatalf("after removal %q", got)
	}
	evs := r.drain(r.s.Do(Action{Kind: ActUndo, Ops: []Action{{Kind: ActQueueRestore, From: 2, Anchor: song("a").Ref, Refs: refs("b", "x")}}}))
	if err := failure(evs); err != nil {
		t.Fatal(err)
	}
	if got := ids(t, r); got != "c a b x y z" {
		t.Fatalf("after undo %q", got)
	}
	r.drain(r.s.Do(Action{Kind: ActRedo, Ops: []Action{{Kind: ActQueueRemove, From: 2, Refs: refs("b", "x")}}}))
	if got := ids(t, r); got != "c a y z" {
		t.Fatalf("after redo %q", got)
	}
}

func TestUndoDropsWhatWasEnqueuedAndMovesBack(t *testing.T) {
	r := editRig(t, 16, "c", "a", "b")
	r.drain(r.s.Do(Action{Kind: ActPlayNext, Refs: refs("a", "b")}))
	r.drain(r.s.Do(Action{Kind: ActPlayLater, Refs: refs("a")}))
	if got := ids(t, r); got != "c a b a b a" {
		t.Fatalf("after enqueue %q", got)
	}
	r.drain(r.s.Do(Action{Kind: ActUndo, Ops: []Action{{Kind: ActQueueDrop, Refs: refs("a")}}}))
	r.drain(r.s.Do(Action{Kind: ActUndo, Ops: []Action{{Kind: ActQueueDrop, Next: true, Refs: refs("a", "b")}}}))
	if got := ids(t, r); got != "c a b" {
		t.Fatalf("after undo %q", got)
	}
	r.drain(r.s.Do(Action{Kind: ActUndo, Ops: []Action{{Kind: ActQueueMove, From: 2, To: 1, Refs: refs("b")}}}))
	if got := ids(t, r); got != "c b a" {
		t.Fatalf("after move %q", got)
	}
}

func TestUndoRefusesAQueueThatChanged(t *testing.T) {
	r := editRig(t, 16, "c", "a", "b")
	for _, op := range []Action{
		{Kind: ActQueueRemove, From: 1, Refs: refs("b")},
		{Kind: ActQueueRemove, From: 0, Refs: refs("c")},
		{Kind: ActQueueMove, From: 1, To: 2, Refs: refs("b")},
		{Kind: ActQueueMove, From: 1, To: 9, Refs: refs("a")},
		{Kind: ActQueueDrop, Refs: refs("x")},
		{Kind: ActQueueDrop, Refs: refs("c")},
		{Kind: ActQueueRestore, From: 2, Anchor: song("b").Ref, Refs: refs("x")},
		{Kind: ActQueueRestore, From: 1, Anchor: song("x").Ref, Refs: refs("x")},
		{Kind: ActQueueRestore, From: 0, Refs: refs("x")},
		{Kind: ActQueueRestore, From: 9, Anchor: song("b").Ref, Refs: refs("x")},
	} {
		evs := r.drain(r.s.Do(Action{Kind: ActUndo, Ops: []Action{op}}))
		if err := failure(evs); !errors.Is(err, ErrQueueChanged) {
			t.Errorf("%+v: error %v", op, err)
		}
		if got := ids(t, r); got != "c a b" {
			t.Fatalf("%+v changed the queue to %q", op, got)
		}
	}
}

func TestUndoBatchIsCappedAndCopied(t *testing.T) {
	r := editRig(t, 16, "c", "a")
	ops := make([]Action, MaxEditOps+10)
	for i := range ops {
		ops[i] = Action{Kind: ActPlayLater, Refs: refs("a")}
	}
	out := r.s.Do(Action{Kind: ActRedo, Ops: ops})
	ops[0].Refs[0] = song("evil").Ref
	r.drain(out)
	if got := strings.Count(ids(t, r), "a"); got != MaxEditOps+1 {
		t.Fatalf("queue holds %d copies of a, want %d", got, MaxEditOps+1)
	}
}
