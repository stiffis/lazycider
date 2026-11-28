package tui

import (
	"context"
	"fmt"
	"image"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"
	"github.com/stiffis/lazycider/internal/artwork"
	"github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/backend/cider"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/svc/playback"
	"time"
)

func readyModel() Model {
	m := NewModelWithClient(cider.New("https://cider.test", "test-token"))
	m.stateLoaded = true
	m.width, m.height = 120, 40
	return m
}

func key(s string) tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)} }

func TestSearchSelectionStaysVisible(t *testing.T) {
	m := readyModel()
	m.searchActive = true
	for i := 0; i < 70; i++ {
		m.centerSongs = append(m.centerSongs, centerSongRow{ID: fmt.Sprint(i), Title: fmt.Sprint(i), Kind: "songs"})
	}
	for _, k := range []tea.KeyMsg{key("G"), key("k"), key("j")} {
		next, _ := m.Update(k)
		m = next.(Model)
		top, _ := centerSearchPaneHeights(m.layoutInfo().panelHeight - 3)
		if m.centerSelected < m.centerTop || m.centerSelected >= m.centerTop+top-2 {
			t.Fatalf("selection %d outside viewport at %d (%d rows)", m.centerSelected, m.centerTop, top-2)
		}
	}
}

func TestAlbumSearchResultOpensPlayableTrackPageAndReturnsToSearch(t *testing.T) {
	var requestPath, requestBody string
	mockHTTP(t, func(r *http.Request) (*http.Response, error) {
		requestPath = r.URL.Path
		b, _ := io.ReadAll(r.Body)
		requestBody = string(b)
		return jsonReply(`{}`), nil
	})
	m := readyModel()
	m.searchActive = true
	m.searchQuery = "album one"
	albumRow := centerSongRow{ID: "album-1", Kind: "albums", Title: "Album One", Artist: "Artist One"}
	m.searchSections = []searchSection{{Title: "Albums (1)", Expanded: true, Songs: []centerSongRow{albumRow}}}
	m.rebuildCenterFromSearch()
	m.centerSelected = 1
	m.centerTop = 0
	m.focus = PanelCenter

	next, command := m.Update(key("l"))
	m = next.(Model)
	if command == nil || !m.catalogDetailActive || !m.catalogDetailLoading || m.catalogDetailID != "album-1" {
		t.Fatalf("l did not open album page: active=%v loading=%v id=%q", m.catalogDetailActive, m.catalogDetailLoading, m.catalogDetailID)
	}

	next, _ = m.Update(searchDetailLoadedMsg{
		kind: "albums", id: "album-1",
		detail: music.SearchDetail{Type: "albums", Title: "Album One", Subtitle: "Artist One", Tracks: []music.LegacyTrack{
			{ID: "song-1", Type: "songs", Title: "First Song", Artist: "Artist One", DurationMS: 185000},
			{ID: "song-2", Type: "songs", Title: "Second Song", Artist: "Artist One", DurationMS: 201000},
		}},
	})
	m = next.(Model)
	if m.catalogDetailLoading || len(m.centerSongs) != 2 || m.centerSongs[0].ID != "song-1" || m.centerTitle != "Album · Album One" {
		t.Fatalf("album tracks were not installed: title=%q rows=%+v", m.centerTitle, m.centerSongs)
	}
	view := ansi.Strip(m.renderCenterPanel(80, 38))
	for _, want := range []string{"ALBUM", "Album One", "Artist One", "First Song", "h / Esc  back"} {
		if !strings.Contains(view, want) {
			t.Fatalf("album page missing %q: %q", want, view)
		}
	}

	next, play := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(Model)
	if play == nil {
		t.Fatal("Enter on album song did not create playback request")
	}
	play()
	if requestPath != "/api/v1/playback/play-item" || requestBody != `{"id":"song-1","type":"songs"}` {
		t.Fatalf("album song playback sent %s %s", requestPath, requestBody)
	}

	next, _ = m.Update(key("h"))
	m = next.(Model)
	if m.catalogDetailActive || !m.searchResultsVisible() || m.centerSelected != 1 || m.centerSongs[1].ID != "album-1" {
		t.Fatalf("return did not restore search selection: active=%v selected=%d rows=%+v", m.catalogDetailActive, m.centerSelected, m.centerSongs)
	}
}

