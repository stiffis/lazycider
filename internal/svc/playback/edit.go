package playback

import (
	"context"
	"errors"
	"slices"

	"github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/music"
)

var ErrQueueChanged = errors.New("Up Next changed")

const MaxEditOps = 64

func cloneOps(ops []Action) []Action {
	if len(ops) > MaxEditOps {
		ops = ops[:MaxEditOps]
	}
	out := make([]Action, len(ops))
	for i, op := range ops {
		op.Refs = slices.Clone(op.Refs)
		op.Ops = nil
		out[i] = op
	}
	return out
}

func sameRefs(items []music.Track, at int, refs []music.ItemRef) bool {
	if at < 0 || at+len(refs) > len(items) {
		return false
	}
	for i, r := range refs {
		if items[at+i].Ref != r {
			return false
		}
	}
	return true
}

func findRun(q music.Queue, refs []music.ItemRef, next bool) int {
	first := max(q.Current+1, 0)
	last := len(q.Items) - len(refs)
	if next {
		for i := first; i <= last; i++ {
			if sameRefs(q.Items, i, refs) {
				return i
			}
		}
		return -1
	}
	for i := last; i >= first; i-- {
		if sameRefs(q.Items, i, refs) {
			return i
		}
	}
	return -1
}

func runQueueOp(ctx context.Context, f backend.Facets, op Action) error {
	switch op.Kind {
	case ActPlayNext:
		return f.Enqueuer.PlayNext(ctx, op.Refs)
	case ActPlayLater:
		return f.Enqueuer.PlayLater(ctx, op.Refs)
	case ActQueueClear:
		return f.Enqueuer.Clear(ctx)
	}
	if op.Kind == ActQueueRestore {
		if len(op.Refs) == 0 {
			return nil
		}
		q, err := f.Queue.Queue(ctx)
		if err != nil {
			return err
		}
		if op.From < 1 || op.From > len(q.Items) || q.Items[op.From-1].Ref != op.Anchor || op.From <= q.Current {
			return ErrQueueChanged
		}
		if err := f.Enqueuer.PlayLater(ctx, op.Refs); err != nil {
			return err
		}
	}
	q, err := f.Queue.Queue(ctx)
	if err != nil {
		return err
	}
	switch op.Kind {
	case ActQueueRemove:
		if !sameRefs(q.Items, op.From, op.Refs) || op.From <= q.Current {
			return ErrQueueChanged
		}
		for range op.Refs {
			if err := f.QueueEd.Remove(ctx, op.From); err != nil {
				return err
			}
		}
	case ActQueueMove:
		if !sameRefs(q.Items, op.From, op.Refs) || op.To < 0 || op.To >= len(q.Items) {
			return ErrQueueChanged
		}
		return f.QueueEd.Move(ctx, op.From, op.To)
	case ActQueueDrop:
		at := findRun(q, op.Refs, op.Next)
		if at < 0 {
			return ErrQueueChanged
		}
		for range op.Refs {
			if err := f.QueueEd.Remove(ctx, at); err != nil {
				return err
			}
		}
	case ActQueueRestore:
		base := len(q.Items) - len(op.Refs)
		if !sameRefs(q.Items, base, op.Refs) || op.From < 0 || op.From > base {
			return ErrQueueChanged
		}
		for k := range op.Refs {
			if base+k != op.From+k {
				if err := f.QueueEd.Move(ctx, base+k, op.From+k); err != nil {
					return err
				}
			}
		}
	default:
		return backend.ErrUnsupported
	}
	return nil
}
