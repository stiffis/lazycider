package music

type Section uint8

const (
	SectionRecentlyAdded Section = iota
	SectionAlbums
	SectionArtists
)

type BrowsePage uint8

const (
	BrowseHome BrowsePage = iota
	BrowseNew
	BrowseRadio
	BrowseAppleMusicPlaylists
)

type Shelf struct {
	ID    string
	Title string
	Items []Item
	Next  PageToken
}

type Page struct {
	Kind    BrowsePage
	Shelves []Shelf
}

type SearchQuery struct {
	Text  string
	Limit int
	Kinds []Kind
	Scope Origin
}

type SearchResults struct {
	Songs     []Track
	Artists   []Item
	Albums    []Item
	Playlists []Item
}

type Detail struct {
	Ref      ItemRef
	Title    string
	Subtitle string
	WebURL   string
	Art      ArtworkRef
	Quality  Quality
	Tracks   []Track
	Shelves  []Shelf
	Next     PageToken
}

type Change struct {
	Fields  FieldMask
	Queue   bool
	Library bool
	Caps    bool
}
