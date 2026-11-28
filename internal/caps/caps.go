package caps

import "strings"

type Set uint32

const (
	Seek Set = 1 << iota
	Volume
	Shuffle
	Repeat
	Autoplay
	Play
	Enqueue
	Queue
	QueueHistory
	QueueEdit
	Library
	LibrarySections
	Catalog
	Browse
	RecentlyPlayed
	EditorialPlaylists
	Lyrics
	ArtworkBytes
	Watch
	Quality
	Rating
)

func names() [21]string {
	return [21]string{
		"seek", "volume", "shuffle", "repeat", "autoplay", "play", "enqueue", "queue", "queue-history", "queue-edit",
		"library", "library-sections", "catalog", "browse", "recently-played", "editorial-playlists", "lyrics",
		"artwork-bytes", "watch", "quality", "rating",
	}
}

func (s Set) Has(c Set) bool { return s&c == c }

func (s Set) Missing(need Set) Set { return need &^ s }

func (s Set) String() string {
	if s == 0 {
		return "none"
	}
	var b strings.Builder
	n := names()
	for i := range n {
		if s&(1<<i) == 0 {
			continue
		}
		if b.Len() > 0 {
			b.WriteByte('|')
		}
		b.WriteString(n[i])
	}
	if rest := s >> len(n); rest != 0 {
		if b.Len() > 0 {
			b.WriteByte('|')
		}
		b.WriteString("unknown")
	}
	return b.String()
}
