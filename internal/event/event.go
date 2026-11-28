package event

import "time"

type Kind uint8

const KindCount Kind = 128

type Event interface{ Kind() Kind }

const (
	basePlayback Kind = 0
	baseLibrary  Kind = 16
	baseCatalog  Kind = 32
	baseLyrics   Kind = 48
	baseArt      Kind = 56
	baseApp      Kind = 64
	baseInput    Kind = 96
)

type Severity uint8

const (
	SevInfo Severity = iota
	SevSuccess
	SevWarn
	SevError
	SevBug
)

type Health struct {
	Connected     bool
	EverConnected bool
	Failures      int
	RetryAt       time.Time
}
