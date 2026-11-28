package intent

import (
	"time"

	"github.com/stiffis/lazycider/internal/config"
	"github.com/stiffis/lazycider/internal/music"
)

type Intent interface{ intent() }

type PageID uint8

const (
	PageHome PageID = iota
	PageNew
	PageRadio
	PageRecentlyAdded
	PageSongs
	PageAlbums
	PageArtists
	PageAppleMusicPlaylists
	PagePlaylist
	PageAlbum
	PageArtist
	PageSearch
	PageSettings
	PageRecentlyPlayed
	PageCount
)

type Route struct {
	Page  PageID
	Ref   music.ItemRef
	Query string
}

type RightMode uint8

const (
	RightClosed RightMode = iota
	RightLyrics
	RightUpNext
)

type Op uint8

const (
	OpPlayPause Op = iota
	OpNext
	OpPrevious
	OpVolume
	OpSetVolume
	OpToggleShuffle
	OpCycleRepeat
	OpToggleAutoplay
	OpSeek
	OpSeekBy
	OpQueueRemove
	OpQueueMove
	OpQueueClear
)

type Transport struct {
	Op              Op
	N, Delta, Value int
	Pos             time.Duration
}

type Play struct{ Req music.PlayRequest }

type Enqueue struct {
	Refs []music.ItemRef
	Next bool
}

type QueueEdit struct {
	Op          Op
	From, To, N int
}

type Open struct{ Route Route }

type Back struct{ N int }

type Forward struct{ N int }

type Search struct{ Text string }

type Preview struct{ Ref music.ItemRef }

type LoadMore struct {
	Route Route
	Token music.PageToken
}

type ShowRight struct{ Mode RightMode }

type SetConfig struct{ Patch config.Patch }

type Pin struct {
	Ref  music.ItemRef
	Mark rune
	On   bool
}

type Yank struct {
	Items     []music.ItemRef
	Register  rune
	Clipboard bool
}

type ArtReq struct {
	Token uint16
	Ref   music.ArtworkRef
	Px    int
}

type WantArt struct{ Reqs []ArtReq }

type DropArt struct{ Tokens []uint16 }

type RefreshLyrics struct{}

type Refresh struct{}

type Undo struct{ N int }

type Redo struct{ N int }

type Quit struct{ Force, Save bool }

func (Transport) intent()     {}
func (Play) intent()          {}
func (Enqueue) intent()       {}
func (QueueEdit) intent()     {}
func (Open) intent()          {}
func (Back) intent()          {}
func (Forward) intent()       {}
func (Search) intent()        {}
func (Preview) intent()       {}
func (LoadMore) intent()      {}
func (ShowRight) intent()     {}
func (SetConfig) intent()     {}
func (Pin) intent()           {}
func (Yank) intent()          {}
func (WantArt) intent()       {}
func (DropArt) intent()       {}
func (RefreshLyrics) intent() {}
func (Refresh) intent()       {}
func (Undo) intent()          {}
func (Redo) intent()          {}
func (Quit) intent()          {}
