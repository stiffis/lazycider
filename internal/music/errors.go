package music

import "errors"

var (
	ErrMissingTrack = errors.New("missing track id")
	ErrNoLyrics     = errors.New("no lyrics")
)
