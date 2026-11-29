package playback

import (
	"time"

	"github.com/stiffis/lazycider/internal/music"
)

type Profile struct {
	Name         string
	Playing      time.Duration
	Paused       time.Duration
	Stopped      time.Duration
	Stretch      time.Duration
	StretchPause time.Duration
	StretchAfter int
	Slow         time.Duration
	SlowStopped  time.Duration
	QueueVisible time.Duration
	Backoff      []time.Duration
	Jitter       float64
	SeekTol      time.Duration
	PosTol       time.Duration
	EndWake      time.Duration
	FrameCap     time.Duration
	ProbeTimeout time.Duration
}

const (
	ProfileV1     = "v1"
	ProfileNormal = "normal"
	ProfileSaver  = "saver"
	quietInput    = 30 * time.Second
)

const (
	PollFloor    = 500 * time.Millisecond
	PollCeiling  = time.Minute
	QueueFloor   = 3 * time.Second
	SlowFloor    = 3 * time.Second
	FrameFloor   = 100 * time.Millisecond
	BackoffCeil  = 5 * time.Minute
	ProbeFloor   = 500 * time.Millisecond
	ProbeCeiling = 8 * time.Second
	JitterCeil   = 0.5
	maxBackoff   = 16
)

func V1() Profile {
	return Profile{
		Name:         ProfileV1,
		Playing:      time.Second,
		Paused:       time.Second,
		Stopped:      time.Second,
		QueueVisible: 3 * time.Second,
		ProbeTimeout: 8 * time.Second,
	}
}

func Normal() Profile {
	return Profile{
		Name:         ProfileNormal,
		Playing:      time.Second,
		Paused:       3 * time.Second,
		Stopped:      10 * time.Second,
		Stretch:      2 * time.Second,
		StretchPause: 5 * time.Second,
		StretchAfter: 30,
		Slow:         10 * time.Second,
		SlowStopped:  10 * time.Second,
		QueueVisible: 15 * time.Second,
		Backoff:      []time.Duration{time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second, 16 * time.Second, 30 * time.Second},
		Jitter:       0.1,
		SeekTol:      500 * time.Millisecond,
		PosTol:       600 * time.Millisecond,
		EndWake:      250 * time.Millisecond,
		FrameCap:     200 * time.Millisecond,
		ProbeTimeout: 3 * time.Second,
	}
}

func Saver() Profile {
	return Profile{
		Name:         ProfileSaver,
		Playing:      3 * time.Second,
		Paused:       10 * time.Second,
		Stopped:      15 * time.Second,
		Stretch:      5 * time.Second,
		StretchPause: 10 * time.Second,
		StretchAfter: 30,
		Slow:         30 * time.Second,
		SlowStopped:  30 * time.Second,
		QueueVisible: time.Minute,
		Backoff:      []time.Duration{2 * time.Second, 4 * time.Second, 8 * time.Second, 16 * time.Second, 32 * time.Second, time.Minute},
		Jitter:       0.1,
		SeekTol:      500 * time.Millisecond,
		PosTol:       600 * time.Millisecond,
		EndWake:      250 * time.Millisecond,
		FrameCap:     500 * time.Millisecond,
		ProbeTimeout: 3 * time.Second,
	}
}

func ByName(name string) (Profile, bool) {
	switch name {
	case ProfileNormal:
		return Normal(), true
	case ProfileSaver:
		return Saver(), true
	case ProfileV1:
		return V1(), true
	}
	return Profile{}, false
}

func clampDur(d, lo, hi time.Duration) time.Duration {
	return max(lo, min(hi, d))
}

func clampOptional(d, lo, hi time.Duration) time.Duration {
	if d <= 0 {
		return 0
	}
	return clampDur(d, lo, hi)
}

func (p Profile) Clamped() Profile {
	p.Playing = clampDur(p.Playing, PollFloor, PollCeiling)
	p.Paused = clampDur(p.Paused, PollFloor, PollCeiling)
	p.Stopped = clampDur(p.Stopped, PollFloor, PollCeiling)
	p.Stretch = clampOptional(p.Stretch, PollFloor, PollCeiling)
	p.StretchPause = clampOptional(p.StretchPause, PollFloor, PollCeiling)
	p.StretchAfter = max(0, p.StretchAfter)
	p.Slow = clampOptional(p.Slow, SlowFloor, PollCeiling)
	p.SlowStopped = clampOptional(p.SlowStopped, SlowFloor, PollCeiling)
	p.QueueVisible = clampDur(p.QueueVisible, QueueFloor, PollCeiling)
	if len(p.Backoff) > maxBackoff {
		p.Backoff = p.Backoff[:maxBackoff]
	}
	if len(p.Backoff) > 0 {
		steps := make([]time.Duration, len(p.Backoff))
		for i, d := range p.Backoff {
			steps[i] = clampDur(d, PollFloor, BackoffCeil)
		}
		p.Backoff = steps
	}
	p.Jitter = max(0, min(JitterCeil, p.Jitter))
	p.SeekTol = max(0, p.SeekTol)
	p.PosTol = max(0, p.PosTol)
	p.EndWake = max(0, p.EndWake)
	p.FrameCap = clampOptional(p.FrameCap, FrameFloor, PollCeiling)
	p.ProbeTimeout = clampDur(p.ProbeTimeout, ProbeFloor, ProbeCeiling)
	return p
}

func (p Profile) base(st music.State) time.Duration {
	switch st {
	case music.StatePlaying:
		return p.Playing
	case music.StatePaused:
		return p.Paused
	}
	return p.Stopped
}

func (p Profile) stretched(st music.State) time.Duration {
	if st == music.StatePlaying {
		return p.Stretch
	}
	return p.StretchPause
}

func (p Profile) slow(hasTrack bool) time.Duration {
	if hasTrack {
		return p.Slow
	}
	return p.SlowStopped
}

func (p Profile) backoff(step int) (time.Duration, bool) {
	if step <= 0 || len(p.Backoff) == 0 {
		return 0, false
	}
	return p.Backoff[min(step-1, len(p.Backoff)-1)], true
}

func (p Profile) jitter(d time.Duration, r float64) time.Duration {
	if p.Jitter <= 0 || d <= 0 {
		return d
	}
	r = max(0, min(1, r))
	return time.Duration(float64(d) * (1 + p.Jitter*(2*r-1)))
}
