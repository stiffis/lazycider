package event

import "github.com/stiffis/lazycider/internal/music"

const (
	KindPlaybackChanged Kind = basePlayback + iota
	KindTrackChanged
	KindQueueChanged
	KindConnectionChanged
	KindControlFailed
	KindLaneChanged
)

type PlaybackChanged struct {
	Changed music.FieldMask
	Status  music.Status
}

type TrackChanged struct {
	From, To music.ItemRef
	Track    music.Track
}

type QueueChanged struct {
	Queue music.Queue
	Rev   uint64
}

type ConnectionChanged struct {
	Health  Health
	Backend string
}

type ControlFailed struct {
	Action string
	Err    error
}

type LaneChanged struct {
	Busy    bool
	Pending int
}

func (PlaybackChanged) Kind() Kind   { return KindPlaybackChanged }
func (TrackChanged) Kind() Kind      { return KindTrackChanged }
func (QueueChanged) Kind() Kind      { return KindQueueChanged }
func (ConnectionChanged) Kind() Kind { return KindConnectionChanged }
func (ControlFailed) Kind() Kind     { return KindControlFailed }
func (LaneChanged) Kind() Kind       { return KindLaneChanged }
