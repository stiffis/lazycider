package playback

import (
	"testing"
	"testing/synctest"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/stiffis/lazycider/internal/backend/fake"
	"github.com/stiffis/lazycider/internal/caps"
	"github.com/stiffis/lazycider/internal/clock"
	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/svc"
)

type driver struct {
	t       *testing.T
	s       *Service
	be      *fake.Backend
	res     chan tea.Msg
	pending int
	live    int
	stale   int
	events  []event.Event
}

func newDriver(t *testing.T, p Profile, o fake.Options) *driver {
	o.Clock = clock.Real{}
	o.Without |= caps.Watch
	be := fake.New(o)
	return &driver{t: t, be: be, s: New(be, Options{Profile: p, Clock: clock.Real{}}), res: make(chan tea.Msg, 256)}
}

func (d *driver) spawn(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	d.pending++
	go func() { d.res <- cmd() }()
}

func (d *driver) out(o svc.Out) {
	d.events = append(d.events, o.Events...)
	d.spawn(o.Cmd)
}

func (d *driver) run(window time.Duration) {
	until := time.Now().Add(window)
	for d.pending > 0 {
		msg := <-d.res
		d.pending--
		if time.Now().After(until) {
			d.spawn(func() tea.Msg { return msg })
			return
		}
		a, ok := msg.(svc.Addressed)
		if !ok {
			d.stale++
			continue
		}
		d.live++
		d.out(d.s.Handle(a))
	}
}

func (d *driver) finish() {
	d.s.Stop()
	for ; d.pending > 0; d.pending-- {
		<-d.res
	}
}

func (d *driver) calls(endpoint string) int { return d.be.Control().Calls()[endpoint] }

func longSong(id string) music.Track {
	t := song(id)
	t.Duration = time.Hour
	return t
}

func TestArmZeroIsAPlainCommandAndArmLaterIsATick(t *testing.T) {
	r := newRig(t, Normal())
	if cmd := r.s.arm(0, r.s.probe()); isTick(cmd) {
		t.Fatal("arm(0) returned a tea.Tick closure")
	}
	if cmd := r.s.arm(time.Second, r.s.probe()); !isTick(cmd) {
		t.Fatal("arm(1s) is not a timer")
	}
}

func TestSynctestCadencePerProfile(t *testing.T) {
	cases := []struct {
		name   string
		prof   func() Profile
		state  string
		lo, hi int
	}{
		{"normal/playing", Normal, "playing", 44, 46},
		{"normal/paused", Normal, "paused", 19, 21},
		{"normal/stopped", Normal, "stopped", 11, 13},
		{"saver/playing", Saver, "playing", 19, 21},
		{"saver/paused", Saver, "paused", 5, 7},
		{"saver/stopped", Saver, "stopped", 3, 5},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				d := newDriver(t, c.prof(), fake.Options{})
				switch c.state {
				case "playing":
					d.be.Control().SetPlaying(longSong("a"), 0, true)
				case "paused":
					d.be.Control().SetPlaying(longSong("a"), 0, false)
				}
				d.s.NoteInput()
				d.out(d.s.Start())
				d.run(time.Millisecond)
				before := d.calls(fake.EndpointStatus)
				d.run(time.Minute - time.Millisecond)
				got := d.calls(fake.EndpointStatus) - before
				d.finish()
				if got < c.lo || got > c.hi {
					t.Fatalf("%d status reads in 60 s, want %d..%d", got, c.lo, c.hi)
				}
				if d.calls(fake.EndpointQueue) > 1+int(time.Minute/c.prof().QueueVisible) {
					t.Fatalf("queue read %d times", d.calls(fake.EndpointQueue))
				}
			})
		})
	}
}

