package playback

import (
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/backend/fake"
	"github.com/stiffis/lazycider/internal/caps"
	"github.com/stiffis/lazycider/internal/clock"
	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/svc"
)

type rig struct {
	t   *testing.T
	clk *clock.Fake
	be  *fake.Backend
	s   *Service
}

func newRig(t *testing.T, p Profile) *rig {
	t.Helper()
	clk := clock.NewFake(time.Unix(1_000_000, 0))
	be := fake.New(fake.Options{Clock: clk, Without: caps.Watch})
	return &rig{t: t, clk: clk, be: be, s: New(be, Options{Profile: p, Clock: clk})}
}

func song(id string) music.Track {
	return music.Track{Ref: music.ItemRef{Kind: music.KindSong, Origin: music.OriginCatalog, ID: id}, Title: "T " + id, Artist: "A", Duration: 3 * time.Minute}
}

func cmdName(cmd tea.Cmd) string {
	fn := runtime.FuncForPC(reflect.ValueOf(cmd).Pointer())
	if fn == nil {
		return ""
	}
	return fn.Name()
}

func isTick(cmd tea.Cmd) bool { return strings.Contains(cmdName(cmd), ".Tick.func") }

func (r *rig) plain(cmd tea.Cmd) svc.Addressed {
	r.t.Helper()
	if cmd == nil {
		r.t.Fatal("no command")
	}
	if isTick(cmd) {
		r.t.Fatal("a run-now command was returned as a tea.Tick")
	}
	msg := cmd()
	a, ok := msg.(svc.Addressed)
	if !ok {
		r.t.Fatalf("command returned %T, want a playback message", msg)
	}
	return a
}

func (r *rig) cycle(out svc.Out) svc.Out {
	r.t.Helper()
	return r.s.Handle(r.plain(out.Cmd))
}

func (r *rig) tick(out svc.Out) svc.Out {
	r.t.Helper()
	if !isTick(out.Cmd) {
		r.t.Fatalf("expected a timer, got %s", cmdName(out.Cmd))
	}
	r.clk.Advance(r.s.armedIn)
	return r.s.Handle(r.plain(r.s.cycle(r.s.gen.Load(), r.s.armed)))
}

func (r *rig) rearm() svc.Out { return svc.Out{Cmd: r.s.armNext(r.clk.Now())} }

func kinds(evs []event.Event) []event.Kind {
	out := make([]event.Kind, 0, len(evs))
	for _, e := range evs {
		out = append(out, e.Kind())
	}
	return out
}

func has(evs []event.Event, k event.Kind) bool {
	for _, e := range evs {
		if e.Kind() == k {
			return true
		}
	}
	return false
}

func TestStartIsAPlainCommandWithEveryFieldAndTheQueue(t *testing.T) {
	r := newRig(t, V1())
	r.be.Control().SetPlaying(song("a"), time.Second, true)
	r.be.Control().SetQueue([]music.Track{song("a"), song("b")}, 0)
	msg := r.plain(r.s.Start().Cmd)
	c, ok := msg.(cycleMsg)
	if !ok || c.plan.req.Want != music.FieldsAll || !c.plan.queue {
		t.Fatalf("first cycle %+v", msg)
	}
	out := r.s.Handle(c)
	want := []event.Kind{event.KindConnectionChanged, event.KindTrackChanged, event.KindPlaybackChanged, event.KindQueueChanged}
	if got := kinds(out.Events); !reflect.DeepEqual(got, want) {
		t.Fatalf("events %v, want %v", got, want)
	}
	if !isTick(out.Cmd) {
		t.Fatal("successor is not a timer")
	}
	if got := r.s.Queue().Upcoming(); len(got) != 1 || got[0].Ref.ID != "b" {
		t.Fatalf("queue resolved to %+v", got)
	}
}

func TestS1_StaleCycleIsDroppedAndNeverRearms(t *testing.T) {
	r := newRig(t, V1())
	old := r.plain(r.s.Start().Cmd)
	r.s.Refresh()
	if out := r.s.Handle(old); out.Cmd != nil || len(out.Events) != 0 {
		t.Fatalf("stale cycle produced %+v", out)
	}
}

