package cider

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stiffis/lazycider/internal/artwork"
)

func liveClient(t *testing.T) *Client {
	t.Helper()
	if os.Getenv("LAZYCIDER_LIVE_TEST") != "1" {
		t.Skip("set LAZYCIDER_LIVE_TEST=1 to test a running Cider")
	}
	useLiveEnvironment(t)
	return NewFromEnv()
}

func TestLiveReadAPI(t *testing.T) {
	c := liveClient(t)
	np, err := c.NowPlaying(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("now-playing: track_present=%v duration_ms=%d", np.TrackID != "", np.DurationMS)
	t.Run("playing", func(t *testing.T) {
		v, err := c.IsPlaying(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("playing=%v", v)
	})
	t.Run("volume", func(t *testing.T) {
		v, err := c.VolumePercent(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("volume=%d%%", v)
	})
	t.Run("autoplay", func(t *testing.T) {
		v, err := c.Autoplay(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("autoplay=%v", v)
	})
	t.Run("storefront", func(t *testing.T) {
		v, err := c.discoverStorefront(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := normalizeStorefront(v); !ok {
			t.Fatalf("discovered storefront %q is not two letters", v)
		}
		t.Logf("storefront=%s", v)
	})
	t.Run("queue", func(t *testing.T) {
		tracks, index, err := c.QueueTracks(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("queue_tracks=%d current_index=%d", len(tracks), index)
	})
	t.Run("library", func(t *testing.T) {
		playlists, err := c.ListLibraryPlaylists(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("playlists=%d", len(playlists))
		if len(playlists) == 0 {
			return
		}
		tracks, err := c.ListPlaylistTracks(context.Background(), playlists[0].ID)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("first_playlist_tracks=%d", len(tracks))
	})
	t.Run("search", func(t *testing.T) {
		result, err := c.SearchAll(context.Background(), "Daft Punk", 3)
		if err != nil {
			t.Fatal(err)
		}
		for _, kind := range []string{"songs", "artists", "albums", "playlists"} {
			t.Logf("%s=%d", kind, len(result[kind]))
			if (kind == "albums" || kind == "artists") && len(result[kind]) > 0 {
				d, err := c.SearchDetail(context.Background(), kind, result[kind][0].ID)
				if err != nil {
					t.Fatal(err)
				}
				t.Logf("%s_detail_title=%q tracks=%d artwork=%v", kind, d.Title, len(d.Tracks), d.ArtworkURL != "")
				if len(d.Tracks) == 0 {
					t.Errorf("%s detail returned no playable songs", kind)
				}
			}
		}
	})
	t.Run("lyrics", func(t *testing.T) {
		if np.TrackID == "" {
			t.Skip("no current track")
		}
		doc, err := c.LyricsDocument(context.Background(), np.TrackID)
		if err != nil {
			t.Logf("lyrics provider unavailable: %v", err)
			return
		}
		if strings.TrimSpace(doc.Text) == "" {
			t.Fatal("empty successful lyrics response")
		}
		t.Logf("lyrics_source=%s characters=%d synced_cues=%d", doc.Source, len([]rune(doc.Text)), len(doc.Lines))
	})
}

func TestLiveReversibleControls(t *testing.T) {
	c := liveClient(t)
	if os.Getenv("LAZYCIDER_LIVE_CONTROLS") != "1" {
		t.Skip("set LAZYCIDER_LIVE_CONTROLS=1 to exercise reversible controls")
	}
	originalVolumeBody, _, err := c.doGET("/api/v1/playback/volume")
	if err != nil {
		t.Fatal(err)
	}
	var originalVolume struct {
		Volume json.RawMessage `json:"volume"`
	}
	if err := json.Unmarshal(originalVolumeBody, &originalVolume); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, _, err := c.doPOSTJSON("/api/v1/playback/volume", map[string]any{"volume": originalVolume.Volume}); err != nil {
			t.Errorf("RESTORE INITIAL VOLUME FAILED: %v", err)
		}
	})
	np, err := c.NowPlaying(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if np.TrackID == "" {
		tracks, _, err := c.QueueTracks(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if len(tracks) != 0 {
			t.Skip("stopped queue is nonempty; preserving it")
		}
		playlists, err := c.ListLibraryPlaylists(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if len(playlists) == 0 {
			t.Skip("no library playlist for playback test")
		}
		songs, err := c.ListPlaylistTracks(context.Background(), playlists[0].ID)
		if err != nil {
			t.Fatal(err)
		}
		if len(songs) == 0 {
			t.Skip("first playlist is empty")
		}
		t.Cleanup(func() {
			if _, _, err := c.doPOSTJSON("/api/v1/playback/stop", map[string]any{}); err != nil {
				t.Errorf("RESTORE STOP FAILED: %v", err)
			}
			if err := c.ClearQueue(context.Background()); err != nil {
				t.Errorf("RESTORE EMPTY QUEUE FAILED: %v", err)
			}
		})
		if err := c.PlayItem(context.Background(), songs[0].Type, songs[0].ID); err != nil {
			t.Fatal(err)
		}
		if err := waitLive(func() (bool, error) { v, err := c.NowPlaying(context.Background()); return v.TrackID != "", err }); err != nil {
			t.Fatal("library song playback: ", err)
		}
		t.Log("library-songs play-item produced a current track")
	}
	t.Run("playback-metadata", func(t *testing.T) {
		np, err := c.NowPlaying(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("track=%q artist=%q duration_ms=%d", np.Track, np.Artist, np.DurationMS)
		if np.DurationMS <= 0 {
			t.Error("missing track duration")
		}
		if np.ArtworkURL == "" {
			t.Log("current track has no artwork")
		} else {
			t.Setenv("XDG_CACHE_HOME", t.TempDir())
			store, err := artwork.NewStore(artwork.StoreOptions{})
			if err != nil {
				t.Fatal(err)
			}
			store.SetBackendOrigin(NewAdapter(c, nil).Info())
			img, err := store.Load(t.Context(), artRef(np.ArtworkURL), 600, nil)
			if err != nil {
				t.Error("artwork: ", err)
			} else {
				t.Logf("artwork=%dx%d", img.W, img.H)
			}
		}
		doc, err := c.LyricsDocument(context.Background(), np.TrackID)
		if err != nil {
			t.Logf("lyrics unavailable: %v", err)
		} else {
			t.Logf("lyrics_source=%s characters=%d", doc.Source, len([]rune(doc.Text)))
		}
	})
	t.Run("volume", func(t *testing.T) {
		body, _, err := c.doGET("/api/v1/playback/volume")
		if err != nil {
			t.Fatal(err)
		}
		var before struct {
			Volume json.RawMessage `json:"volume"`
		}
		if err := json.Unmarshal(body, &before); err != nil {
			t.Fatal(err)
		}
		original, err := c.VolumePercent(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		target := max(0, original-1)
		t.Cleanup(func() {
			if _, _, err := c.doPOSTJSON("/api/v1/playback/volume", map[string]any{"volume": before.Volume}); err != nil {
				t.Errorf("RESTORE VOLUME FAILED: %v", err)
			}
		})
		if err := c.SetVolumePercent(context.Background(), target); err != nil {
			t.Fatal(err)
		}
		if err := waitLive(func() (bool, error) { v, err := c.VolumePercent(context.Background()); return v == target, err }); err != nil {
			t.Fatal(err)
		}
		if _, _, err := c.doPOSTJSON("/api/v1/playback/volume", map[string]any{"volume": before.Volume}); err != nil {
			t.Fatal(err)
		}
		if err := waitLive(func() (bool, error) { v, err := c.VolumePercent(context.Background()); return v == original, err }); err != nil {
			t.Fatal(err)
		}
		t.Logf("volume %d -> %d -> %d verified", original, target, original)
	})
	t.Run("playpause", func(t *testing.T) {
		np, err := c.NowPlaying(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if np.TrackID == "" {
			t.Skip("no track to pause/resume")
		}
		wasPlaying, err := c.IsPlaying(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		restore := "/api/v1/playback/pause"
		if wasPlaying {
			restore = "/api/v1/playback/play"
		}
		t.Cleanup(func() {
			if _, _, err := c.doPOSTJSON(restore, map[string]any{}); err != nil {
				t.Errorf("RESTORE PLAYBACK FAILED: %v", err)
			}
		})
		if err := c.PlayPause(context.Background()); err != nil {
			t.Fatal(err)
		}
		if err := waitLive(func() (bool, error) { v, err := c.IsPlaying(context.Background()); return v != wasPlaying, err }); err != nil {
			t.Fatal(err)
		}
		if _, _, err := c.doPOSTJSON(restore, map[string]any{}); err != nil {
			t.Fatal(err)
		}
		if err := waitLive(func() (bool, error) { v, err := c.IsPlaying(context.Background()); return v == wasPlaying, err }); err != nil {
			t.Fatal(err)
		}
		t.Logf("playpause toggled and restored to playing=%v", wasPlaying)
	})
}

func waitLive(check func() (bool, error)) error {
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		ok, err := check()
		if err != nil {
			return err
		}
		if ok {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return fmt.Errorf("Cider did not reach the expected state within 4 seconds")
}

type positionSample struct {
	at  time.Duration
	pos time.Duration
}

func TestLiveStatusGranularity(t *testing.T) {
	c := liveClient(t)
	playing, err := c.IsPlaying(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !playing {
		t.Skip("start playback in Cider to measure position granularity")
	}
	const fastestPoll = 900 * time.Millisecond
	start := time.Now()
	var samples []positionSample
	var track string
	var changes []time.Duration
	for time.Since(start) < 10*time.Second {
		before := time.Since(start)
		np, err := c.NowPlaying(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		at := before + (time.Since(start)-before)/2
		if track == "" {
			track = np.TrackID
		}
		if np.TrackID != track || np.TrackID == "" {
			break
		}
		s := positionSample{at: at, pos: time.Duration(np.CurrentSec * float64(time.Second))}
		if n := len(samples); n > 0 && s.pos != samples[n-1].pos {
			changes = append(changes, s.at)
		}
		samples = append(samples, s)
		time.Sleep(100 * time.Millisecond)
	}
	if len(samples) < 20 {
		t.Skipf("only %d samples before the track changed", len(samples))
	}
	var step time.Duration
	for i := 1; i < len(changes); i++ {
		step = max(step, changes[i]-changes[i-1])
	}
	var noise time.Duration
	pairs := 0
	for i := range samples {
		for j := i + 1; j < len(samples); j++ {
			gap := samples[j].at - samples[i].at
			if gap < fastestPoll {
				continue
			}
			if gap > 1100*time.Millisecond {
				break
			}
			pairs++
			d := (samples[j].pos - samples[i].pos) - gap
			noise = max(noise, d, -d)
		}
	}
	room := fastestPoll - noise
	t.Logf("samples=%d position_updates=%d slowest_update=%s pairs=%d playing_noise=%s pause_drift_at_fastest_poll>=%s infer_tolerance=%s", len(samples), len(changes), step, pairs, noise, fastestPoll, inferTol)
	if pairs == 0 {
		t.Fatal("no sample pairs one poll apart")
	}
	if noise >= room {
		t.Errorf("playing noise %s leaves no tolerance that separates playback from a pause one poll later", noise)
	}
	if inferTol < noise || inferTol >= room {
		t.Errorf("infer tolerance %s is outside the measured safe window [%s, %s)", inferTol, noise, room)
	}
}
