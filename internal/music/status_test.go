package music

import (
	"testing"
	"time"
)

var t0 = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

func playing(pos, dur time.Duration) Status {
	return Status{
		Track: Track{Ref: ItemRef{Kind: KindSong, Origin: OriginLibrary, ID: "i.1"}, Title: "a"}, HasTrack: true,
		State: StatePlaying, Position: pos, Duration: dur, ObservedAt: t0, Volume: 40,
		Known: FieldsAll,
	}
}

func TestInvariantS16_PositionAtExtrapolatesClampsAndFreezes(t *testing.T) {
	s := playing(10*time.Second, 30*time.Second)
	for _, tc := range []struct {
		at   time.Time
		want time.Duration
	}{
		{t0, 10 * time.Second},
		{t0.Add(1500 * time.Millisecond), 11500 * time.Millisecond},
		{t0.Add(-time.Second), 10 * time.Second},
		{t0.Add(time.Minute), 30 * time.Second},
	} {
		if got := s.PositionAt(tc.at); got != tc.want {
			t.Errorf("PositionAt(%v) = %v, want %v", tc.at.Sub(t0), got, tc.want)
		}
	}
	paused := s
	paused.State = StatePaused
	if got := paused.PositionAt(t0.Add(time.Hour)); got != 10*time.Second {
		t.Errorf("paused position moved to %v", got)
	}
	unknownDur := s
	unknownDur.Duration = 0
	if got := unknownDur.PositionAt(t0.Add(time.Hour)); got != time.Hour+10*time.Second {
		t.Errorf("unknown duration clamped to %v", got)
	}
	never := s
	never.ObservedAt = time.Time{}
	if got := never.PositionAt(t0); got != 10*time.Second {
		t.Errorf("unobserved status extrapolated to %v", got)
	}
	negative := Status{Position: -time.Second}
	if got := negative.PositionAt(t0); got != 0 {
		t.Errorf("negative position = %v", got)
	}
}

func TestPlaybackRateDeadlinesAndMerge(t *testing.T) {
	original := playing(10*time.Second, time.Minute)
	for _, rate := range []float64{0.5, 2, -2} {
		next := original
		next.Rate = rate
		if original.Diff(next, time.Second)&FieldPosition == 0 {
			t.Fatal("rate change did not invalidate position")
		}
		s := original.Merge(next)
		target := s.Position + time.Duration(rate*float64(time.Second))
		at, ok := s.TimeAtPosition(target)
		if !ok || at != t0.Add(time.Second) || s.PositionAt(at) != target {
			t.Fatalf("rate %g gave deadline %v and position %v", rate, at, s.PositionAt(at))
		}
	}
}

func TestInvariantS13_MergeOverwritesOnlyKnownFields(t *testing.T) {
	prev := playing(5*time.Second, time.Minute)
	prev.Autoplay = true
	prev.Inferred = FieldState
	next := Status{Position: 7 * time.Second, ObservedAt: t0.Add(2 * time.Second), State: StatePaused, Volume: 0, Known: FieldPosition | FieldState}
	got := prev.Merge(next)
	if got.Volume != 40 || !got.Autoplay || !got.HasTrack || got.Track != prev.Track || got.Duration != time.Minute {
		t.Errorf("unknown fields were overwritten: %+v", got)
	}
	if got.Position != 7*time.Second || got.ObservedAt != next.ObservedAt || got.State != StatePaused {
		t.Errorf("known fields were not taken: %+v", got)
	}
	if got.Inferred != 0 {
		t.Errorf("Inferred = %b, want the next status's bits for its known fields", got.Inferred)
	}
	if got.Known != FieldsAll {
		t.Errorf("Known = %b", got.Known)
	}
	inferred := Status{State: StatePlaying, Known: FieldState, Inferred: FieldState}
	if m := (Status{}).Merge(inferred); m.Inferred != FieldState || m.Known != FieldState {
		t.Errorf("inferred bit lost: %+v", m)
	}
	vol := Status{Volume: 0, Known: FieldVolume}
	if m := prev.Merge(vol); m.Volume != 0 {
		t.Errorf("a known zero volume was ignored: %d", m.Volume)
	}
}

func TestStatusDiffIgnoresNormalPlaybackDrift(t *testing.T) {
	prev := playing(10*time.Second, time.Minute)
	next := prev
	next.ObservedAt = t0.Add(time.Second)
	next.Position = 11*time.Second + 300*time.Millisecond
	if d := prev.Diff(next, 500*time.Millisecond); d != 0 {
		t.Errorf("steady playback reported %b", d)
	}
	next.Position = 20 * time.Second
	if d := prev.Diff(next, 500*time.Millisecond); d != FieldPosition {
		t.Errorf("seek reported %b", d)
	}
	next.Position = 11 * time.Second
	next.Volume = 41
	next.State = StatePaused
	if d := prev.Diff(next, 500*time.Millisecond); d != FieldVolume|FieldState {
		t.Errorf("volume and state change reported %b", d)
	}
	other := next
	other.Track.Ref.ID = "i.2"
	if d := next.Diff(other, 500*time.Millisecond); d&FieldTrack == 0 {
		t.Errorf("track change reported %b", d)
	}
}

func TestStatusDiffReportsOnlyKnownFields(t *testing.T) {
	prev := playing(10*time.Second, time.Minute)
	next := Status{Volume: 99, Known: FieldPosition, Position: 10 * time.Second, ObservedAt: t0}
	if d := prev.Diff(next, 0); d != 0 {
		t.Errorf("unknown volume reported %b", d)
	}
	if d := (Status{}).Diff(prev, time.Hour); d != FieldsAll {
		t.Errorf("first status reported %b, want every known field", d)
	}
}

func TestExpectationConsistent(t *testing.T) {
	e := Expectation{TrackID: "i.1", State: StatePlaying, Position: 10 * time.Second, At: t0}
	tol := 300 * time.Millisecond
	for _, tc := range []struct {
		id   string
		pos  time.Duration
		at   time.Time
		want bool
	}{
		{"i.1", 12 * time.Second, t0.Add(2 * time.Second), true},
		{"i.1", 12*time.Second + 250*time.Millisecond, t0.Add(2 * time.Second), true},
		{"i.1", 13 * time.Second, t0.Add(2 * time.Second), false},
		{"i.2", 12 * time.Second, t0.Add(2 * time.Second), false},
		{"i.1", 9 * time.Second, t0.Add(-time.Second), true},
	} {
		if got := e.Consistent(tc.id, tc.pos, tc.at, tol); got != tc.want {
			t.Errorf("Consistent(%s, %v, %v) = %v", tc.id, tc.pos, tc.at.Sub(t0), got)
		}
	}
	p := Expectation{TrackID: "i.1", State: StatePaused, Position: 10 * time.Second, At: t0}
	if !p.Consistent("i.1", 10*time.Second, t0.Add(time.Minute), tol) || p.Consistent("i.1", 11*time.Second, t0.Add(time.Second), tol) {
		t.Error("a paused expectation must not move")
	}
}

func TestItemRefIsZero(t *testing.T) {
	if !(ItemRef{}).IsZero() {
		t.Error("zero ref is not zero")
	}
	for _, r := range []ItemRef{{ID: "x"}, {Kind: KindSong}, {Origin: OriginLibrary}} {
		if r.IsZero() {
			t.Errorf("%+v is zero", r)
		}
	}
}
