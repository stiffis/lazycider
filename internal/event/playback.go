package event

import (
	"errors"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/i18n"
	"github.com/stiffis/lazycider/internal/music"
)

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
	Action  string
	Err     error
	Backend string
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

const (
	KindQueueFailed Kind = KindLaneChanged + 1 + iota
	KindControlDone
)

type QueueFailed struct{ Err error }

type ControlDone struct {
	Action string
	Ref    music.ItemRef
}

func (QueueFailed) Kind() Kind { return KindQueueFailed }
func (ControlDone) Kind() Kind { return KindControlDone }

const NoticeTTL = 4 * time.Second

func LaneOverflowNotice() Notice {
	return Notice{Source: "playback", Severity: SevWarn, Key: i18n.CoreTooManyCommands, TTL: NoticeTTL}
}

const MaxNoticeRunes = 256

func CapNotice(s string) string {
	if utf8.RuneCountInString(s) <= MaxNoticeRunes {
		return s
	}
	n := 0
	for i := range s {
		if n == MaxNoticeRunes-1 {
			return s[:i] + "…"
		}
		n++
	}
	return s
}

func ErrKindOf(err error) (backend.ErrKind, int) {
	var be *backend.Error
	switch {
	case err == nil:
		return backend.KindUnknown, 0
	case errors.As(err, &be):
		return be.Kind, be.Status
	case errors.Is(err, backend.ErrBusy):
		return backend.KindBusy, 0
	case errors.Is(err, backend.ErrUnsupported):
		return backend.KindUnsupported, 0
	case errors.Is(err, backend.ErrUnauthorized):
		return backend.KindAuth, 0
	case errors.Is(err, backend.ErrDisconnected):
		return backend.KindUnreachable, 0
	}
	return backend.KindUnknown, 0
}

func kindMessage(kind backend.ErrKind, status int, name, action string) (i18n.Key, []string) {
	switch kind {
	case backend.KindAuth:
		code := "401"
		if status != 0 {
			code = strconv.Itoa(status)
		}
		return i18n.PlaybackAuthRejected, []string{name, code}
	case backend.KindUnreachable:
		return i18n.PlaybackUnreachable, []string{name}
	case backend.KindTimeout:
		return i18n.PlaybackTimeout, []string{name}
	case backend.KindBusy:
		return i18n.PlaybackBusy, []string{name}
	case backend.KindUnsupported:
		return i18n.PlaybackUnsupported, []string{name, action}
	case backend.KindRateLimited:
		return i18n.PlaybackRateLimited, []string{name}
	case backend.KindNotFound:
		return i18n.PlaybackNotFound, []string{name}
	case backend.KindProtocol:
		return i18n.PlaybackProtocol, []string{name}
	}
	return i18n.PlaybackControlFailed, []string{name, action}
}

func backendName(name string) string {
	if name == "" {
		return "backend"
	}
	return name
}

func (e ControlFailed) Message() (i18n.Key, []string) {
	kind, status := ErrKindOf(e.Err)
	return kindMessage(kind, status, backendName(e.Backend), e.Action)
}

func (e ConnectionChanged) Message() (i18n.Key, []string, bool) {
	if e.Health.Connected || e.Health.Failures < 2 {
		return 0, nil, false
	}
	return i18n.PlaybackRetrying, []string{backendName(e.Backend)}, true
}

func Text(c *i18n.Catalog, k i18n.Key, args []string) string {
	return CapNotice(c.F(k, args...))
}
