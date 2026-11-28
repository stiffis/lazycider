package tui_test

import (
	"fmt"
	"strings"
	"testing"
)

type contentCheck struct {
	scenario string
	frame    string
	check    func(frame string) error
}

func containsAll(want ...string) func(string) error {
	return func(frame string) error {
		for _, w := range want {
			if !strings.Contains(frame, w) {
				return fmt.Errorf("missing %q", w)
			}
		}
		return nil
	}
}

func lineWithAll(want ...string) func(string) error {
	return func(frame string) error {
		for _, line := range strings.Split(frame, "\n") {
			if containsAll(want...)(line) == nil {
				return nil
			}
		}
		return fmt.Errorf("no line has all of %q", want)
	}
}

func prefixRunes(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		r = r[:n]
	}
	return string(r)
}

func playlistPrefixes() []string {
	out := make([]string, 0, len(playlistNames))
	for _, n := range playlistNames {
		out = append(out, prefixRunes(n, 6))
	}
	return out
}

func both(checks ...func(string) error) func(string) error {
	return func(frame string) error {
		for _, c := range checks {
			if err := c(frame); err != nil {
				return err
			}
		}
		return nil
	}
}

var contentChecks = []contentCheck{
	{"startup", "playlists loaded", containsAll(playlistPrefixes()...)},
	{"playlist_open", "playlist opened, PLAY selected", both(
		containsAll(playlistNames[0], fmt.Sprintf("%d tracks", playlistTrackCount(nowPlayingList)), "PLAY"),
		lineWithAll("▶", trackTitle(nowPlayingList, nowPlayingIndex)),
	)},
	{"selection", "G", lineWithAll(fmt.Sprint(playlistTrackCount(nowPlayingList)), trackTitle(nowPlayingList, playlistTrackCount(nowPlayingList)))},
	{"search", "grouped results", containsAll("Search · tokyo", "Songs (5)", "Artists (2)", "Albums (2)", "Playlists (2)",
		"Tokyo Nights", "Tokyo Drift", "東京事変", "教育", "Tokyo Essentials")},
	{"album_detail", "album detail", both(
		containsAll(append([]string{catalogAlbums[0].name, catalogAlbums[0].artist}, catalogAlbums[0].tracks...)...),
		lineWithAll("12", catalogAlbums[0].tracks[11]),
	)},
	{"lyrics_synced", "synced lyrics at fixed position", lineWithAll("›", lyricPhrases[8])},
	{"queue", "queue focused, second row selected", containsAll("Up Next · 11", trackTitle(nowPlayingList, nowPlayingIndex+1))},
	{"command", "colon q", containsAll(":q")},
}

func TestContentScenarios(t *testing.T) {
	for _, v := range variants {
		for _, cc := range contentChecks {
			t.Run(variantName(v, "%s", cc.scenario), func(t *testing.T) {
				be := startLoopbackCider(t)
				found := false
				playVariant(t, be, v, scenarioByName(cc.scenario), 200, 60, func(label, view string) {
					if label != cc.frame {
						return
					}
					found = true
					if err := cc.check(plain(view)); err != nil {
						t.Errorf("frame %q: %v\n%s", label, err, plain(view))
					}
				})
				if !found {
					t.Fatalf("scenario %s has no frame %q", cc.scenario, cc.frame)
				}
			})
		}
	}
}

func TestContentCoversEveryScenario(t *testing.T) {
	covered := map[string]bool{}
	for _, cc := range contentChecks {
		covered[cc.scenario] = true
	}
	for _, sc := range scenarios {
		if !covered[sc.name] {
			t.Errorf("scenario %s has no content check", sc.name)
		}
	}
}
