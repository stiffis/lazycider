package music

type NowPlaying struct {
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

type LegacyPlaylist struct {
	ArtworkURL string
	ID         string
	Name       string
	URL        string
}

type LegacyTrack struct {
	Type       string
	ID         string
	Title      string
	Artist     string
	Album      string
	URL        string
	DurationMS int64
}

type SearchResult struct {
	ID         string
	Type       string
	Title      string
	Artist     string
	Album      string
	ArtworkURL string
	URL        string
	DurationMS int64
}

type SearchDetail struct {
	Type        string
	Title       string
	Subtitle    string
	Description string
	ArtworkURL  string
	Tracks      []LegacyTrack
}
