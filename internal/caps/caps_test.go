package caps

import "testing"

func TestSetHasAndMissing(t *testing.T) {
	s := Seek | Volume | Queue
	if !s.Has(Seek) || !s.Has(Seek|Queue) || s.Has(Seek|Catalog) || !s.Has(0) {
		t.Fatal("Has")
	}
	if got := s.Missing(Seek | Catalog | Lyrics); got != Catalog|Lyrics {
		t.Fatalf("Missing = %v", got)
	}
	if s.Missing(Seek) != 0 {
		t.Fatal("Missing reports a present bit")
	}
}

func TestSetString(t *testing.T) {
	for s, want := range map[Set]string{
		0:                     "none",
		Seek:                  "seek",
		Volume | Rating:       "volume|rating",
		Queue | QueueHistory:  "queue|queue-history",
		Rating << 1:           "unknown",
		Rating<<1 | Lyrics:    "lyrics|unknown",
		EditorialPlaylists:    "editorial-playlists",
		ArtworkBytes | Watch:  "artwork-bytes|watch",
		LibrarySections:       "library-sections",
		RecentlyPlayed | Play: "play|recently-played",
	} {
		if got := s.String(); got != want {
			t.Errorf("%d.String() = %q, want %q", uint32(s), got, want)
		}
	}
	if Rating != 1<<20 {
		t.Fatalf("Rating = %d, the name table is out of step", Rating)
	}
}