func TestS4_SupersededTimerMakesNoRequest(t *testing.T) {
	r := newRig(t, V1())
	r.cycle(r.s.Start())
	stale := r.s.cycle(r.s.gen.Load(), plan{req: backend.StatusRequest{Want: music.FieldsAll}})
	r.s.Refresh()
	before := r.be.Control().Calls()[fake.EndpointStatus]
	if msg := stale(); msg != nil {
		t.Fatalf("superseded timer produced %T", msg)
	}
	if got := r.be.Control().Calls()[fake.EndpointStatus]; got != before {
		t.Fatalf("superseded timer reached the backend: %d → %d", before, got)
	}
}

func TestS4_SupersededFetchReturnsNilBeforeIO(t *testing.T) {
	r := newRig(t, V1())
	cmd := r.s.Start().Cmd
	r.s.Refresh()
	before := r.be.Control().Calls()[fake.EndpointStatus]
	if msg := cmd(); msg != nil {
		t.Fatalf("superseded fetch returned %T", msg)
	}
	if got := r.be.Control().Calls()[fake.EndpointStatus]; got != before {
		t.Fatal("superseded fetch reached the backend")
	}
}

func TestV1ProfileFetchesEveryFieldEachSecondAndTheQueueEveryThird(t *testing.T) {
	r := newRig(t, V1())
	r.be.Control().SetPlaying(song("a"), 0, true)
	out := r.cycle(r.s.Start())
	queues := 0
	for i := 1; i <= 9; i++ {
		d, p := r.s.next(r.clk.Now())
		if d != time.Second || p.req.Want != music.FieldsAll {
			t.Fatalf("cycle %d: delay %v want %b", i, d, p.req.Want)
		}
		if p.queue {
			queues++
			if i%3 != 0 {
				t.Fatalf("queue planned on cycle %d", i)
			}
		}
		out = r.tick(out)
	}
	if queues != 3 {
		t.Fatalf("queue fetched %d times in 9 s, want 3", queues)
	}
}

func TestChangeOnlyEventsWhilePaused(t *testing.T) {
	r := newRig(t, V1())
	r.be.Control().SetPlaying(song("a"), 10*time.Second, false)
	out := r.cycle(r.s.Start())
	out = r.tick(out)
	for _, e := range out.Events {
		if e.Kind() != event.KindQueueChanged {
			t.Fatalf("unchanged paused status emitted %v", kinds(out.Events))
		}
	}
	r.be.Control().SetVolume(80)
	out = r.tick(out)
	var pc event.PlaybackChanged
	for _, e := range out.Events {
		if e, ok := e.(event.PlaybackChanged); ok {
			pc = e
		}
	}
	if pc.Changed != music.FieldVolume || pc.Status.Volume != 80 {
		t.Fatalf("volume change emitted %+v", pc)
	}
}

func TestEmptyTrackEmitsPlaybackChangedWithoutTrackChanged(t *testing.T) {
	r := newRig(t, V1())
	r.be.Control().SetPlaying(song("a"), 0, true)
	out := r.cycle(r.s.Start())
	r.be.Control().SetStopped()
	out = r.tick(out)
	if has(out.Events, event.KindTrackChanged) || !has(out.Events, event.KindPlaybackChanged) {
		t.Fatalf("stop emitted %v", kinds(out.Events))
	}
}

func TestS12_FirstFailureSilentSecondReported(t *testing.T) {
	r := newRig(t, V1())
	r.be.Control().FailNext(fake.EndpointStatus, backend.KindUnreachable)
	out := r.cycle(r.s.Start())
	if has(out.Events, event.KindConnectionChanged) || has(out.Events, event.KindPlaybackChanged) {
		t.Fatalf("first failure emitted %v", kinds(out.Events))
	}
	r.be.Control().FailNext(fake.EndpointStatus, backend.KindUnreachable)
	out = r.tick(out)
	var cc event.ConnectionChanged
	for _, e := range out.Events {
		if e, ok := e.(event.ConnectionChanged); ok {
			cc = e
		}
	}
	if cc.Health.Failures != 2 || cc.Health.Connected || cc.Backend == "" {
		t.Fatalf("second failure emitted %+v", cc)
	}
	out = r.tick(out)
	if !has(out.Events, event.KindConnectionChanged) || !r.s.Health().Connected || r.s.Health().Failures != 0 {
		t.Fatalf("recovery emitted %v with health %+v", kinds(out.Events), r.s.Health())
	}
}

