package event

import "github.com/stiffis/lazycider/internal/intent"

const (
	KindRouteChanged Kind = baseInput + iota
	KindFocusChanged
	KindModeChanged
	KindKeysPending
	KindPromptChanged
	KindListSearch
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

type PromptChanged struct {
	Open   bool
	Prefix rune
	Value  string
	Cursor int
	Masked bool
	Items  []string
	Sel    int
}

type ListSearch struct {
	Pattern  string
	Backward bool
	Pane     uint8
}

func (RouteChanged) Kind() Kind  { return KindRouteChanged }
func (FocusChanged) Kind() Kind  { return KindFocusChanged }
func (ModeChanged) Kind() Kind   { return KindModeChanged }
func (KeysPending) Kind() Kind   { return KindKeysPending }
func (PromptChanged) Kind() Kind { return KindPromptChanged }
func (ListSearch) Kind() Kind    { return KindListSearch }
