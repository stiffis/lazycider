package cover

import (
	"bytes"
	"encoding/base64"
	goimage "image"
	"image/color"
	"image/png"
	"strings"
	"testing"
	"time"

	"github.com/stiffis/lazycider/internal/artwork"
	"github.com/stiffis/lazycider/internal/clock"
	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/intent"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/tui/comp"
	"github.com/stiffis/lazycider/internal/tui/comp/comptest"
	"github.com/stiffis/lazycider/internal/ui/image"
)

func testImage(t testing.TB) *artwork.Image {
	t.Helper()
	img := goimage.NewRGBA(goimage.Rect(0, 0, 8, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			img.Set(x, y, color.RGBA{uint8(x * 30), uint8(y * 30), 90, 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return artwork.FromDisplay(7, &artwork.Display{Image: img, PNG: base64.StdEncoding.EncodeToString(buf.Bytes())})
}

var art = music.ArtworkRef{URL: "https://is1.example/a.jpg"}

func track() event.TrackChanged {
	ref := music.ItemRef{Kind: music.KindSong, ID: "1"}
	return event.TrackChanged{To: ref, Track: music.Track{Ref: ref, Title: "x", Art: art}}
}

func blocksEnv() *comp.Env {
	env := comptest.Env()
	env.Img = image.NewRenderer(image.ModeBlocks, image.Caps{})
	return env
}

func ready(m *Model, img *artwork.Image) event.ArtReady {
	return event.ArtReady{Token: uint16(m.slot), Ref: art, Img: img}
}

func TestCoverComptest(t *testing.T) {
	img := testImage(t)
	var m *Model
	comptest.Run(t, comptest.Spec{
		New: func(env *comp.Env) comp.Component {
			env.Img = image.NewRenderer(image.ModeBlocks, image.Caps{})
			m = New(env)
			return m
		},
		Boxes:  []comp.Box{{W: 1, H: 1}, {W: 30, H: 10}, {W: 46, H: 16}},
		Events: []event.Event{track(), event.TrackChanged{}, event.ArtReady{Token: 1, Ref: art, Img: img}, event.ArtReady{Token: 9, Ref: art, Img: img}},
		Seed:   4,
	})
}

func TestCoverRequestsArtAndCentresThePlacement(t *testing.T) {
	env := blocksEnv()
	m := New(env)
	box := comp.Box{W: 30, H: 10}
	m.Resize(env, box)
	eff := m.Handle(env, track())
	want, ok := eff.Intent.(intent.WantArt)
	if !ok || len(want.Reqs) != 1 || want.Reqs[0].Ref != art || want.Reqs[0].Token != uint16(m.slot) {
		t.Fatalf("track change effect %#v", eff)
	}
	if again := m.Handle(env, track()); again.Intent != nil {
		t.Fatal("the same track asked twice")
	}
	m.Handle(env, ready(m, testImage(t)))
	lines := m.View(env, box)
	if err := comptest.Check(env, m, box); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(lines[0], "▀") || !strings.HasPrefix(lines[0], "     ") || !strings.HasSuffix(lines[0], "     ") {
		t.Fatalf("cover row 0 not centred: %q", lines[0])
	}
}

func TestCoverIgnoresStaleArt(t *testing.T) {
	env := blocksEnv()
	m := New(env)
	m.Resize(env, comp.Box{W: 20, H: 10})
	m.Handle(env, track())
	rev := m.Rev()
	m.Handle(env, event.ArtReady{Token: uint16(m.slot) + 1, Ref: art, Img: testImage(t)})
	m.Handle(env, event.ArtReady{Token: uint16(m.slot), Ref: music.ArtworkRef{URL: "https://other"}, Img: testImage(t)})
	if m.Rev() != rev {
		t.Fatal("art for another token or ref was accepted")
	}
}

func TestCoverSettlesTheKittyTransfer(t *testing.T) {
	env := comptest.Env()
	env.Img = image.NewRenderer(image.ModeKitty, image.Caps{Kitty: true})
	fc := env.Clock.(*clock.Fake)
	m := New(env)
	box := comp.Box{W: 20, H: 10}
	m.Resize(env, box)
	m.Handle(env, track())
	m.Handle(env, ready(m, testImage(t)))
	at, ok := m.Deadline()
	if !ok || strings.Count(strings.Join(m.View(env, box), ""), "\x1b_G") == 0 {
		t.Fatal("the first kitty placement must transfer and arm a deadline")
	}
	if err := comptest.Check(env, m, box); err != nil {
		t.Fatal(err)
	}
	fc.Set(at.Add(time.Millisecond))
	m.Tick(env, fc.Now())
	if _, ok := m.Deadline(); ok {
		t.Fatal("the deadline survived the settle")
	}
	if s := strings.Join(m.View(env, box), ""); strings.Contains(s, "a=T") {
		t.Fatalf("the settled placement still carries the payload")
	}
	if err := comptest.Check(env, m, box); err != nil {
		t.Fatal(err)
	}
}
