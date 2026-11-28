package cider

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

func runV3RequestedPath(t *testing.T, r *http.Request) string {
	t.Helper()
	var payload struct {
		Path string `json:"path"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		t.Fatal(err)
	}
	return payload.Path
}

type mockTransport func(*http.Request) (*http.Response, error)

func (f mockTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func reply(code int, body string) *http.Response {
	return &http.Response{StatusCode: code, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}
}

func TestAuthenticationForCider318AndLegacyOverride(t *testing.T) {
	for _, header := range []string{"apptoken", "apitoken"} {
		t.Run(header, func(t *testing.T) {
			t.Setenv("CIDER_API_TOKEN", "fake-token")
			t.Setenv("CIDER_API_TOKEN_HEADER", header)
			t.Setenv("CIDER_API_BASE", "https://cider.test")
			c := NewFromEnv()
			c.http.Transport = mockTransport(func(r *http.Request) (*http.Response, error) {
				if r.Header.Get(header) != "fake-token" {
					t.Fatalf("missing %s", header)
				}
				other := "apitoken"
				if header == other {
					other = "apptoken"
				}
				if r.Header.Get(other) != "" {
					t.Fatal("sent both authentication variants")
				}
				return reply(200, `{}`), nil
			})
			if _, _, err := c.doGET("/api/v1/playback/active"); err != nil {
				t.Fatal(err)
			}
			if err := c.PlayPause(context.Background()); err != nil {
				t.Fatal(err)
			}
			var page amPage
			if _, err := c.runV3(context.Background(), "/v1/me/library/playlists", &page); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestRedirectsKeepTokenOnOriginalOrigin(t *testing.T) {
	for _, dest := range []string{"https://other.test/result", "http://cider.test/result", "https://cider.test/result"} {
		t.Run(dest, func(t *testing.T) {
			c := New("https://cider.test", "fake-token")
			calls := 0
			c.http.Transport = mockTransport(func(r *http.Request) (*http.Response, error) {
				calls++
				if calls == 1 {
					resp := reply(302, "")
					resp.Header.Set("Location", dest)
					return resp, nil
				}
				if r.URL.String() != "https://cider.test/result" {
					t.Fatalf("token sent to %s", r.URL)
				}
				if r.Header.Get("apptoken") != "fake-token" {
					t.Fatal("same-origin redirect lost authentication")
				}
				return reply(200, `{}`), nil
			})
			_, _, err := c.doGET("/start")
			if dest == "https://cider.test/result" {
				if err != nil || calls != 2 {
					t.Fatalf("same-origin redirect failed: %v", err)
				}
			} else if err == nil || calls != 1 {
				t.Fatal("unsafe redirect was followed")
			}
		})
	}
}

func TestResponseSizeBound(t *testing.T) {
	c := New("http://cider.test", "")
	body := `{"info":null,"pad":"` + strings.Repeat("x", maxPlaybackBody) + `"}`
	c.http.Transport = mockTransport(func(*http.Request) (*http.Response, error) { return reply(200, body), nil })
	if _, err := c.NowPlaying(context.Background()); err == nil || !strings.Contains(err.Error(), "64 KiB") {
		t.Fatalf("oversized playback body: %v", err)
	}
	c.http.Transport = mockTransport(func(*http.Request) (*http.Response, error) { return reply(200, `{"info":null}`), nil })
	if _, err := c.NowPlaying(context.Background()); err != nil {
		t.Fatalf("normal response rejected: %v", err)
	}
}

func TestVolumeFormatsAndValidation(t *testing.T) {
	for _, tc := range []struct {
		body  string
		want  int
		valid bool
	}{{`{"volume":0.25}`, 25, true}, {`{"volume":"0.8"}`, 80, true}, {`{"volume":0}`, 0, true}, {`{}`, 0, false}, {`{"volume":null}`, 0, false}, {`{"volume":2}`, 0, false}, {`{"volume":"NaN"}`, 0, false}} {
		t.Run(tc.body, func(t *testing.T) {
			c := New("http://cider.test", "")
			c.http.Transport = mockTransport(func(*http.Request) (*http.Response, error) { return reply(200, tc.body), nil })
			got, err := c.VolumePercent(context.Background())
			if (err == nil) != tc.valid || (tc.valid && got != tc.want) {
				t.Fatalf("got %d, %v", got, err)
			}
		})
	}
}

func TestVolumeWritesNumberAndDoesNotRetryMutation(t *testing.T) {
	c := New("http://cider.test", "")
	calls := 0
	c.http.Transport = mockTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		b, _ := io.ReadAll(r.Body)
		if string(b) != `{"volume":0.85}` {
			t.Fatalf("wrong volume payload: %s", b)
		}
		return reply(500, `{}`), nil
	})
	if c.SetVolumePercent(context.Background(), 85) == nil || calls != 1 {
		t.Fatal("failed volume mutation was retried")
	}
}

func TestLyricsPreserveRepeatedLines(t *testing.T) {
	got := parseLyricsText([]byte(`{"lyrics":[{"text":"Chorus"},{"text":"Verse"},{"text":"Chorus"}]}`))
	if got != "Chorus\nVerse\nChorus" {
		t.Fatalf("lost refrain: %q", got)
	}
}

func TestPlayItemPreservesLibraryType(t *testing.T) {
	c := New("http://cider.test", "")
	c.http.Transport = mockTransport(func(r *http.Request) (*http.Response, error) {
		b, _ := io.ReadAll(r.Body)
		if string(b) != `{"id":"i.library","type":"library-songs"}` {
			return nil, fmt.Errorf("wrong payload: %s", b)
		}
		return reply(200, `{}`), nil
	})
	if err := c.PlayItem(context.Background(), "library-songs", "i.library"); err != nil {
		t.Fatal(err)
	}
}

func TestCatalogSearchAndDetailsPreserveArtworkAndPlayableTracks(t *testing.T) {
	c := New("http://cider.test", "")
	c.http.Transport = mockTransport(func(r *http.Request) (*http.Response, error) {
		path := runV3RequestedPath(t, r)
		switch {
		case strings.Contains(path, "/v1/me/library/search"):
			return reply(200, `{"data":{"results":{"library-songs":{"data":[]}}}}`), nil
		case strings.Contains(path, "/search?"):
			return reply(200, `{"data":{"results":{"songs":{"data":[]},"artists":{"data":[{"id":"artist-1","type":"artists","attributes":{"name":"Artist One","artwork":{"url":"https://img.test/artist/{w}x{h}.{f}"}}}]},"albums":{"data":[{"id":"album-1","type":"albums","attributes":{"name":"Album One","artistName":"Artist One","artwork":{"url":"https://img.test/album/{w}x{h}.{f}"}}}]},"playlists":{"data":[]}}}}`), nil
		case strings.Contains(path, "/albums/album-1/tracks"):
			return reply(200, `{"data":{"data":[{"id":"song-1","type":"songs","attributes":{"name":"First Song","artistName":"Artist One","durationInMillis":185000}}]}}`), nil
		case strings.Contains(path, "/albums/album-1"):
			return reply(200, `{"data":{"data":[{"id":"album-1","attributes":{"name":"Album One","artistName":"Artist One","artwork":{"url":"https://img.test/detail/{w}x{h}.{f}"}}}]}}`), nil
		default:
			return reply(500, path), nil
		}
	})

	results, err := c.SearchAll(context.Background(), "Artist One", 5)
	if err != nil {
		t.Fatal(err)
	}
	if got := results["albums"][0].ArtworkURL; got != "https://img.test/album/600x600.jpg" {
		t.Fatalf("album search artwork=%q", got)
	}
	if got := results["artists"][0].ArtworkURL; got != "https://img.test/artist/600x600.jpg" {
		t.Fatalf("artist search artwork=%q", got)
	}

	detail, err := c.SearchDetail(context.Background(), "albums", "album-1")
	if err != nil {
		t.Fatal(err)
	}
	if detail.ArtworkURL != "https://img.test/detail/600x600.jpg" || detail.Title != "Album One" {
		t.Fatalf("album detail metadata=%+v", detail)
	}
	if len(detail.Tracks) != 1 || detail.Tracks[0].ID != "song-1" || detail.Tracks[0].Type != "songs" {
		t.Fatalf("album detail tracks=%+v", detail.Tracks)
	}
}

func TestArtistDetailReturnsArtworkGenreAndTopSongs(t *testing.T) {
	c := New("http://cider.test", "")
	c.setStorefront("us")
	calls := 0
	c.http.Transport = mockTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		path := runV3RequestedPath(t, r)
		if strings.Contains(path, "/view/top-songs") {
			return reply(200, `{"data":{"data":[{"id":"top-1","type":"songs","attributes":{"name":"Top Song","artistName":"Artist One"}}],"next":"/v1/catalog/us/artists/artist-1/view/top-songs?offset=25"}}`), nil
		}
		return reply(200, `{"data":{"data":[{"id":"artist-1","attributes":{"name":"Artist One","genreNames":["Rock"],"artwork":{"url":"https://img.test/artist/{w}x{h}.{f}"}}}]}}`), nil
	})
	detail, err := c.SearchDetail(context.Background(), "artists", "artist-1")
	if err != nil {
		t.Fatal(err)
	}
	if detail.Title != "Artist One" || detail.Subtitle != "Rock" || detail.ArtworkURL != "https://img.test/artist/600x600.jpg" {
		t.Fatalf("artist metadata=%+v", detail)
	}
	if len(detail.Tracks) != 1 || detail.Tracks[0].ID != "top-1" {
		t.Fatalf("artist top songs=%+v", detail.Tracks)
	}
	if calls != 2 {
		t.Fatalf("artist top songs followed extra pages: calls=%d", calls)
	}
}

func TestPlaylistTracksFollowPaginationAndPreserveTypes(t *testing.T) {
	c := New("http://cider.test", "")
	calls := 0
	c.http.Transport = mockTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if calls == 1 {
			return reply(200, `{"data":{"data":[{"id":"i.one","type":"library-songs","attributes":{"name":"One"}}],"next":"/v1/me/library/playlists/p/tracks?offset=1"}}`), nil
		}
		b, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(b), "offset=1") {
			t.Fatalf("did not follow next: %s", b)
		}
		return reply(200, `{"data":{"data":[{"id":"i.two","type":"library-songs","attributes":{"name":"Two"}}]}}`), nil
	})
	tracks, err := c.ListPlaylistTracks(context.Background(), "p")
	if err != nil || len(tracks) != 2 || tracks[1].ID != "i.two" || tracks[0].Type != "library-songs" {
		t.Fatalf("%+v %v", tracks, err)
	}
}

func TestPaginationRejectsCyclesAndEmptyLibraryIsValid(t *testing.T) {
	c := New("http://cider.test", "")
	c.http.Transport = mockTransport(func(*http.Request) (*http.Response, error) {
		return reply(200, `{"data":{"data":[],"next":"/v1/me/library/playlists?limit=100"}}`), nil
	})
	if _, err := c.ListLibraryPlaylists(context.Background()); err == nil {
		t.Fatal("pagination cycle accepted")
	}
	c.http.Transport = mockTransport(func(*http.Request) (*http.Response, error) { return reply(200, `{"data":{"data":[]}}`), nil })
	p, err := c.ListLibraryPlaylists(context.Background())
	if err != nil || len(p) != 0 {
		t.Fatalf("empty library rejected: %v", err)
	}
}

func TestTransientCiderBridgeResponseIsRetried(t *testing.T) {
	c := New("http://cider.test", "")
	calls := 0
	c.http.Transport = mockTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if calls == 1 {
			return reply(200, `{"status":"ok","info":0.5}`), nil
		}
		return reply(200, `{"status":"ok","info":{"name":"Current","playParams":{"id":"song"}}}`), nil
	})
	np, err := c.NowPlaying(context.Background())
	if err != nil || calls != 2 || np.TrackID != "song" {
		t.Fatalf("calls=%d track=%q err=%v", calls, np.TrackID, err)
	}
}

func TestWrongBooleanBridgeResponseDoesNotBecomeFalse(t *testing.T) {
	c := New("http://cider.test", "")
	calls := 0
	c.http.Transport = mockTransport(func(*http.Request) (*http.Response, error) { calls++; return reply(200, `{"is_playing":0.5}`), nil })
	if _, err := c.IsPlaying(context.Background()); err == nil || calls != 3 {
		t.Fatal("invalid bridge value silently became paused")
	}
}