func TestArtistDetailUsesTopSongsAndIgnoresLateArtwork(t *testing.T) {
	m := readyModel()
	m.searchActive = true
	m.beginCatalogDetail(centerSongRow{ID: "artist-1", Kind: "artists", Title: "Artist One"})
	next, _ := m.Update(searchDetailLoadedMsg{kind: "artists", id: "artist-1", detail: music.SearchDetail{
		Type: "artists", Title: "Artist One", Subtitle: "Rock", Tracks: []music.LegacyTrack{{ID: "top-1", Type: "songs", Title: "Top Song"}},
	}})
	m = next.(Model)
	if m.centerTitle != "Top songs · Artist One" || m.centerSongs[0].ID != "top-1" {
		t.Fatalf("artist top songs not shown: title=%q rows=%+v", m.centerTitle, m.centerSongs)
	}
	view := ansi.Strip(m.renderCenterPanel(80, 38))
	if !strings.Contains(view, "ARTIST") || !strings.Contains(view, "Rock") || !strings.Contains(view, "Top Song") {
		t.Fatalf("artist page incomplete: %q", view)
	}

	m.catalogDetailArtURL = "current"
	next, _ = m.Update(catalogDetailArtLoadedMsg{kind: "artists", id: "old-artist", url: "old", display: &artwork.Display{Image: image.NewRGBA(image.Rect(0, 0, 1, 1))}})
	if next.(Model).catalogDetailArt != nil {
		t.Fatal("late artwork from another artist was accepted")
	}
}

func TestLateResponsesAreDiscarded(t *testing.T) {
	for _, area := range []string{"center", "detail", "lyrics", "playback", "cover", "queue"} {
		t.Run(area, func(t *testing.T) {
			m := readyModel()
			old := m.request(area, func() tea.Msg { return searchSongsLoadedMsg{query: "old"} })
			m.request(area, func() tea.Msg { return nil })
			next, cmd := m.Update(old())
			if next.(Model).searchQuery == "old" || cmd != nil {
				t.Fatal("obsolete response was applied")
			}
		})
	}
}

func TestOldPlaylistCannotOverwriteNewSelection(t *testing.T) {
	m := readyModel()
	m.activePlaylistID = "B"
	m.activePlaylistName = "B"
	m.centerTitle = "Playlist · B"
	next, _ := m.Update(playlistTracksLoadedMsg{id: "A", name: "A", songs: []centerSongRow{{ID: "A1"}}})
	if next.(Model).centerSongs[0].ID == "A1" {
		t.Fatal("old playlist overwrote B")
	}
}

func TestLyricsFollowPlaybackAndIgnoreOldTrack(t *testing.T) {
	m := readyModel()
	m.trackID = "old"
	m.lyricsTrackID = "old"
	m.lyricsText = "Old lyrics"
	m.rightPanelMode = RightPanelLyrics
	next, _ := m.Update(playItemResultMsg{trackID: "new"})
	m = next.(Model)
	next, _ = m.Update(playbackLoadedMsg{trackID: "new", track: "New", valid: true})
	m = next.(Model)
	if m.lyricsText != "" || m.lyricsTrackID != "new" || !m.inFlight["lyrics"] {
		t.Fatal("new playback did not request new lyrics")
	}
	next, _ = m.Update(lyricsLoadedMsg{trackID: "old", text: "Late old lyrics"})
	m = next.(Model)
	if m.lyricsText != "" {
		t.Fatal("old lyrics were accepted")
	}
	next, _ = m.Update(lyricsLoadedMsg{trackID: "new", text: "New lyrics"})
	m = next.(Model)
	if m.lyricsText != "New lyrics" {
		t.Fatal("current lyrics were ignored")
	}
}

