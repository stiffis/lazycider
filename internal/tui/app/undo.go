package app

import (
	"slices"
	"strconv"

	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/i18n"
	"github.com/stiffis/lazycider/internal/intent"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/svc/playback"
)

type edit struct {
	queue []playback.Action
	pins  []intent.Pin
	marks []markEdit
}

type change struct {
	seq      uint64
	fwd, inv edit
}

type flight struct {
	redo bool
	seqs []uint64
}

type Undo struct {
	steps    int
	seq      uint64
	past     []change
	future   []change
	inflight []flight
}

func newUndo(steps int) *Undo { return &Undo{steps: steps} }

func (u *Undo) Len() int { return len(u.past) }

func (u *Undo) record(fwd, inv edit) {
	u.seq++
	u.past = append(u.past, change{seq: u.seq, fwd: fwd, inv: inv})
	if over := len(u.past) - u.steps; over > 0 {
		u.past = slices.Delete(u.past, 0, over)
	}
	u.future = u.future[:0]
}

func (u *Undo) take(redo bool, n int) []change {
	from := &u.past
	to := &u.future
	if redo {
		from, to = to, from
	}
	n = min(n, len(*from))
	moved := make([]change, 0, n)
	for range n {
		c := (*from)[len(*from)-1]
		*from = (*from)[:len(*from)-1]
		*to = append(*to, c)
		moved = append(moved, c)
	}
	return moved
}

func (u *Undo) restore(f flight) {
	from, to := &u.future, &u.past
	if f.redo {
		from, to = to, from
	}
	for i := len(f.seqs) - 1; i >= 0; i-- {
		at := slices.IndexFunc(*from, func(c change) bool { return c.seq == f.seqs[i] })
		if at < 0 {
			continue
		}
		c := (*from)[at]
		*from = slices.Delete(*from, at, at+1)
		*to = append(*to, c)
	}
}

func refsAt(items []music.Track, at, n int) []music.ItemRef {
	if at < 0 || n <= 0 || at+n > len(items) {
		return nil
	}
	out := make([]music.ItemRef, n)
	for i := range out {
		out[i] = items[at+i].Ref
	}
	return out
}

func (a *App) recordQueue(in intent.Intent) {
	q := a.play.Queue()
	var fwd, inv playback.Action
	switch in := in.(type) {
	case intent.Enqueue:
		if len(in.Refs) == 0 {
			return
		}
		kind := playback.ActPlayLater
		if in.Next {
			kind = playback.ActPlayNext
		}
		fwd = playback.Action{Kind: kind, Refs: in.Refs}
		inv = playback.Action{Kind: playback.ActQueueDrop, Next: in.Next, Refs: in.Refs}
	case intent.QueueEdit:
		switch in.Op {
		case intent.OpQueueRemove:
			refs := refsAt(q.Items, in.From, min(max(in.N, 1), len(q.Items)-in.From))
			if refs == nil {
				return
			}
			fwd = playback.Action{Kind: playback.ActQueueRemove, From: in.From, Refs: refs}
			if in.From < 1 {
				return
			}
			inv = playback.Action{Kind: playback.ActQueueRestore, From: in.From, Anchor: q.Items[in.From-1].Ref, Refs: refs}
		case intent.OpQueueMove:
			refs := refsAt(q.Items, in.From, 1)
			if refs == nil {
				return
			}
			fwd = playback.Action{Kind: playback.ActQueueMove, From: in.From, To: in.To, Refs: refs}
			inv = playback.Action{Kind: playback.ActQueueMove, From: in.To, To: in.From, Refs: refs}
		case intent.OpQueueClear:
			refs := refsAt(q.Items, q.Current+1, len(q.Items)-q.Current-1)
			if refs == nil {
				return
			}
			fwd = playback.Action{Kind: playback.ActQueueClear}
			inv = playback.Action{Kind: playback.ActPlayLater, Refs: refs}
		default:
			return
		}
	default:
		return
	}
	a.undo.record(edit{queue: []playback.Action{fwd}}, edit{queue: []playback.Action{inv}})
}

func (a *App) pin(in intent.Pin) {
	old, was := a.lib.PinMark(in.Ref)
	holder, held := a.lib.Marked(in.Mark)
	out := a.lib.Pin(in.Ref, in.Mark, in.On)
	if len(out.Events) == 0 {
		return
	}
	var back []intent.Pin
	switch {
	case !in.On:
		back = []intent.Pin{{Ref: in.Ref, Mark: old, On: true}}
	case was:
		back = []intent.Pin{{Ref: in.Ref, On: false}, {Ref: in.Ref, Mark: old, On: true}}
	default:
		back = []intent.Pin{{Ref: in.Ref, On: false}}
	}
	if held && holder != in.Ref {
		back = append(back, intent.Pin{Ref: holder, Mark: in.Mark, On: true})
	}
	a.undo.record(edit{pins: []intent.Pin{in}}, edit{pins: back})
	a.pump(out)
}

func (a *App) undoRedo(redo bool, n int) {
	moved := a.undo.take(redo, max(n, 1))
	if len(moved) == 0 {
		k := i18n.InputMsgOldestChange
		if redo {
			k = i18n.InputMsgNewestChange
		}
		a.notice(event.SevInfo, k)
		return
	}
	var ops []playback.Action
	seqs := make([]uint64, 0, len(moved))
	for _, c := range moved {
		e := c.inv
		if redo {
			e = c.fwd
		}
		for _, p := range e.pins {
			a.pump(a.lib.Pin(p.Ref, p.Mark, p.On))
		}
		for _, m := range e.marks {
			a.ist().marks.apply(m)
		}
		if len(e.queue) > 0 {
			ops = append(ops, e.queue...)
			seqs = append(seqs, c.seq)
		}
	}
	k := i18n.InputMsgUndone
	if redo {
		k = i18n.InputMsgRedone
	}
	a.notice(event.SevInfo, k, strconv.Itoa(len(moved)))
	if len(ops) == 0 {
		return
	}
	kind := playback.ActUndo
	if redo {
		kind = playback.ActRedo
	}
	a.undo.inflight = append(a.undo.inflight, flight{redo: redo, seqs: seqs})
	a.pump(a.play.Do(playback.Action{Kind: kind, Ops: ops}))
}

func (a *App) settleUndo(action string, failed bool) {
	if action != playback.ActUndo.String() && action != playback.ActRedo.String() {
		return
	}
	u := a.undo
	if len(u.inflight) == 0 {
		return
	}
	f := u.inflight[0]
	u.inflight = slices.Delete(u.inflight, 0, 1)
	if failed {
		u.restore(f)
	}
}