func TestSynctestQuietPlaybackStretches(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := newDriver(t, Normal(), fake.Options{})
		d.be.Control().SetPlaying(longSong("a"), 0, true)
		d.out(d.s.Start())
		d.run(time.Minute)
		first := d.calls(fake.EndpointStatus)
		d.run(time.Minute)
		second := d.calls(fake.EndpointStatus) - first
		d.finish()
		if second < 29 || second > 31 {
			t.Fatalf("stretched playback made %d reads in a quiet minute, want about 30", second)
		}
	})
}

func TestREQ03RES_SetProfileTogglingKeepsTheTickRate(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := newDriver(t, Normal(), fake.Options{})
		d.be.Control().SetPlaying(longSong("a"), 0, true)
		d.out(d.s.Start())
		d.run(time.Millisecond)
		d.s.NoteInput()
		base := d.calls(fake.EndpointStatus)
		d.run(20 * time.Second)
		steady := d.calls(fake.EndpointStatus) - base
		for range 10 {
			d.out(d.s.SetProfile(Saver()))
			d.out(d.s.SetProfile(Normal()))
		}
		d.s.NoteInput()
		live, stale := d.live, d.stale
		base = d.calls(fake.EndpointStatus)
		d.run(20 * time.Second)
		after := d.calls(fake.EndpointStatus) - base
		d.finish()
		if after < steady-1 || after > steady+1 {
			t.Fatalf("after 20 toggles the chain made %d reads in 20 s, before %d", after, steady)
		}
		if d.live-live != after {
			t.Fatalf("%d live cycles for %d reads: a superseded chain survived", d.live-live, after)
		}
		if d.stale-stale < 10 {
			t.Fatalf("only %d superseded timers returned nil", d.stale-stale)
		}
	})
}

func TestRES12_BackoffDisconnected(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := newDriver(t, Normal(), fake.Options{})
		if err := d.be.Close(); err != nil {
			t.Fatal(err)
		}
		d.out(d.s.Start())
		d.run(time.Minute)
		h := d.s.Health()
		attempts := h.Failures
		volume, queue := d.calls(fake.EndpointVolume), d.calls(fake.EndpointQueue)
		d.finish()
		if attempts > 8 || attempts < 5 {
			t.Fatalf("%d attempts in the first 60 s while disconnected, want 5..8", attempts)
		}
		if volume != 0 || queue != 0 {
			t.Fatalf("slow fields or queue polled while disconnected: volume %d queue %d", volume, queue)
		}
		if h.Connected || h.Failures != attempts || h.RetryAt.IsZero() {
			t.Fatalf("health %+v", h)
		}
		if d.live != attempts {
			t.Fatalf("%d cycles for %d attempts", d.live, attempts)
		}
	})
}

func TestRES12_BackoffResetsOnInputFocusAndRefresh(t *testing.T) {
	r := newRig(t, Normal())
	r.s.Start()
	r.s.health, r.s.step = event.Health{EverConnected: true, Failures: 5}, 5
	if d, p := r.s.next(r.clk.Now()); d < 8*time.Second || p.queue || p.req.Want&music.FieldsSlow != 0 {
		t.Fatalf("disconnected plan %v %+v", d, p)
	}
	r.s.NoteInput()
	if d, _ := r.s.next(r.clk.Now()); d != time.Second {
		t.Fatalf("after a keypress the next probe waits %v", d)
	}
	r.s.step = 6
	r.s.SetVisibility(Visibility{Queue: true, TermFocus: false})
	out := r.s.SetVisibility(Visibility{Queue: true, TermFocus: true})
	if out.Cmd == nil || isTick(out.Cmd) || r.s.step != 1 {
		t.Fatalf("terminal focus did not probe at once (step %d)", r.s.step)
	}
	r.s.step = 6
	if out := r.s.Refresh(); out.Cmd == nil || isTick(out.Cmd) || r.s.step != 1 {
		t.Fatal("R did not reset the backoff")
	}
	r.s.Handle(r.plain(r.s.Refresh().Cmd))
	if r.s.step != 0 || !r.s.Health().Connected {
		t.Fatalf("success left step %d health %+v", r.s.step, r.s.Health())
	}
}
