package pane

import (
	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/intent"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/tui/comp"
	"github.com/stiffis/lazycider/internal/ui/image"
)

type placeKey struct {
	rev  uint64
	w, h int
	env  uint64
}

type thumb struct {
	key   string
	slot  image.Slot
	ready event.ArtReady
	has   bool
	used  uint64
	pk    placeKey
	lines []string
}

type Thumbs struct {
	cap   int
	items []thumb
	tick  uint64
	gen   uint64
}

func (t *Thumbs) Gen() uint64 { return t.gen }

func NewThumbs(n int) *Thumbs { return &Thumbs{cap: max(1, n)} }

func ArtKey(r music.ArtworkRef) string {
	if r.Key != "" {
		return r.Backend + "|" + r.Key
	}
	if r.URL == "" && r.Template == "" {
		return ""
	}
	return r.Backend + "|" + r.URL + "|" + r.Template
}

func (t *Thumbs) find(key string) int {
	for i := range t.items {
		if t.items[i].key == key {
			return i
		}
	}
	return -1
}

func (t *Thumbs) Want(env *comp.Env, refs []music.ArtworkRef, px int) []intent.ArtReq {
	if env.Img == nil {
		return nil
	}
	var reqs []intent.ArtReq
	for _, r := range refs {
		k := ArtKey(r)
		if k == "" {
			continue
		}
		t.tick++
		if i := t.find(k); i >= 0 {
			t.items[i].used = t.tick
			continue
		}
		var slot image.Slot
		if len(t.items) < t.cap {
			slot = env.Img.Acquire()
			t.items = append(t.items, thumb{key: k, slot: slot, used: t.tick})
		} else {
			old := 0
			for i := range t.items {
				if t.items[i].used < t.items[old].used {
					old = i
				}
			}
			slot = t.items[old].slot
			t.items[old] = thumb{key: k, slot: slot, used: t.tick}
		}
		reqs = append(reqs, intent.ArtReq{Token: uint16(slot), Ref: r, Px: px})
		if len(reqs) >= t.cap {
			break
		}
	}
	return reqs
}

func (t *Thumbs) Ready(ev event.ArtReady) bool {
	for i := range t.items {
		it := &t.items[i]
		if uint16(it.slot) != ev.Token || it.key != ArtKey(ev.Ref) {
			continue
		}
		if ev.Err != nil || ev.Img == nil {
			return false
		}
		it.ready, it.has, it.lines = ev, true, nil
		t.gen++
		return true
	}
	return false
}

func (t *Thumbs) Lines(env *comp.Env, r music.ArtworkRef, w, h int) []string {
	if env.Img == nil || w <= 0 || h <= 0 {
		return nil
	}
	i := t.find(ArtKey(r))
	if i < 0 || !t.items[i].has {
		return nil
	}
	it := &t.items[i]
	p := env.Img.Place(it.slot, it.ready.Img, w, h, env.Clock.Now())
	if len(p.Lines) == 0 {
		return nil
	}
	k := placeKey{p.Rev, w, h, env.Rev}
	if it.lines != nil && it.pk == k {
		return it.lines
	}
	out := make([]string, h)
	blank := Blank(w)
	for j := range out {
		out[j] = blank
		if j < len(p.Lines) {
			out[j] = string(image.AppendFrame(nil, p.Lines[j]))
		}
	}
	it.pk, it.lines = k, out
	t.gen++
	return out
}

func (t *Thumbs) Slots() []image.Slot {
	out := make([]image.Slot, 0, len(t.items))
	for _, it := range t.items {
		out = append(out, it.slot)
	}
	return out
}

func (t *Thumbs) Release(env *comp.Env) {
	if env.Img != nil {
		for _, it := range t.items {
			env.Img.Release(it.slot)
		}
	}
	t.items = t.items[:0]
}

func Want(reqs []intent.ArtReq) comp.Effect {
	if len(reqs) == 0 {
		return comp.Effect{}
	}
	return comp.Effect{Intent: intent.WantArt{Reqs: reqs}}
}
