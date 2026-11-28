package music

import "time"

type Track struct {
	Ref      ItemRef
	Title    string
	Artist   string
	Album    string
	Genre    string
	Duration time.Duration
	Art      ArtworkRef
	Playable bool
}

type Item struct {
	Ref      ItemRef
	Title    string
	Subtitle string
	Art      ArtworkRef
}

type Playlist struct {
	Ref       ItemRef
	Name      string
	Curator   string
	Art       ArtworkRef
	Editorial bool
}