func TestSyncedLyricsAdvanceAndPauseWithPlayback(t *testing.T) {
	m := readyModel()
	m.trackID, m.lyricsTrackID = "song", "song"
	m.rightPanelMode = RightPanelLyrics
	m.ciderConnected, m.playing, m.lyricsFollow = true, true, true
	m.positionSec = 2
	m.positionAt = time.Unix(100, 0)
	m.animationAt = time.Unix(102, 0)
	m.lyricsDocument = music.ParseLyrics("[00:01.00]First\n[00:03.00]Second\n[00:06.00]Third", "LRCLIB")
	view := m.renderLyrics(30, 9)
	if !strings.Contains(view, "› Second") || !strings.Contains(view, "Third") {
		t.Fatalf("karaoke did not select current phrase: %q", view)
	}
	m.playing = false
	m.animationAt = time.Unix(110, 0)
	if got := m.playbackPosition(m.animationAt); got != 2 {
		t.Fatalf("paused lyrics advanced to %.2f", got)
	}
}

func TestSyncedLyricsKeepAdvancingWhenPlaybackPollIsLate(t *testing.T) {
	m := readyModel()
	m.playing = true
	m.positionSec = 5
	m.positionAt = time.Unix(100, 0)
	if got := m.playbackPosition(time.Unix(115, 0)); got != 20 {
		t.Fatalf("lyrics froze at %.2fs while playback kept running", got)
	}
}

func TestCoverDoesNotChangePlaybackOrConnection(t *testing.T) {
	m := readyModel()
	m.trackID = "current"
	m.track = "Current"
	m.ciderConnected = true
	next, _ := m.Update(coverLoadedMsg{trackID: "old", track: "Old", coverPath: "old.img"})
	m = next.(Model)
	if m.track != "Current" || m.coverPath != "" {
		t.Fatal("stale cover changed playback")
	}
	next, _ = m.Update(coverLoadedMsg{trackID: "current", err: fmt.Errorf("image download failed")})
	if !next.(Model).ciderConnected {
		t.Fatal("artwork failure marked API disconnected")
	}
}

func TestTransientPlaybackFailureKeepsTheCurrentView(t *testing.T) {
	m := readyModel()
	m.ciderConnected, m.playing = true, true
	m.trackID, m.track = "current", "Current"
	for attempt := 1; attempt <= 2; attempt++ {
		next, _ := m.Update(playbackLoadedMsg{err: context.DeadlineExceeded})
		m = next.(Model)
		if !m.ciderConnected || !m.playing || m.track != "Current" {
			t.Fatal("a transient timeout cleared the current playback view")
		}
		if strings.Contains(m.statusError, "context deadline exceeded") {
			t.Fatal("raw transport error leaked into the status bar")
		}
		if attempt == 1 && m.statusError != "" {
			t.Fatal("a single transient timeout flashed an error")
		}
	}
	if !strings.Contains(m.statusError, "retrying") {
		t.Fatal("repeated failures did not produce a useful status")
	}
	next, _ := m.Update(playbackLoadedMsg{trackID: "current", track: "Current", playing: true, playingKnown: true})
	m = next.(Model)
	if m.playbackFailures != 0 || m.statusError != "" {
		t.Fatal("successful retry did not clear the transient status")
	}
}

func TestQueueRendersTracksAndKeepsScroll(t *testing.T) {
	m := readyModel()
	m.focus = PanelRight
	for i := 0; i < 60; i++ {
		m.upNext = append(m.upNext, upNextRow{ID: fmt.Sprint(i), Title: fmt.Sprintf("Track-%d", i)})
	}
	m.upNextSelected = 30
	m.upNextTop = 25
	next, _ := m.Update(queueLoadedMsg{items: m.upNext})
	m = next.(Model)
	if m.upNextSelected != 30 || m.upNextTop != 25 {
		t.Fatal("queue poll reset navigation")
	}
	if !strings.Contains(m.renderRightPanel(40, 40, 10, 30), "Track-30") {
		t.Fatal("selected queue track is not rendered")
	}
}

