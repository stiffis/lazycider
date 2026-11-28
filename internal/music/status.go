package music

import "time"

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
	Volume     int
	Shuffle    bool
	Repeat     RepeatMode
	Autoplay   bool
	Quality    Quality
	Known      FieldMask
	Inferred   FieldMask
}

func (s Status) PositionAt(t time.Time) time.Duration {
	pos := s.Position
	if s.State == StatePlaying && !s.ObservedAt.IsZero() {
		pos += max(0, t.Sub(s.ObservedAt))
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
		s.Position, s.ObservedAt = next.Position, next.ObservedAt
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
	differs(FieldPosition, drift > max(0, seekTol) || -drift > max(0, seekTol))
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
