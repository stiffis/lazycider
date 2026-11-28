package svc

import (
	tea "github.com/charmbracelet/bubbletea"

	"github.com/stiffis/lazycider/internal/event"
)

type ID uint8

const (
	Playback ID = iota + 1
	Library
	Catalog
	Lyrics
	Art
	Settings
	Persist
	Count
)

type Addressed interface{ To() ID }

type Out struct {
	Cmd    tea.Cmd
	Events []event.Event
}

type Service interface {
	ID() ID
	Start() Out
	Handle(m Addressed) Out
	OnEvent(e event.Event) Out
	Stop()
}