func TestViewFitsTerminal(t *testing.T) {
	for _, kitty := range []bool{false, true} {
		t.Run(fmt.Sprint(kitty), func(t *testing.T) {
			t.Setenv("KITTY_WINDOW_ID", "")
			t.Setenv("TERM", "xterm-256color")
			if kitty {
				t.Setenv("KITTY_WINDOW_ID", "test")
			}
			for _, size := range [][2]int{{1, 1}, {20, 5}, {60, 12}, {80, 24}, {120, 24}, {120, 40}} {
				for _, mode := range []string{"playlist", "search", "catalog-detail"} {
					m := readyModel()
					m.width, m.height = size[0], size[1]
					switch mode {
					case "search":
						m.searchActive = true
					case "catalog-detail":
						m.searchActive = true
						m.catalogDetailActive = true
						m.catalogDetailKind = "albums"
						m.catalogDetailTitle = "A long album title"
						m.catalogDetailSubtitle = "An artist"
						m.centerSongs = make([]centerSongRow, 40)
					default:
						m.activePlaylistID = "playlist"
						m.activePlaylistName = "A long playlist name"
						m.playlistLoading = false
						m.centerSongs = make([]centerSongRow, 40)
					}
					m.track = strings.Repeat("Long title ", 40)
					v := m.View()
					if lipgloss.Width(v) > m.width || lipgloss.Height(v) > m.height {
						t.Fatalf("size %v mode %s: view is %dx%d", size, mode, lipgloss.Width(v), lipgloss.Height(v))
					}
				}
			}
		})
	}
}

func TestRightPanelUsesTheCompactLayout(t *testing.T) {
	m := readyModel()
	l := m.layoutInfo()
	if l.rightWidth != 27 || l.centerWidth != 69 {
		t.Fatalf("120-column layout is left=%d center=%d right=%d", l.leftWidth, l.centerWidth, l.rightWidth)
	}
}

func TestPlaybackControlsRenderBelowProgress(t *testing.T) {
	m := readyModel()
	m.track, m.artist, m.album = "Song", "Artist", "Album"
	m.current, m.total, m.progress = "0:42", "4:28", .25
	view := ansi.Strip(m.renderNowPlaying(60))
	progress := strings.Index(view, "0:42")
	controls := strings.Index(view, "◀◀")
	if progress < 0 || controls < progress {
		t.Fatalf("controls are not below progress: %q", view)
	}
}

func TestSelectedPlayingRowKeepsHighlightAcrossItsTitle(t *testing.T) {
	oldProfile := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.ANSI256)
	t.Cleanup(func() { lipgloss.SetColorProfile(oldProfile) })

	m := readyModel()
	m.activePlaylistID = "playlist"
	m.centerSongs = []centerSongRow{{ID: "playing", Kind: "library-songs", Title: "Unique selected title", Artist: "Artist"}}
	m.centerSelected = 0
	m.trackID = "playing"
	m.focus = PanelCenter

	for _, rawLine := range strings.Split(m.renderCenterPanel(70, 38), "\n") {
		plain := ansi.Strip(rawLine)
		titleAt := strings.Index(plain, "Unique selected title")
		if titleAt < 0 {
			continue
		}
		rawTitleAt := strings.Index(rawLine, "Unique selected title")
		if rawTitleAt < 0 {
			t.Fatal("selected title disappeared from styled row")
		}
		if strings.Contains(rawLine[:rawTitleAt], "\x1b[0m") {
			t.Fatalf("playing marker reset the row highlight before its title: %q", rawLine)
		}
		return
	}
	t.Fatal("selected playing row was not rendered")
}

