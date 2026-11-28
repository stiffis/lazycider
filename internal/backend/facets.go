package backend

import (
	"context"
	"io"
	"time"

	"github.com/stiffis/lazycider/internal/caps"
	"github.com/stiffis/lazycider/internal/music"
)

type Facets struct {
	Player   Player
	Volume   Volume
	Seeker   Seeker
	Modes    Modes
	Autoplay Autoplayer
	Starter  Starter
	Enqueuer Enqueuer
	Queue    QueueReader
	QueueEd  QueueEditor
	Library  Library
	Sections LibraryBrowser
	Catalog  Catalog
	Browse   Browser
	History  History
	Lyrics   LyricsSource
	Artwork  ArtworkSource
	Rater    Rater
	Watch    Watcher
}

func (f Facets) Caps() caps.Set {
	var s caps.Set
	add := func(present bool, c caps.Set) {
		if present {
			s |= c
		}
	}
	add(f.Player != nil, caps.Quality)
	add(f.Volume != nil, caps.Volume)
	add(f.Seeker != nil, caps.Seek)
	add(f.Modes != nil, caps.Shuffle|caps.Repeat)
	add(f.Autoplay != nil, caps.Autoplay)
	add(f.Starter != nil, caps.Play)
	add(f.Enqueuer != nil, caps.Enqueue)
	add(f.Queue != nil, caps.Queue|caps.QueueHistory)
	add(f.QueueEd != nil, caps.QueueEdit)
	add(f.Library != nil, caps.Library|caps.EditorialPlaylists)
	add(f.Sections != nil, caps.LibrarySections)
	add(f.Catalog != nil, caps.Catalog)
	add(f.Browse != nil, caps.Browse)
	add(f.History != nil, caps.RecentlyPlayed)
	add(f.Lyrics != nil, caps.Lyrics)
	add(f.Artwork != nil, caps.ArtworkBytes)
	add(f.Rater != nil, caps.Rating)
	add(f.Watch != nil, caps.Watch)
	return s
}

type Player interface {
	Status(ctx context.Context, req StatusRequest) (music.Status, error)
	PlayPause(ctx context.Context) error
	Next(ctx context.Context) error
	Previous(ctx context.Context) error
}

type Volume interface {
	AdjustVolume(ctx context.Context, delta int) (int, error)
	SetVolume(ctx context.Context, percent int) (int, error)
}

type Seeker interface {
	Seek(ctx context.Context, pos time.Duration) error
}

type Modes interface {
	ToggleShuffle(ctx context.Context) error
	CycleRepeat(ctx context.Context) error
}

type Autoplayer interface {
	ToggleAutoplay(ctx context.Context) error
}

type Starter interface {
	Play(ctx context.Context, req music.PlayRequest) error
	CanPlay(ref music.ItemRef) bool
}

type Enqueuer interface {
	PlayNext(ctx context.Context, refs []music.ItemRef) error
	PlayLater(ctx context.Context, refs []music.ItemRef) error
	Clear(ctx context.Context) error
}

type QueueReader interface {
	Queue(ctx context.Context) (music.Queue, error)
}

type QueueEditor interface {
	Remove(ctx context.Context, index int) error
	Move(ctx context.Context, from, to int) error
}

type Library interface {
	Playlists(ctx context.Context) ([]music.Playlist, error)
	Tracks(ctx context.Context, container music.ItemRef, page music.PageToken) (music.TrackPage, error)
}

type LibraryBrowser interface {
	Songs(ctx context.Context, page music.PageToken) (music.TrackPage, error)
	Section(ctx context.Context, s music.Section, page music.PageToken) (music.ItemPage, error)
}

type Catalog interface {
	Search(ctx context.Context, q music.SearchQuery) (music.SearchResults, error)
	Detail(ctx context.Context, ref music.ItemRef) (music.Detail, error)
}

type Browser interface {
	Browse(ctx context.Context, p music.BrowsePage) (music.Page, error)
	Pages() []music.BrowsePage
}

type History interface {
	RecentlyPlayed(ctx context.Context, limit int) ([]music.Item, error)
}

type LyricsSource interface {
	Lyrics(ctx context.Context, t music.Track) (music.Lyrics, error)
}

type ArtworkSource interface {
	Artwork(ctx context.Context, ref music.ArtworkRef, px int) (io.ReadCloser, error)
}

type Rater interface {
	Rate(ctx context.Context, ref music.ItemRef, rating int) error
	AddToLibrary(ctx context.Context, ref music.ItemRef) error
}

type Watcher interface {
	Watch(ctx context.Context) (<-chan music.Change, error)
}

func WithReadOnly(f Facets) Facets {
	f.Volume, f.Seeker, f.Modes, f.Autoplay = nil, nil, nil, nil
	f.Starter, f.Enqueuer, f.QueueEd, f.Rater = nil, nil, nil, nil
	return f
}