func TestS13_FailureNeverInventsPlayback(t *testing.T) {
	r := newRig(t, V1())
	r.be.Control().FailNext(fake.EndpointStatus, backend.KindUnreachable)
	r.cycle(r.s.Start())
	if st := r.s.Status(); st.Known != 0 || st.State != music.StateStopped || st.HasTrack {
		t.Fatalf("failed poll produced status %+v", st)
	}
}

func TestQueueChangedOnlyWhenTheQueueChanges(t *testing.T) {
	r := newRig(t, V1())
	r.be.Control().SetPlaying(song("a"), 0, false)
	r.be.Control().SetQueue([]music.Track{song("a"), song("b")}, 0)
	out := r.cycle(r.s.Start())
	rev := r.s.queueRev
	r.s.queueStale = true
	out = r.tick(r.rearm())
	if has(out.Events, event.KindQueueChanged) || r.s.queueRev != rev {
		t.Fatal("unchanged queue emitted QueueChanged")
	}
	r.be.Control().SetQueue([]music.Track{song("a"), song("c")}, 0)
	r.s.queueStale = true
	out = r.tick(r.rearm())
	if !has(out.Events, event.KindQueueChanged) {
		t.Fatal("changed queue was not published")
	}
}

func TestQueueFailureIsPublishedAndRecoveryRepublishes(t *testing.T) {
	r := newRig(t, V1())
	r.be.Control().SetQueue([]music.Track{song("a")}, 0)
	out := r.cycle(r.s.Start())
	r.be.Control().FailNext(fake.EndpointQueue, backend.KindUnreachable)
	r.s.queueStale = true
	out = r.tick(r.rearm())
	if !has(out.Events, event.KindQueueFailed) {
		t.Fatal("queue failure was not published")
	}
	r.s.queueStale = true
	out = r.tick(r.rearm())
	if !has(out.Events, event.KindQueueChanged) {
		t.Fatal("recovered queue was not republished")
	}
}

func TestTrackChangeWithoutQueueMarksQueueStale(t *testing.T) {
	r := newRig(t, V1())
	r.be.Control().SetPlaying(song("a"), 0, true)
	out := r.cycle(r.s.Start())
	r.be.Control().SetPlaying(song("b"), 0, true)
	out = r.tick(out)
	if !has(out.Events, event.KindTrackChanged) {
		t.Fatal("track change not published")
	}
	if _, p := r.s.next(r.clk.Now()); !p.queue {
		t.Fatal("queue not planned after a track change")
	}
}

func TestHiddenQueueIsNotFetched(t *testing.T) {
	r := newRig(t, V1())
	r.s.SetVisibility(Visibility{})
	msg := r.plain(r.s.Start().Cmd).(cycleMsg)
	if msg.plan.queue || msg.queue != nil {
		t.Fatal("hidden queue was fetched")
	}
}

func TestProfilesKeepTheirPollingAndFrameBudgets(t *testing.T) {
	n, s := Normal(), Saver()
	if n.Playing != time.Second || n.Paused != 3*time.Second || n.Stopped != 10*time.Second || n.Stretch != 2*time.Second || n.StretchPause != 5*time.Second || n.Slow != 10*time.Second || n.QueueVisible != 15*time.Second || n.FrameCap != 200*time.Millisecond || n.ProbeTimeout != 3*time.Second {
		t.Fatalf("normal %+v", n)
	}
	if s.Playing != 3*time.Second || s.Paused != 10*time.Second || s.Stopped != 15*time.Second || s.Slow != 30*time.Second || s.QueueVisible != time.Minute || s.FrameCap != 500*time.Millisecond {
		t.Fatalf("saver %+v", s)
	}
	if got := n.Backoff[len(n.Backoff)-1]; got != 30*time.Second || len(n.Backoff) != 6 {
		t.Fatalf("normal backoff %v", n.Backoff)
	}
	for _, p := range []Profile{n, s, V1()} {
		if !reflect.DeepEqual(p, p.Clamped()) {
			t.Fatalf("%s is changed by its own clamp: %+v", p.Name, p.Clamped())
		}
		if q, ok := ByName(p.Name); !ok || q.Name != p.Name {
			t.Fatalf("ByName(%q)", p.Name)
		}
	}
}