func TestPlaylistPlayButtonIsNavigableAndPlaysWholePlaylist(t *testing.T) {
	var path, body string
	mockHTTP(t, func(r *http.Request) (*http.Response, error) {
		path = r.URL.Path
		b, _ := io.ReadAll(r.Body)
		body = string(b)
		return jsonReply(`{}`), nil
	})

	m := readyModel()
	m.activePlaylistID = "playlist-42"
	m.activePlaylistName = "Favorites"
	m.centerSongs = []centerSongRow{{ID: "song-1", Kind: "library-songs", Title: "One"}}
	m.centerSelected = 0
	m.focus = PanelCenter

	next, _ := m.Update(key("k"))
	m = next.(Model)
	if !m.heroSelected {
		t.Fatal("k did not move from the first track to PLAY")
	}
	label := ansi.Strip(m.renderPlaylistHero(60, 10))
	if !strings.Contains(label, "PLAY") || strings.Contains(label, "PLAY SELECTED") {
		t.Fatalf("unexpected button label: %q", label)
	}
	next, _ = m.Update(key("j"))
	m = next.(Model)
	if m.heroSelected || m.centerSelected != 0 {
		t.Fatal("j did not move from PLAY to the first track")
	}
	next, _ = m.Update(key("k"))
	m = next.(Model)
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(Model)
	if cmd == nil {
		t.Fatal("Enter on PLAY did not issue a playback command")
	}
	cmd()
	if path != "/api/v1/playback/play-item" || body != `{"id":"playlist-42","type":"library-playlists"}` {
		t.Fatalf("playlist playback sent %s %s", path, body)
	}
}

func TestPlaybackWithoutDurationStillAnchorsKaraokeClock(t *testing.T) {
	mockHTTP(t, func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/api/v1/playback/now-playing":
			return jsonReply(`{"info":{"name":"Song","currentPlaybackTime":12,"playParams":{"id":"song"}}}`), nil
		case "/api/v1/playback/autoplay":
			return jsonReply(`{"value":false}`), nil
		case "/api/v1/playback/is-playing":
			return jsonReply(`{"is_playing":true}`), nil
		case "/api/v1/playback/volume":
			return jsonReply(`{"volume":0.5}`), nil
		default:
			return jsonReply(`{}`), nil
		}
	})
	m := readyModel()
	st, err := m.facets.Player.Status(context.Background(), backend.StatusRequest{Want: music.FieldsAll})
	if err != nil {
		t.Fatal(err)
	}
	msg := playbackLoaded(st)
	if !msg.valid || msg.currentSec != 12 || msg.totalSec != 0 || msg.total != "--:--" {
		t.Fatalf("duration-less playback did not preserve position: %+v", msg)
	}
}

func TestExitSavesInEveryInputMode(t *testing.T) {
	for _, state := range []State{StateNormal, StateSearch, StateCommand} {
		t.Run(fmt.Sprint(state), func(t *testing.T) {
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			m := readyModel()
			m.state = state
			m.activePlaylistID = "playlist"
			_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
			if cmd == nil {
				t.Fatal("Ctrl+C ignored")
			}
			next, quit := m.Update(cmd())
			_ = next
			if quit == nil {
				t.Fatal("exit did not complete")
			}
			if _, ok := quit().(tea.QuitMsg); !ok {
				t.Fatal("not a quit command")
			}
			st, err := loadPersistedState()
			if err != nil || st.ActivePlaylistID != "playlist" {
				t.Fatalf("state not saved: %+v %v", st, err)
			}
		})
	}
	t.Run("colon-q", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		m := readyModel()
		m.state = StateCommand
		m.cmdInput = ":q"
		_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
		m.Update(cmd())
		if _, err := loadPersistedState(); err != nil {
			t.Fatal(err)
		}
	})
}

func TestStartupReadsStateBeforeNetworkAndNeverOverwritesEarly(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if err := savePersistedState(persistedState{ActivePlaylistID: "saved"}); err != nil {
		t.Fatal(err)
	}
	m := NewModel()
	if _, ok := m.Init()().(appStateLoadedMsg); !ok {
		t.Fatal("Init starts work before state load")
	}
	next, cmd := m.Update(playlistsLoadedMsg{playlists: []music.LegacyPlaylist{{ID: "x", Name: "X"}}})
	m = next.(Model)
	if cmd != nil {
		t.Fatal("playlist arrival scheduled an early write")
	}
	if m.saveStateCmd() != nil {
		t.Fatal("save permitted before load")
	}
	st, _ := loadPersistedState()
	if st.ActivePlaylistID != "saved" {
		t.Fatal("state overwritten")
	}
}

