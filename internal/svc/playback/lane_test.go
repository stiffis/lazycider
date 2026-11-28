package playback

import (
	"errors"
	"testing"
	"time"

	"github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/backend/fake"
	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/music"
)

func TestLaneRunsInOrderWithOneInFlight(t *testing.T) {
	r := newRig(t, V1())
	first := r.s.Do(Action{Kind: ActVolume, Delta: 5})
	if !has(first.Events, event.KindLaneChanged) || first.Cmd == nil {
		t.Fatalf("first control %+v", first)
	}
	second := r.s.Do(Action{Kind: ActVolume, Delta: 5})
	third := r.s.Do(Action{Kind: ActVolume, Delta: -20})
	if second.Cmd != nil || third.Cmd != nil || r.s.Pending() != 3 {
		t.Fatalf("queued controls started early: pending %d", r.s.Pending())
	}
	out := r.s.Handle(r.plain(first.Cmd))
	if r.s.Status().Volume != 55 || has(out.Events, event.KindLaneChanged) {
		t.Fatalf("first result volume %d events %v", r.s.Status().Volume, kinds(out.Events))
	}
	out = r.s.Handle(r.plain(out.Cmd))
	out = r.s.Handle(r.plain(out.Cmd))
	if r.s.Status().Volume != 40 {
		t.Fatalf("volume after three adjustments is %d, want 40", r.s.Status().Volume)
	}
	if !has(out.Events, event.KindLaneChanged) || r.s.Pending() != 0 {
		t.Fatal("drained lane did not report idle")
	}
	if _, ok := r.plain(out.Cmd).(cycleMsg); !ok {
		t.Fatal("drained lane did not re-arm the poll with a plain command")
	}
}

func TestS6_LaneVoidsAnInFlightPoll(t *testing.T) {
	r := newRig(t, V1())
	poll := r.plain(r.s.Start().Cmd)
	ctl := r.s.Do(Action{Kind: ActPlayPause})
	if out := r.s.Handle(poll); out.Cmd != nil || len(out.Events) != 0 {
		t.Fatal("a poll that started before the control was applied")
	}
	r.s.Handle(r.plain(ctl.Cmd))
}

func TestS7_BusyClearsBeforeTheNextEntryStarts(t *testing.T) {
	r := newRig(t, V1())
	first := r.s.Do(Action{Kind: ActNext})
	r.s.Do(Action{Kind: ActNext})
	out := r.s.Handle(r.plain(first.Cmd))
	if r.s.Pending() != 1 || out.Cmd == nil {
		t.Fatalf("second entry did not start: pending %d", r.s.Pending())
	}
	if got := r.s.Handle(r.plain(first.Cmd)); got.Cmd != nil || len(got.Events) != 0 {
		t.Fatal("a duplicate lane result was applied")
	}
}

func TestLaneFailureForcesAFullRefreshWithTheQueue(t *testing.T) {
	r := newRig(t, V1())
	r.be.Control().FailNext(fake.EndpointControl, backend.KindUnreachable)
	ctl := r.s.Do(Action{Kind: ActCycleRepeat})
	out := r.s.Handle(r.plain(ctl.Cmd))
	var failed event.ControlFailed
	for _, e := range out.Events {
		if e, ok := e.(event.ControlFailed); ok {
			failed = e
		}
	}
	if failed.Action != "repeat" || failed.Err == nil {
		t.Fatalf("failure event %+v", failed)
	}
	c := r.plain(out.Cmd).(cycleMsg)
	if c.plan.req.Want != music.FieldsAll || !c.plan.queue {
		t.Fatalf("refresh after a failure planned %+v", c.plan)
	}
}

func TestControlDoneCarriesThePlayedRef(t *testing.T) {
	r := newRig(t, V1())
	ref := song("x").Ref
	r.be.Control().SetQueue([]music.Track{song("x")}, 0)
	out := r.s.Handle(r.plain(r.s.Do(Action{Kind: ActPlay, Req: music.PlayRequest{Item: ref}}).Cmd))
	var done event.ControlDone
	for _, e := range out.Events {
		if e, ok := e.(event.ControlDone); ok {
			done = e
		}
	}
	if done.Action != "play" || done.Ref != ref {
		t.Fatalf("done event %+v", done)
	}
}

func TestLaneCapDropsTheOldestPending(t *testing.T) {
	clkRig := newRig(t, V1())
	s := New(clkRig.be, Options{Profile: V1(), Clock: clkRig.clk, LaneCap: 2})
	s.Do(Action{Kind: ActNext})
	s.Do(Action{Kind: ActVolume, Delta: 1})
	s.Do(Action{Kind: ActVolume, Delta: 2})
	out := s.Do(Action{Kind: ActVolume, Delta: 3})
	if len(out.Events) != 1 || !errors.Is(out.Events[0].(event.ControlFailed).Err, backend.ErrBusy) {
		t.Fatalf("overflow events %v", kinds(out.Events))
	}
	if s.Pending() != 3 || s.lane.pending[0].Delta != 2 || s.lane.pending[1].Delta != 3 {
		t.Fatalf("pending after overflow %+v", s.lane.pending)
	}
}

func TestV1LaneIsUnbounded(t *testing.T) {
	r := newRig(t, V1())
	for i := 0; i < 100; i++ {
		if out := r.s.Do(Action{Kind: ActNext}); has(out.Events, event.KindControlFailed) {
			t.Fatal("v1 lane dropped a control")
		}
	}
	if r.s.Pending() != 100 {
		t.Fatalf("pending %d", r.s.Pending())
	}
}

func TestUnsupportedControlFailsWithoutTakingTheLane(t *testing.T) {
	clkRig := newRig(t, V1())
	s := New(readOnly{clkRig.be}, Options{Profile: V1(), Clock: clkRig.clk})
	out := s.Do(Action{Kind: ActVolume, Delta: 5})
	if out.Cmd != nil || s.Pending() != 0 || !errors.Is(out.Events[0].(event.ControlFailed).Err, backend.ErrUnsupported) {
		t.Fatalf("unsupported control %+v", out)
	}
}

func TestRefreshDuringTheLaneWaitsForItToDrain(t *testing.T) {
	r := newRig(t, V1())
	ctl := r.s.Do(Action{Kind: ActVolume, Delta: 1})
	if out := r.s.Refresh(); out.Cmd != nil {
		t.Fatal("refresh polled while a control was in flight")
	}
	out := r.s.Handle(r.plain(ctl.Cmd))
	c := r.plain(out.Cmd).(cycleMsg)
	if c.plan.req.Want != music.FieldsAll || !c.plan.queue {
		t.Fatalf("deferred refresh planned %+v", c.plan)
	}
}

func TestLaneIdleRearmIsNeverATimer(t *testing.T) {
	r := newRig(t, V1())
	r.cycle(r.s.Start())
	r.clk.Advance(time.Second)
	ctl := r.s.Do(Action{Kind: ActToggleShuffle})
	out := r.s.Handle(r.plain(ctl.Cmd))
	if isTick(out.Cmd) {
		t.Fatal("re-arm after the lane drained is a tea.Tick")
	}
}

type readOnly struct{ backend.Backend }

func (r readOnly) Facets() backend.Facets { return backend.WithReadOnly(r.Backend.Facets()) }
