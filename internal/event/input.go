package event

import "github.com/stiffis/lazycider/internal/intent"

const (
	KindRouteChanged Kind = baseInput + iota
	KindFocusChanged
	KindModeChanged
	KindKeysPending
)

type RouteChanged struct {
	Route               intent.Route
	Title               string
	CanBack, CanForward bool
}

type FocusChanged struct {
	Pane uint8
	Rev  uint64
}

type ModeChanged struct{ Mode uint8 }

type KeysPending struct{ Text string }

func (RouteChanged) Kind() Kind { return KindRouteChanged }
func (FocusChanged) Kind() Kind { return KindFocusChanged }
func (ModeChanged) Kind() Kind  { return KindModeChanged }
func (KeysPending) Kind() Kind  { return KindKeysPending }
