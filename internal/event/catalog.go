package event

import "github.com/stiffis/lazycider/internal/music"

const (
	KindSearchStarted Kind = baseCatalog + iota
	KindSearchLoaded
	KindDetailLoaded
	KindPreviewLoaded
	KindBrowseLoaded
)

type SearchStarted struct{ Query string }

type SearchLoaded struct {
	Query   string
	Results music.SearchResults
	Err     error
}

type DetailLoaded struct {
	Ref    music.ItemRef
	Detail music.Detail
	Err    error
}

type PreviewLoaded struct {
	Ref    music.ItemRef
	Detail music.Detail
	Err    error
}

type BrowseLoaded struct {
	Page music.BrowsePage
	Data music.Page
	Err  error
}

func (SearchStarted) Kind() Kind { return KindSearchStarted }
func (SearchLoaded) Kind() Kind  { return KindSearchLoaded }
func (DetailLoaded) Kind() Kind  { return KindDetailLoaded }
func (PreviewLoaded) Kind() Kind { return KindPreviewLoaded }
func (BrowseLoaded) Kind() Kind  { return KindBrowseLoaded }
