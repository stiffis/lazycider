package image

import (
	"strings"
	"time"

	"github.com/stiffis/lazycider/internal/artwork"
	"github.com/stiffis/lazycider/internal/term/kitty"
)

const (
	IDBase     uint32 = kitty.IDBase
	IDLimit    uint32 = kitty.IDLimit
	transferMS        = 250 * time.Millisecond
)

type placeKey struct {
	id   uint64
	w, h int
}

type slotState struct {
	id       uint32
	key      placeKey
	img      *artwork.Image
	place    Placement
	ok       bool
	transfer bool
	rev      uint64
}

type renderer struct {
	mode   Mode
	caps   Caps
	next   Slot
	slots  map[Slot]*slotState
	issued map[uint32]bool
	sent   bool
}

func Sent(r Renderer) bool {
	k, ok := r.(*renderer)
	return ok && k.sent
}

func newRenderer(m Mode, c Caps) Renderer {
	if m == ModeAuto {
		m = ModeBlocks
		if c.Kitty {
			m = ModeKitty
		}
	}
	if c.MaxCells <= 0 {
		c.MaxCells = defaultMaxCells
	}
	return &renderer{mode: m, caps: c, slots: map[Slot]*slotState{}, issued: map[uint32]bool{}}
}

func (r *renderer) Acquire() Slot {
	for {
		r.next++
		if r.next == 0 || uint32(r.next) >= IDLimit-IDBase {
			r.next = 1
		}
		if _, used := r.slots[r.next]; !used {
			break
		}
	}
	st := &slotState{id: IDBase + uint32(r.next)}
	r.slots[r.next] = st
	if r.mode == ModeKitty {
		r.issued[st.id] = true
	}
	return r.next
}

func (r *renderer) Release(s Slot) { delete(r.slots, s) }

func (r *renderer) Issued(id uint32) bool { return r.issued[id] }

func frames(s string, w int) []Frame {
	if s == "" {
		return nil
	}
	parts := strings.Split(s, "\n")
	out := make([]Frame, len(parts))
	for i, p := range parts {
		out[i] = Frame{s: p, w: w}
	}
	return out
}

func (r *renderer) Place(s Slot, img *artwork.Image, w, h int, now time.Time) Placement {
	st := r.slots[s]
	if st == nil || w < 1 || h < 1 || img == nil || img.Display() == nil || r.mode == ModeOff {
		if st != nil {
			st.ok, st.transfer, st.img = false, false, nil
		}
		return Placement{W: w, H: h}
	}
	key := placeKey{img.ID, w, h}
	if st.ok && st.key == key {
		return st.place
	}
	st.key, st.img, st.ok = key, img, true
	st.rev++
	p := Placement{W: w, H: h, Rev: st.rev}
	if r.mode == ModeKitty && w <= r.caps.MaxCells && h <= r.caps.MaxCells {
		p.Lines = frames(kitty.Inline(img.Display().PNG, int(st.id), w, h, true), w)
		p.TransferUntil = now.Add(transferMS)
		st.transfer = len(p.Lines) > 0
		r.sent = r.sent || st.transfer
	} else {
		p.Lines = frames(img.Display().Blocks(w, h), w)
		st.transfer = false
	}
	st.place = p
	return p
}

func (r *renderer) Settle(s Slot, now time.Time) bool {
	st := r.slots[s]
	if st == nil || !st.transfer || now.Before(st.place.TransferUntil) {
		return false
	}
	st.transfer = false
	st.rev++
	st.place = Placement{
		Lines: frames(kitty.Inline(st.img.Display().PNG, int(st.id), st.key.w, st.key.h, false), st.key.w),
		W:     st.key.w,
		H:     st.key.h,
		Rev:   st.rev,
	}
	return true
}

func (r *renderer) Clear() string {
	if r.mode != ModeKitty || len(r.issued) == 0 {
		return ""
	}
	var b strings.Builder
	for id := IDBase; id < IDLimit; id++ {
		if r.issued[id] {
			b.WriteString(kitty.Delete(int(id)))
		}
	}
	return b.String()
}