func TestDuplicatePlaylistNamesKeepTheirIDs(t *testing.T) {
	m := readyModel()
	next, _ := m.Update(playlistsLoadedMsg{playlists: []music.LegacyPlaylist{{ID: "A", Name: "Same"}, {ID: "B", Name: "Same"}}})
	m = next.(Model)
	for i, id := range []string{"A", "B"} {
		m.leftSelected = i + 1
		m.openPlaylist()
		if m.activePlaylistID != id {
			t.Fatalf("row %d resolved to %q", i, m.activePlaylistID)
		}
	}
}

func TestFirstRunFocusesFirstPlaylist(t *testing.T) {
	m := readyModel()
	next, _ := m.Update(playlistsLoadedMsg{playlists: []music.LegacyPlaylist{{ID: "first", Name: "First"}}})
	m = next.(Model)
	if m.focus != PanelLeft || m.leftSelected != 1 {
		t.Fatalf("first playlist is not ready to open: focus=%v selection=%d", m.focus, m.leftSelected)
	}
}

type testTransport func(*http.Request) (*http.Response, error)

func (f testTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func mockHTTP(t *testing.T, f testTransport) {
	t.Helper()
	old := http.DefaultTransport
	http.DefaultTransport = f
	t.Cleanup(func() { http.DefaultTransport = old })
}
func jsonReply(body string) *http.Response {
	return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}
}

func TestNextAndPreviousUseCiderQueueWhileBrowsing(t *testing.T) {
	var path string
	mockHTTP(t, func(r *http.Request) (*http.Response, error) { path = r.URL.Path; return jsonReply(`{}`), nil })
	for _, k := range []string{"n", "p"} {
		m := readyModel()
		m.trackID = "current"
		m.searchActive = true
		m.centerSongs = []centerSongRow{{ID: "artist", Kind: "artists"}}
		_, cmd := m.Update(key(k))
		cmd()
		want := "/api/v1/playback/next"
		if k == "p" {
			want = "/api/v1/playback/previous"
		}
		if path != want {
			t.Fatalf("sent %s instead of %s", path, want)
		}
	}
}

func TestControlsExecuteInOrderAndVolumeUsesActualValue(t *testing.T) {
	volume := 0.20
	var writes []string
	mockHTTP(t, func(r *http.Request) (*http.Response, error) {
		if r.Method == http.MethodGet {
			return jsonReply(fmt.Sprintf(`{"volume":%f}`, volume)), nil
		}
		b, _ := io.ReadAll(r.Body)
		writes = append(writes, string(b))
		volume += 0.05
		return jsonReply(`{}`), nil
	})
	m := readyModel()
	first := m.do(playback.Action{Kind: playback.ActVolume, Delta: 5})
	second := m.do(playback.Action{Kind: playback.ActVolume, Delta: 5})
	if second != nil || len(writes) != 0 {
		t.Fatal("queued command ran early")
	}
	next, batch := m.Update(first())
	m = next.(Model)
	if len(writes) != 1 || writes[0] != `{"volume":0.25}` {
		t.Fatalf("first write: %v", writes)
	}
	m.Update(batch())
	if len(writes) != 2 || writes[1] != `{"volume":0.3}` {
		t.Fatalf("second write: %v", writes)
	}
}

func TestQuitBeforeLoadPreservesDisk(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	savePersistedState(persistedState{ActivePlaylistID: "keep"})
	m := NewModel()
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	cmd()
	st, err := loadPersistedState()
	if err != nil || st.ActivePlaylistID != "keep" {
		t.Fatalf("early quit overwrote state: %v", err)
	}
}

func TestNoFakePlaybackWhenDisconnected(t *testing.T) {
	m := NewModel()
	if m.playing || m.progress != 0 || m.volumeKnown || strings.Contains(m.track, "Sailing") {
		t.Fatal("fake playback state")
	}
}

