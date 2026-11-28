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
	s.Do(Action{Kind: ActNext})
	out := s.Do(Action{Kind: ActVolume, Delta: 3})
	if len(out.Events) != 2 || !errors.Is(out.Events[0].(event.ControlFailed).Err, backend.ErrBusy) || out.Events[1].Kind() != event.KindNotice {
		t.Fatalf("overflow events %v", kinds(out.Events))
	}
	if s.Pending() != 3 || s.lane.pending[0].Kind != ActNext || s.lane.pending[1].Delta != 3 {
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

func bounded(t *testing.T) *rig {
	t.Helper()
	r := newRig(t, Normal())
	r.s = New(r.be, Options{Profile: Normal(), Clock: r.clk, LaneCap: 16})
	return r
}

func TestLaneCoalescingTable(t *testing.T) {
	vol := func(d int) Action { return Action{Kind: ActVolume, Delta: d} }
	set := func(v int) Action { return Action{Kind: ActSetVolume, Value: v} }
	k := func(kind ActionKind) Action { return Action{Kind: kind} }
	seek := func(s int) Action { return Action{Kind: ActSeek, Pos: time.Duration(s) * time.Second} }
	cases := []struct {
		name string
		in   []Action
		want []Action
	}{
		{"volume deltas sum", []Action{vol(5), vol(5), vol(-2)}, []Action{vol(8)}},
		{"set replaces a pending delta", []Action{vol(5), set(30)}, []Action{set(30)}},
		{"delta folds into a pending set", []Action{set(30), vol(5)}, []Action{set(35)}},
		{"delta after set clamps", []Action{set(98), vol(10)}, []Action{set(100)}},
		{"two shuffles cancel", []Action{k(ActToggleShuffle), k(ActToggleShuffle)}, nil},
		{"three shuffles leave one", []Action{k(ActToggleShuffle), k(ActToggleShuffle), k(ActToggleShuffle)}, []Action{k(ActToggleShuffle)}},
		{"two autoplays cancel", []Action{k(ActToggleAutoplay), k(ActToggleAutoplay)}, nil},
		{"three repeats cancel", []Action{k(ActCycleRepeat), k(ActCycleRepeat), k(ActCycleRepeat)}, nil},
		{"two repeats stay", []Action{k(ActCycleRepeat), k(ActCycleRepeat)}, []Action{k(ActCycleRepeat), k(ActCycleRepeat)}},
		{"seek replaces seek", []Action{seek(10), seek(20)}, []Action{seek(20)}},
		{"next stays n entries", []Action{k(ActNext), k(ActNext), k(ActNext)}, []Action{k(ActNext), k(ActNext), k(ActNext)}},
		{"kinds never reorder", []Action{vol(5), k(ActNext), vol(5)}, []Action{vol(5), k(ActNext), vol(5)}},
		{"shuffle across volume stays", []Action{k(ActToggleShuffle), vol(1), k(ActToggleShuffle)}, []Action{k(ActToggleShuffle), vol(1), k(ActToggleShuffle)}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := bounded(t)
			r.s.Do(Action{Kind: ActPlayPause})
			for _, a := range c.in {
				r.s.Do(a)
			}
			got := r.s.lane.pending
			if len(got) != len(c.want) {
				t.Fatalf("pending %+v, want %+v", got, c.want)
			}
			for i := range got {
				if got[i].Kind != c.want[i].Kind || got[i].Delta != c.want[i].Delta || got[i].Value != c.want[i].Value || got[i].Pos != c.want[i].Pos {
					t.Fatalf("pending[%d] %+v, want %+v", i, got[i], c.want[i])
				}
			}
		})
	}
}

func TestRES08_LaneBoundedDropsOldest(t *testing.T) {
	r := bounded(t)
	r.s.Do(Action{Kind: ActPlayPause})
	var notices int
	for i := range 40 {
		kind := ActNext
		if i%2 == 1 {
			kind = ActPrevious
		}
		out := r.s.Do(Action{Kind: kind})
		for _, e := range out.Events {
			if n, ok := e.(event.Notice); ok && n.Key == event.LaneOverflowNotice().Key {
				notices++
			}
		}
	}
	if got := len(r.s.lane.pending); got != 16 {
		t.Fatalf("pending %d, want the cap of 16", got)
	}
	if notices != 24 {
		t.Fatalf("%d overflow notices, want 24", notices)
	}
	if r.s.lane.pending[0].Kind != ActNext || r.s.lane.pending[15].Kind != ActPrevious {
		t.Fatalf("the newest entries were dropped: %+v", r.s.lane.pending)
	}
	if !r.s.lane.busy || r.s.Pending() != 17 {
		t.Fatal("the entry in flight was dropped")
	}
}

func TestRES08_BurstOfVolumeKeysIsOneReadModifyWrite(t *testing.T) {
	r := bounded(t)
	first := r.s.Do(Action{Kind: ActVolume, Delta: 5})
	for range 29 {
		r.s.Do(Action{Kind: ActVolume, Delta: 5})
	}
	if r.s.Pending() != 2 {
		t.Fatalf("30 volume presses left %d lane entries", r.s.Pending())
	}
	out := r.s.Handle(r.plain(first.Cmd))
	out = r.s.Handle(r.plain(out.Cmd))
	if r.s.Status().Volume != 100 {
		t.Fatalf("volume %d", r.s.Status().Volume)
	}
	if _, ok := r.plain(out.Cmd).(cycleMsg); !ok {
		t.Fatal("drained lane did not re-arm the poll")
	}
	if got := r.be.Control().Calls()[fake.EndpointControl]; got > 2 {
		t.Fatalf("%d control writes for one burst", got)
	}
}

func TestLaneRefreshSets(t *testing.T) {
	cases := []struct {
		kind  ActionKind
		want  music.FieldMask
		queue bool
	}{
		{ActPlayPause, music.FieldState | music.FieldPosition, false},
		{ActNext, music.FieldsFast, true},
		{ActPrevious, music.FieldsFast, true},
		{ActPlay, music.FieldsFast, true},
		{ActVolume, 0, false},
		{ActSetVolume, 0, false},
		{ActToggleShuffle, music.FieldShuffle, true},
		{ActCycleRepeat, music.FieldRepeat, false},
		{ActToggleAutoplay, music.FieldAutoplay, false},
		{ActSeek, music.FieldPosition, false},
		{ActPlayNext, 0, true},
		{ActPlayLater, 0, true},
		{ActQueueClear, 0, true},
		{ActQueueRemove, 0, true},
		{ActQueueMove, 0, true},
	}
	for _, c := range cases {
		f, q := refreshSet(c.kind)
		if f != c.want || q != c.queue {
			t.Fatalf("%s refreshes %b queue %v", c.kind, f, q)
		}
	}
}
