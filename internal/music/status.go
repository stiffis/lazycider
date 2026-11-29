package music

import (
	"math"
	"time"
)

type State uint8

const (
	StateStopped State = iota
	StatePaused
	StatePlaying
)

type RepeatMode uint8

const (
	RepeatOff RepeatMode = iota
	RepeatOne
	RepeatAll
)

type FieldMask uint16

const (
	FieldTrack FieldMask = 1 << iota
	FieldPosition
	FieldState
	FieldVolume
	FieldShuffle
	FieldRepeat
	FieldAutoplay
	FieldQuality
	FieldsFast = FieldTrack | FieldPosition | FieldState | FieldShuffle | FieldRepeat | FieldQuality
	FieldsSlow = FieldVolume | FieldAutoplay
	FieldsAll  = FieldsFast | FieldsSlow
)

func (m FieldMask) has(f FieldMask) bool { return m&f == f }

type Quality struct {
	Label        string
	Codec        string
	BitrateKbps  int
	SampleRateHz int
	BitDepth     int
	Lossless     bool
}

type Status struct {
	Track      Track
	HasTrack   bool
	State      State
	Position   time.Duration
	Duration   time.Duration
	ObservedAt time.Time
	Rate       float64 // Media seconds per wall second. Zero uses the normal speed.
	Volume     int
	Shuffle    bool
	Repeat     RepeatMode
	Autoplay   bool
	Quality    Quality
	Known      FieldMask
	Inferred   FieldMask
}

func (s Status) PlaybackRate() float64 {
	if s.Rate == 0 || math.IsNaN(s.Rate) || math.IsInf(s.Rate, 0) {
		return 1
	}
	return s.Rate
}

// TimeAtPosition converts a media-time boundary to a wall-clock deadline.
func (s Status) TimeAtPosition(target time.Duration) (time.Time, bool) {
	if s.State != StatePlaying || s.ObservedAt.IsZero() || target < 0 || s.Duration > 0 && target > s.Duration {
		return time.Time{}, false
	}
	delay := math.Ceil(float64(target-s.Position) / s.PlaybackRate())
	if delay < 0 || delay >= float64(math.MaxInt64) {
		return time.Time{}, false
	}
	return s.ObservedAt.Add(time.Duration(delay)), true
}

func (s Status) PositionAt(t time.Time) time.Duration {
	pos := s.Position
	if s.State == StatePlaying && !s.ObservedAt.IsZero() {
		elapsed := max(0, t.Sub(s.ObservedAt))
		position := float64(pos) + float64(elapsed)*s.PlaybackRate()
		switch {
		case position <= 0:
			pos = 0
		case position >= float64(math.MaxInt64):
			pos = time.Duration(math.MaxInt64)
		default:
			pos = time.Duration(position)
		}
	}
	if s.Duration > 0 {
		pos = min(pos, s.Duration)
	}
	return max(0, pos)
}

func (s Status) Merge(next Status) Status {
	k := next.Known
	if k.has(FieldTrack) {
		s.Track, s.HasTrack, s.Duration = next.Track, next.HasTrack, next.Duration
	}
	if k.has(FieldPosition) {
		s.Position, s.ObservedAt, s.Rate = next.Position, next.ObservedAt, next.Rate
	}
	if k.has(FieldState) {
		s.State = next.State
	}
	if k.has(FieldVolume) {
		s.Volume = next.Volume
	}
	if k.has(FieldShuffle) {
		s.Shuffle = next.Shuffle
	}
	if k.has(FieldRepeat) {
		s.Repeat = next.Repeat
	}
	if k.has(FieldAutoplay) {
		s.Autoplay = next.Autoplay
	}
	if k.has(FieldQuality) {
		s.Quality = next.Quality
	}
	s.Inferred = s.Inferred&^k | next.Inferred&k
	s.Known |= k
	return s
}

func (s Status) Diff(next Status, seekTol time.Duration) FieldMask {
	var d FieldMask
	differs := func(f FieldMask, changed bool) {
		if next.Known.has(f) && (!s.Known.has(f) || changed) {
			d |= f
		}
	}
	differs(FieldTrack, s.Track != next.Track || s.HasTrack != next.HasTrack || s.Duration != next.Duration)
	differs(FieldState, s.State != next.State)
	differs(FieldVolume, s.Volume != next.Volume)
	differs(FieldShuffle, s.Shuffle != next.Shuffle)
	differs(FieldRepeat, s.Repeat != next.Repeat)
	differs(FieldAutoplay, s.Autoplay != next.Autoplay)
	differs(FieldQuality, s.Quality != next.Quality)
	drift := next.Position - s.PositionAt(next.ObservedAt)
	differs(FieldPosition, s.PlaybackRate() != next.PlaybackRate() || drift > max(0, seekTol) || -drift > max(0, seekTol))
	return d
}

type Expectation struct {
	TrackID  string
	State    State
	Position time.Duration
	At       time.Time
}

func (e Expectation) Consistent(trackID string, pos time.Duration, at time.Time, tol time.Duration) bool {
	if trackID != e.TrackID {
		return false
	}
	want := e.Position
	if e.State == StatePlaying {
		want += at.Sub(e.At)
	}
	drift := pos - want
	return drift <= tol && -drift <= tol
}