func TestSearchPreservesPlaylistSelectionInSavedState(t *testing.T) {
	m := readyModel()
	m.activePlaylistID = "p"
	m.centerSelected = 4
	m.centerSongs = []centerSongRow{{ID: "a", Kind: "library-songs"}, {ID: "b", Kind: "library-songs"}}
	m.playlistCache["p"] = m.centerSongs
	m.state = StateSearch
	m.cmdInput = "query"
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(Model)
	m.centerSelected = 20
	m.centerSongs = []centerSongRow{{ID: "artist", Kind: "artists"}}
	st := m.snapshotState()
	if st.CenterSelected != 4 || len(st.ContextTrackIDs) != 2 || st.ContextTrackIDs[0] != "a" {
		t.Fatalf("search changed playlist snapshot: %+v", st)
	}
}

func TestFailureOfControlRestartsPolling(t *testing.T) {
	var polled []string
	mockHTTP(t, func(r *http.Request) (*http.Response, error) {
		if r.Method != http.MethodGet {
			return &http.Response{StatusCode: http.StatusInternalServerError, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{}`))}, nil
		}
		polled = append(polled, r.URL.Path)
		return jsonReply(`{}`), nil
	})
	m := readyModel()
	cmd := m.do(playback.Action{Kind: playback.ActPlayPause})
	if !m.controlBusy || m.play.Pending() != 1 {
		t.Fatal("control did not take the lane")
	}
	next, restart := m.Update(cmd())
	m = next.(Model)
	if m.controlBusy || m.play.Pending() != 0 {
		t.Fatal("control remained busy")
	}
	if !strings.HasPrefix(m.statusError, "Playback: ") {
		t.Fatalf("failure was not reported: %q", m.statusError)
	}
	if restart == nil {
		t.Fatal("playback polling was not restarted")
	}
	runBatch(restart)
	want := map[string]bool{"/api/v1/playback/now-playing": false, "/api/v1/playback/queue": false}
	for _, p := range polled {
		if _, ok := want[p]; ok {
			want[p] = true
		}
	}
	for p, seen := range want {
		if !seen {
			t.Fatalf("restart after a failed control did not fetch %s: %v", p, polled)
		}
	}
}

func runBatch(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	if batch, ok := cmd().(tea.BatchMsg); ok {
		for _, c := range batch {
			runBatch(c)
		}
	}
}

func TestTrackEndDoesNotInventNextSongFromSearch(t *testing.T) {
	m := readyModel()
	m.trackID = "song"
	m.playing = true
	m.progress = 0.999
	m.centerSongs = []centerSongRow{{ID: "song", Kind: "songs"}, {ID: "artist", Kind: "artists"}}
	next, _ := m.Update(playbackLoadedMsg{trackID: "song", playingKnown: true, playing: false, currentSec: 100, totalSec: 100, valid: true})
	if next.(Model).controlBusy {
		t.Fatal("end of track initiated playback from browsing results")
	}
}

func BenchmarkViewAfterNavigation(b *testing.B) {
	b.Setenv("LAZYCIDER_ARTWORK", "blocks")
	m := readyModel()
	m.activePlaylistID, m.activePlaylistName = "playlist", "Benchmark playlist"
	m.heroSelected = false
	m.playlists = make([]music.LegacyPlaylist, 55)
	m.leftModules[0].Items = make([]string, len(m.playlists))
	m.centerSongs = make([]centerSongRow, 80)
	m.upNext = make([]upNextRow, 30)
	for i := range m.centerSongs {
		m.centerSongs[i] = centerSongRow{ID: fmt.Sprint(i), Title: "Song title", Artist: "Artist", Kind: "library-songs"}
	}
	for i := range m.upNext {
		m.upNext[i] = upNextRow{ID: fmt.Sprint(i), Title: "Queued title", Subtitle: "Artist"}
	}
	display := &artwork.Display{Image: image.NewRGBA(image.Rect(0, 0, 480, 480))}
	m.playlistArt, m.coverArt = display, display
	m.coverW, m.coverH = 480, 480
	_ = m.View()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		m.centerSelected = i % len(m.centerSongs)
		_ = m.View()
	}
}

func TestStateSaveFailureIsVisibleAndDoesNotQuit(t *testing.T) {
	base := t.TempDir()
	blocked := filepath.Join(base, "file")
	os.WriteFile(blocked, []byte("x"), 0600)
	t.Setenv("XDG_CONFIG_HOME", blocked)
	m := readyModel()
	m.state = StateCommand
	m.cmdInput = ":q"
	m.statusError = "Cider: offline"
	next, cmd := m.Update(m.quitCmd()())
	if cmd != nil || next.(Model).stateError == "" || next.(Model).state != StateNormal {
		t.Fatal("failed save silently quit")
	}
}

func TestRES06_LegacyTimestampOnlyLyricsFetchedOnce(t *testing.T) {
	m := readyModel()
	m.rightPanelMode = RightPanelLyrics
	m.trackID = "song"
	m.applyPlayback(playbackLoadedMsg{trackID: "song", track: "T", valid: true})
	if m.requests["lyrics"] != 1 {
		t.Fatalf("first status for a new lyrics panel made %d lyrics requests, want 1", m.requests["lyrics"])
	}
	next, _ := m.Update(requestResultMsg{key: "lyrics", revision: m.requests["lyrics"], msg: lyricsLoadedMsg{trackID: "song", document: music.ParseLyrics("[00:01.00]\n[00:02.00]\n", "test")}})
	m = next.(Model)
	if m.lyricsText != "" {
		t.Fatalf("fixture is not timestamp-only: %q", m.lyricsText)
	}
	for range 60 {
		m.applyPlayback(playbackLoadedMsg{trackID: "song", track: "T", valid: true})
	}
	if m.requests["lyrics"] != 1 || m.inFlight["lyrics"] {
		t.Fatalf("timestamp-only lyrics were refetched: %d requests", m.requests["lyrics"])
	}
}

func TestRES14_LegacyPlaylistCacheKeepsOnlyTheActivePlaylist(t *testing.T) {
	m := readyModel()
	for i := range 12 {
		id := fmt.Sprintf("p.%d", i)
		m.activePlaylistID = id
		next, _ := m.Update(playlistTracksLoadedMsg{id: id, songs: []centerSongRow{{ID: id + ".1", Kind: "library-songs"}}})
		m = next.(Model)
	}
	if len(m.playlistCache) != 1 || len(m.playlistCache["p.11"]) != 1 {
		t.Fatalf("playlist cache holds %d playlists, want only the active one", len(m.playlistCache))
	}
}

func TestLegacyCoverFollowsTrackChangesWithoutPolling(t *testing.T) {
	var paths []string
	mockHTTP(t, func(r *http.Request) (*http.Response, error) {
		paths = append(paths, r.URL.Path)
		return jsonReply(`{}`), nil
	})
	m := readyModel()
	if cmd := m.refreshCover(); cmd != nil {
		cmd()
	}
	for _, p := range paths {
		if strings.Contains(p, "now-playing") {
			t.Fatalf("the cover made its own status request: %v", paths)
		}
	}
}

func TestRES07_LegacyRefreshIgnoredWhileInFlight(t *testing.T) {
	m := readyModel()
	next, _ := m.Update(key("r"))
	m = next.(Model)
	if m.requests["playlists"] != 1 || !m.inFlight["playlists"] {
		t.Fatalf("first refresh made %d playlist requests", m.requests["playlists"])
	}
	for range 5 {
		next, _ = m.Update(key("r"))
		m = next.(Model)
	}
	if m.requests["playlists"] != 1 {
		t.Fatalf("refresh while in flight restarted the playlists request %d times", m.requests["playlists"])
	}
}

func SetPlaybackProfileForTest(tm tea.Model, p playback.Profile) (tea.Model, tea.Cmd, bool) {
	m, ok := tm.(Model)
	if !ok {
		return tm, nil, false
	}
	cmd := m.playbackOut(m.play.SetProfile(p))
	return m, cmd, true
}
