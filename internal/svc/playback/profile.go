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
	p := V1()
	p.Name = ProfileNormal
	return p
}

func Saver() Profile {
	p := V1()
	p.Name = ProfileSaver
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

func (p Profile) backoff(failures int) (time.Duration, bool) {
	if failures <= 0 || len(p.Backoff) == 0 {
		return 0, false
	}
	return p.Backoff[min(failures-1, len(p.Backoff)-1)], true
}

func (p Profile) jitter(d time.Duration, r float64) time.Duration {
	if p.Jitter <= 0 || d <= 0 {
		return d
	}
	return time.Duration(float64(d) * (1 + p.Jitter*(2*r-1)))
}
