package cover

import (
	"time"

	"github.com/stiffis/lazycider/internal/artwork"
	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/intent"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/tui/comp"
	"github.com/stiffis/lazycider/internal/ui/image"
	"github.com/stiffis/lazycider/internal/ui/text"
)

const cellPx = 20

type Model struct {
	rev    uint64
	slot   image.Slot
	held   bool
	track  music.Track
	has    bool
	img    *artwork.Image
	place  image.Placement
	w, h   int
	asked  music.ArtworkRef
	askedW int
}

func New(env *comp.Env) *Model { return &Model{rev: 1} }

func (m *Model) Rev() uint64 { return m.rev }

func (m *Model) Kinds() []event.Kind {
	return []event.Kind{event.KindTrackChanged, event.KindPlaybackChanged, event.KindArtReady}
}

func (m *Model) Slots() []image.Slot {
	if !m.held {
		return nil
	}
	return []image.Slot{m.slot}
}

func (m *Model) acquire(env *comp.Env) bool {
	if env.Img == nil {
		return false
	}
	if !m.held {
		m.slot, m.held = env.Img.Acquire(), true
	}
	return true
}

func (m *Model) Handle(env *comp.Env, ev event.Event) comp.Effect {
	switch e := ev.(type) {
	case event.TrackChanged:
		return m.setTrack(env, e.Track, !e.To.IsZero())
	case event.PlaybackChanged:
		if e.Changed&music.FieldTrack != 0 || e.Status.HasTrack != m.has {
			return m.setTrack(env, e.Status.Track, e.Status.HasTrack)
		}
	case event.ArtReady:
		if !m.held || e.Token != uint16(m.slot) || e.Ref != m.track.Art || e.Err != nil || e.Img == nil {
			return comp.Effect{}
		}
		m.img = e.Img
		m.place = image.Placement{}
		m.layout(env)
	}
	return comp.Effect{}
}

func (m *Model) setTrack(env *comp.Env, t music.Track, has bool) comp.Effect {
	if has == m.has && t.Ref == m.track.Ref && t.Art == m.track.Art {
		return comp.Effect{}
	}
	m.track, m.has = t, has
	if m.img != nil || m.place.Lines != nil {
		m.img, m.place = nil, image.Placement{}
		if m.held && env.Img != nil {
			env.Img.Place(m.slot, nil, 0, 0, env.Clock.Now())
		}
	}
	m.rev++
	return m.want(env)
}

func (m *Model) want(env *comp.Env) comp.Effect {
	if !m.has || m.track.Art == (music.ArtworkRef{}) || m.w <= 0 || m.h <= 0 || !m.acquire(env) {
		return comp.Effect{}
	}
	if m.asked == m.track.Art && m.askedW >= m.w {
		return comp.Effect{}
	}
	m.asked, m.askedW = m.track.Art, m.w
	return comp.Effect{Intent: intent.WantArt{Reqs: []intent.ArtReq{{Token: uint16(m.slot), Ref: m.track.Art, Px: m.w * cellPx}}}}
}

func size(box comp.Box) (int, int) {
	w := min(box.W, 2*box.H)
	return w, min(box.H, (w+1)/2)
}

func (m *Model) Resize(env *comp.Env, box comp.Box) {
	w, h := size(box)
	if w == m.w && h == m.h {
		return
	}
	m.w, m.h = w, h
	m.layout(env)
}

func (m *Model) Want(env *comp.Env) comp.Effect { return m.want(env) }

func (m *Model) layout(env *comp.Env) {
	if m.img == nil || !m.held || m.w <= 0 || m.h <= 0 {
		return
	}
	p := env.Img.Place(m.slot, m.img, m.w, m.h, env.Clock.Now())
	if p.Rev != m.place.Rev || len(p.Lines) != len(m.place.Lines) {
		m.place = p
		m.rev++
	}
}

func (m *Model) Deadline() (time.Time, bool) {
	if m.place.TransferUntil.IsZero() {
		return time.Time{}, false
	}
	return m.place.TransferUntil, true
}

func (m *Model) Tick(env *comp.Env, now time.Time) {
	if !m.held || env.Img == nil {
		m.place.TransferUntil = time.Time{}
		return
	}
	if env.Img.Settle(m.slot, now) {
		m.place = env.Img.Place(m.slot, m.img, m.w, m.h, now)
		m.rev++
		return
	}
	if !now.Before(m.place.TransferUntil) {
		m.place.TransferUntil = time.Time{}
	}
}

func (m *Model) View(env *comp.Env, box comp.Box) []string {
	if box.H <= 0 {
		return nil
	}
	out := make([]string, box.H)
	pad := text.Pad("", box.W)
	for i := range out {
		out[i] = pad
	}
	lines := m.place.Lines
	if len(lines) == 0 || m.place.W > box.W || len(lines) > box.H {
		return out
	}
	left := (box.W - m.place.W) / 2
	top := (box.H - len(lines)) / 2
	right := box.W - m.place.W - left
	for i, f := range lines {
		b := make([]byte, 0, left+right+len(pad))
		b = append(b, pad[:left]...)
		b = image.AppendFrame(b, f)
		b = append(b, pad[:right]...)
		out[top+i] = string(b)
	}
	return out
}

var (
	_ comp.Subscriber = (*Model)(nil)
	_ comp.Ticker     = (*Model)(nil)
	_ comp.Imager     = (*Model)(nil)
	_ comp.Resizer    = (*Model)(nil)
)
