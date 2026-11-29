package cider

type playerResponse struct {
	TrackID      string
	Track        string
	Artist       string
	Album        string
	ArtworkURL   string
	DurationMS   int64
	CurrentSec   float64
	RemainingSec float64
	ShuffleMode  int
	RepeatMode   int
}

type apiPlaylist struct {
	ArtworkURL string
	ID         string
	Name       string
	URL        string
}

type apiTrack struct {
	Type       string
	ID         string
	Title      string
	Artist     string
	Album      string
	URL        string
	DurationMS int64
}

type searchHit struct {
	ID         string
	Type       string
	Title      string
	Artist     string
	Album      string
	ArtworkURL string
	URL        string
	DurationMS int64
}

type searchDetail struct {
	Type        string
	Title       string
	Subtitle    string
	Description string
	ArtworkURL  string
	Tracks      []apiTrack
}