func TestREQ03RES_ProfileIntervalsAreClampedToTheFloors(t *testing.T) {
	p := Profile{Name: "storm", Playing: time.Millisecond, Paused: -time.Second, Stopped: time.Hour, Stretch: time.Nanosecond, Slow: time.Millisecond, QueueVisible: time.Millisecond, Backoff: []time.Duration{0, time.Hour}, Jitter: 9, FrameCap: time.Millisecond, ProbeTimeout: time.Hour}
	c := p.Clamped()
	if c.Playing != PollFloor || c.Paused != PollFloor || c.Stopped != PollCeiling || c.Stretch != PollFloor || c.Slow != SlowFloor || c.QueueVisible != QueueFloor || c.FrameCap != FrameFloor || c.ProbeTimeout != ProbeCeiling || c.Jitter != JitterCeil {
		t.Fatalf("clamped %+v", c)
	}
	if c.Backoff[0] != PollFloor || c.Backoff[1] != BackoffCeil {
		t.Fatalf("backoff %v", c.Backoff)
	}
	r := newRig(t, p)
	r.cycle(r.s.Start())
	if d, _ := r.s.next(r.clk.Now()); d < PollFloor/2 {
		t.Fatalf("storm profile armed a %v timer", d)
	}
}

func TestSetProfileRearmsOneChain(t *testing.T) {
	r := newRig(t, V1())
	r.be.Control().SetPlaying(song("a"), 0, true)
	r.cycle(r.s.Start())
	gen := r.s.gen.Load()
	old := r.s.cycle(gen, r.s.armed)
	re := r.s.SetProfile(Saver())
	if re.Cmd == nil || r.s.gen.Load() <= gen {
		t.Fatal("profile change did not re-arm the chain")
	}
	if msg := old(); msg != nil {
		t.Fatal("old chain survived the profile change")
	}
	if r.s.prof.Name != ProfileSaver || r.s.armedIn != 3*time.Second {
		t.Fatalf("saver armed %v", r.s.armedIn)
	}
}

func TestStopCancelsTheChain(t *testing.T) {
	r := newRig(t, V1())
	cmd := r.s.Start().Cmd
	r.s.Stop()
	if msg := cmd(); msg != nil {
		t.Fatalf("stopped service still fetched: %T", msg)
	}
}

func TestBackendSwapRestartsAgainstTheNewBackend(t *testing.T) {
	r := newRig(t, V1())
	r.be.Control().SetPlaying(song("a"), 0, true)
	r.cycle(r.s.Start())
	other := fake.New(fake.Options{Clock: r.clk, Without: caps.Watch})
	other.Control().SetPlaying(song("z"), 0, true)
	out := r.s.OnEvent(event.BackendSwapped{B: other, Info: other.Info()})
	out = r.cycle(out)
	if id := r.s.Status().Track.Ref.ID; id != "z" {
		t.Fatalf("status after swap is %q", id)
	}
	if r.be.Control().Calls()[fake.EndpointStatus] != 1 {
		t.Fatal("old backend polled after the swap")
	}
}

func TestInferenceIsOffByDefault(t *testing.T) {
	r := newRig(t, V1())
	r.be.Control().SetPlaying(song("a"), 0, true)
	r.cycle(r.s.Start())
	if _, p := r.s.next(r.clk.Now()); p.req.Expect != nil {
		t.Fatal("expectation sent without Options.Infer")
	}
	r.s.opts.Infer = true
	if _, p := r.s.next(r.clk.Now()); p.req.Expect == nil || p.req.Expect.TrackID != "a" {
		t.Fatal("Options.Infer did not attach an expectation")
	}
}
