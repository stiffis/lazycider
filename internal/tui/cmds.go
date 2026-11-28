package tui

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/stiffis/lazycider/internal/artwork"
	"github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/lyrics"
	lyricsall "github.com/stiffis/lazycider/internal/lyrics/all"
	"github.com/stiffis/lazycider/internal/music"
)

const (
	coverPollInterval    = 6 * time.Second
	playbackPollInterval = 1 * time.Second
	queuePollInterval    = 3 * time.Second
)

var (
	errMissingID      = errors.New("missing id")
	errMissingItemID  = errors.New("missing item id")
	errNotASong       = errors.New("selection is not a song")
	errUnknownItemRef = errors.New("unknown item")
	errEmptyLyrics    = errors.New("empty lyrics")
)

type chainLyrics struct{ chain *lyrics.Chain }

func (c chainLyrics) Lyrics(ctx context.Context, t music.Track) (music.Lyrics, error) {
	doc, _, err := c.chain.Lyrics(ctx, lyrics.Query{Track: t})
	if errors.Is(err, music.ErrNoLyrics) {
		err = errEmptyLyrics
	}
	return doc, err
}

func legacyLyrics(src backend.LyricsSource, name string) backend.LyricsSource {
	cfg := lyricsall.Defaults("cider")
	cfg.CacheEntries, cfg.MissTTL, cfg.Timeout, cfg.BreakAfter = 0, 0, 0, nil
	return chainLyrics{chain: lyrics.NewChain(lyricsall.Providers(), lyrics.Env{Backend: src, Name: name}, cfg)}
}

var legacyKinds = []struct {
	name   string
	kind   music.Kind
	origin music.Origin
}{
	{"songs", music.KindSong, music.OriginCatalog},
	{"library-songs", music.KindSong, music.OriginLibrary},
	{"albums", music.KindAlbum, music.OriginCatalog},
	{"library-albums", music.KindAlbum, music.OriginLibrary},
	{"artists", music.KindArtist, music.OriginCatalog},
	{"library-artists", music.KindArtist, music.OriginLibrary},
	{"playlists", music.KindPlaylist, music.OriginCatalog},
	{"library-playlists", music.KindPlaylist, music.OriginLibrary},
	{"music-videos", music.KindVideo, music.OriginCatalog},
	{"library-music-videos", music.KindVideo, music.OriginLibrary},
	{"stations", music.KindStation, music.OriginCatalog},
}

const unknownKind = "unknown"

func legacyKind(ref music.ItemRef) string {
	for _, k := range legacyKinds {
		if k.kind == ref.Kind && k.origin == ref.Origin {
			return k.name
		}
	}
	return unknownKind
}

func legacyRef(kind, id string) (music.ItemRef, bool) {
	kind = strings.TrimSpace(kind)
	for _, k := range legacyKinds {
		if k.name == kind {
			return music.ItemRef{Kind: k.kind, Origin: k.origin, ID: strings.TrimSpace(id)}, true
		}
	}
	return music.ItemRef{}, false
}

func durationSeconds(d time.Duration) float64 { return float64(d) / 1e9 }

func formatDuration(d time.Duration) string {
	return formatTrackDuration(music.LegacyTrack{DurationMS: d.Milliseconds()})
}

func subtitleOr(primary, fallback string) string {
	if s := strings.TrimSpace(primary); s != "" {
		return s
	}
	return strings.TrimSpace(fallback)
}

func trackRow(t music.Track) centerSongRow {
	return centerSongRow{
		ID:         strings.TrimSpace(t.Ref.ID),
		ArtworkURL: strings.TrimSpace(t.Art.URL),
		Title:      strings.TrimSpace(t.Title),
		Artist:     subtitleOr(t.Artist, t.Album),
		Duration:   formatDuration(t.Duration),
		Kind:       legacyKind(t.Ref),
	}
}

func legacyTracks(ts []music.Track) []music.LegacyTrack {
	out := make([]music.LegacyTrack, 0, len(ts))
	for _, t := range ts {
		out = append(out, music.LegacyTrack{ID: t.Ref.ID, Type: legacyKind(t.Ref), Title: t.Title, Artist: t.Artist, Album: t.Album, DurationMS: t.Duration.Milliseconds()})
	}
	return out
}

func fetchCoverCmd(p backend.Player, knownURL string, knownArt *artwork.Display) tea.Cmd {
	return func() tea.Msg {
		st, err := p.Status(context.Background(), backend.StatusRequest{Want: music.FieldTrack})
		if err != nil {
			return coverLoadedMsg{err: err}
		}
		trackID, artURL := st.Track.Ref.ID, st.Track.Art.URL

		if strings.TrimSpace(artURL) == "" {
			return coverLoadedMsg{trackID: trackID}
		}

		path, w, h, err := artwork.Cache(artURL)
		if err != nil {
			return coverLoadedMsg{trackID: trackID, err: err}
		}

		display := knownArt
		if knownURL != artURL || display == nil {
			display, err = artwork.LoadDisplay(path)
			if err != nil {
				return coverLoadedMsg{trackID: trackID, err: err}
			}
		}
		return coverLoadedMsg{
			display:   display,
			coverURL:  artURL,
			coverPath: path,
			coverW:    w,
			coverH:    h,
			trackID:   trackID,
			track:     st.Track.Title,
			artist:    st.Track.Artist,
			album:     st.Track.Album,
		}
	}
}

func repeatModeOf(r music.RepeatMode) int {
	switch r {
	case music.RepeatOne:
		return 1
	case music.RepeatAll:
		return 2
	}
	return 0
}

func fetchPlaybackCmd(p backend.Player) tea.Cmd {
	return func() tea.Msg {
		st, err := p.Status(context.Background(), backend.StatusRequest{Want: music.FieldsAll})
		if err != nil {
			return playbackLoadedMsg{err: err}
		}
		observedAt := st.ObservedAt
		shuffleMode := 0
		if st.Shuffle {
			shuffleMode = 1
		}
		msg := playbackLoadedMsg{
			trackID:       strings.TrimSpace(st.Track.Ref.ID),
			track:         strings.TrimSpace(st.Track.Title),
			artist:        strings.TrimSpace(st.Track.Artist),
			album:         strings.TrimSpace(st.Track.Album),
			shuffleMode:   shuffleMode,
			repeatMode:    repeatModeOf(st.Repeat),
			autoplay:      st.Autoplay,
			autoplayKnown: st.Known&music.FieldAutoplay != 0,
			volume:        st.Volume,
			volumeKnown:   st.Known&music.FieldVolume != 0,
			playing:       st.State == music.StatePlaying,
			playingKnown:  st.Known&music.FieldState != 0,
			observedAt:    observedAt,
			valid:         true,
		}

		totalSec := durationSeconds(st.Duration)
		currentSec := max(0, durationSeconds(st.Position))
		if totalSec <= 0 {
			msg.currentSec = currentSec
			msg.current = formatClock(currentSec)
			msg.total = "--:--"
			return msg
		}

		if currentSec > totalSec {
			currentSec = totalSec
		}

		progress := currentSec / totalSec
		if progress < 0 {
			progress = 0
		}
		if progress > 1 {
			progress = 1
		}

		msg.currentSec = currentSec
		msg.totalSec = totalSec
		msg.current = formatClock(currentSec)
		msg.total = formatClock(totalSec)
		msg.progress = progress
		return msg
	}
}

func playPauseCmd(p backend.Player) tea.Cmd {
	return func() tea.Msg {
		err := p.PlayPause(context.Background())
		return playbackControlMsg{action: "playpause", err: err}
	}
}

func fetchPlaylistsCmd(l backend.Library) tea.Cmd {
	return func() tea.Msg {
		pls, err := l.Playlists(context.Background())
		if err != nil {
			return playlistsLoadedMsg{err: err}
		}
		playlists := make([]music.LegacyPlaylist, 0, len(pls))
		for _, p := range pls {
			playlists = append(playlists, music.LegacyPlaylist{ArtworkURL: p.Art.URL, ID: p.Ref.ID, Name: p.Name})
		}
		return playlistsLoadedMsg{playlists: playlists}
	}
}

func fetchPlaylistTracksCmd(l backend.Library, name, playlistID string) tea.Cmd {
	return func() tea.Msg {
		id := strings.TrimSpace(playlistID)
		if id == "" {
			return playlistTracksLoadedMsg{id: playlistID, name: name, err: fmt.Errorf("missing playlist id for %q", name)}
		}

		page, err := l.Tracks(context.Background(), music.ItemRef{Kind: music.KindPlaylist, Origin: music.OriginLibrary, ID: id}, "")
		if err != nil {
			return playlistTracksLoadedMsg{id: playlistID, name: name, err: err}
		}

		songs := make([]centerSongRow, 0, len(page.Tracks))
		for _, t := range page.Tracks {
			row := trackRow(t)
			row.Title, row.ArtworkURL = t.Title, ""
			songs = append(songs, row)
		}
		if len(songs) == 0 {
			songs = []centerSongRow{{Title: "Empty playlist", Artist: name, Duration: ""}}
		}

		return playlistTracksLoadedMsg{id: playlistID, name: name, songs: songs}
	}
}

func fetchLyricsCmd(src backend.LyricsSource, trackID, track, artist, album string) tea.Cmd {
	return func() tea.Msg {
		if trackID == "" {
			return lyricsLoadedMsg{trackID: trackID, err: music.ErrMissingTrack}
		}
		t := music.Track{Ref: music.ItemRef{Kind: music.KindSong, ID: trackID}, Title: track, Artist: artist, Album: album}
		doc, err := src.Lyrics(context.Background(), t)
		return lyricsLoadedMsg{trackID: trackID, text: doc.Text, document: doc, err: err}
	}
}

func searchSongsCmd(c backend.Catalog, query string) tea.Cmd {
	q := strings.TrimSpace(query)
	return func() tea.Msg {
		if q == "" {
			return searchSongsLoadedMsg{query: q, sections: []searchSection{{Title: "Songs (0)", Expanded: true}, {Title: "Artists (0)", Expanded: true}, {Title: "Albums (0)", Expanded: true}, {Title: "Playlists (0)", Expanded: true}}}
		}

		res, err := c.Search(context.Background(), music.SearchQuery{Text: q, Limit: 25})
		if err != nil {
			return searchSongsLoadedMsg{query: q, err: err}
		}

		songs := make([]centerSongRow, 0, len(res.Songs))
		for _, t := range res.Songs {
			songs = append(songs, trackRow(t))
		}
		buildRows := func(items []music.Item) []centerSongRow {
			rows := make([]centerSongRow, 0, len(items))
			for _, it := range items {
				rows = append(rows, centerSongRow{
					ID:         strings.TrimSpace(it.Ref.ID),
					ArtworkURL: strings.TrimSpace(it.Art.URL),
					Title:      strings.TrimSpace(it.Title),
					Artist:     strings.TrimSpace(it.Subtitle),
					Kind:       legacyKind(it.Ref),
				})
			}
			return rows
		}

		sections := []searchSection{
			{Title: "Songs (" + strconv.Itoa(len(res.Songs)) + ")", Expanded: true, Songs: songs},
			{Title: "Artists (" + strconv.Itoa(len(res.Artists)) + ")", Expanded: true, Songs: buildRows(res.Artists)},
			{Title: "Albums (" + strconv.Itoa(len(res.Albums)) + ")", Expanded: true, Songs: buildRows(res.Albums)},
			{Title: "Playlists (" + strconv.Itoa(len(res.Playlists)) + ")", Expanded: true, Songs: buildRows(res.Playlists)},
		}
		return searchSongsLoadedMsg{query: q, sections: sections}
	}
}

func detailRef(kind, id string) (music.ItemRef, error) {
	if id == "" {
		return music.ItemRef{}, errMissingID
	}
	ref, ok := legacyRef(kind, id)
	if !ok || (ref.Kind != music.KindArtist && ref.Kind != music.KindAlbum && ref.Kind != music.KindPlaylist) {
		return music.ItemRef{}, fmt.Errorf("detail not supported for type %s", kind)
	}
	return ref, nil
}

func fetchSearchDetailCmd(c backend.Catalog, kind, id string) tea.Cmd {
	k := strings.TrimSpace(kind)
	itemID := strings.TrimSpace(id)
	return func() tea.Msg {
		ref, err := detailRef(k, itemID)
		if err != nil {
			return searchDetailLoadedMsg{kind: k, id: itemID, err: err}
		}
		d, err := c.Detail(context.Background(), ref)
		if err != nil {
			return searchDetailLoadedMsg{kind: k, id: itemID, err: err}
		}
		detail := music.SearchDetail{Type: k, Title: d.Title, Subtitle: d.Subtitle, Description: d.WebURL, ArtworkURL: d.Art.URL, Tracks: legacyTracks(d.Tracks)}
		return searchDetailLoadedMsg{kind: k, id: itemID, detail: detail}
	}
}

func centerRowsFromTracks(tracks []music.LegacyTrack, emptyTitle, emptySubtitle string) []centerSongRow {
	rows := make([]centerSongRow, 0, len(tracks))
	for _, t := range tracks {
		rows = append(rows, centerSongRow{
			ID: strings.TrimSpace(t.ID), URL: strings.TrimSpace(t.URL), Title: strings.TrimSpace(t.Title),
			Artist: subtitleOr(t.Artist, t.Album), Duration: formatTrackDuration(t), Kind: strings.TrimSpace(t.Type),
		})
	}
	if len(rows) == 0 {
		rows = []centerSongRow{{Title: emptyTitle, Artist: emptySubtitle}}
	}
	return rows
}

func playSongCmd(s backend.Starter, song centerSongRow) tea.Cmd {
	return func() tea.Msg {
		if !isSong(song) {
			return playItemResultMsg{err: errNotASong}
		}
		kind := song.Kind
		if kind == "" {
			kind = "songs"
		}
		ref, ok := legacyRef(kind, song.ID)
		if !ok {
			return playItemResultMsg{trackID: song.ID, err: errUnknownItemRef}
		}
		err := s.Play(context.Background(), music.PlayRequest{Item: ref})
		return playItemResultMsg{trackID: song.ID, err: err}
	}
}

func playPlaylistCmd(s backend.Starter, playlistID string) tea.Cmd {
	return func() tea.Msg {
		id := strings.TrimSpace(playlistID)
		if id == "" {
			return playbackControlMsg{action: "playlist", err: errMissingItemID}
		}
		err := s.Play(context.Background(), music.PlayRequest{Item: music.ItemRef{Kind: music.KindPlaylist, Origin: music.OriginLibrary, ID: id}})
		return playbackControlMsg{action: "playlist", err: err}
	}
}

func fetchQueueCmd(r backend.QueueReader, nowPlayingTrackID string) tea.Cmd {
	nowID := strings.TrimSpace(nowPlayingTrackID)
	return func() tea.Msg {
		q, err := r.Queue(context.Background())
		if err != nil {
			return queueLoadedMsg{err: err}
		}
		q = q.ResolveCurrent(nowID)
		upcoming := q.Upcoming()
		if len(upcoming) == 0 {
			return queueLoadedMsg{items: nil}
		}

		rows := make([]upNextRow, 0, len(upcoming))
		for _, t := range upcoming {
			sub := subtitleOr(t.Artist, t.Album)
			if sub == "" {
				sub = "Unknown artist"
			}
			rows = append(rows, upNextRow{ID: t.Ref.ID, Title: t.Title, Subtitle: sub})
		}
		return queueLoadedMsg{items: rows}
	}
}

func toggleShuffleCmd(m backend.Modes) tea.Cmd {
	return func() tea.Msg {
		err := m.ToggleShuffle(context.Background())
		return playbackControlMsg{action: "shuffle", err: err}
	}
}

func toggleRepeatCmd(m backend.Modes) tea.Cmd {
	return func() tea.Msg {
		err := m.CycleRepeat(context.Background())
		return playbackControlMsg{action: "repeat", err: err}
	}
}

func toggleAutoplayCmd(a backend.Autoplayer) tea.Cmd {
	return func() tea.Msg {
		err := a.ToggleAutoplay(context.Background())
		return playbackControlMsg{action: "autoplay", err: err}
	}
}

func nextCmd(p backend.Player) tea.Cmd {
	return func() tea.Msg {
		err := p.Next(context.Background())
		return playbackControlMsg{action: "next", err: err}
	}
}

func previousCmd(p backend.Player) tea.Cmd {
	return func() tea.Msg {
		err := p.Previous(context.Background())
		return playbackControlMsg{action: "previous", err: err}
	}
}

func adjustVolumeCmd(v backend.Volume, delta int) tea.Cmd {
	return func() tea.Msg {
		target, err := v.AdjustVolume(context.Background(), delta)
		if err != nil {
			return playbackControlMsg{action: "volume", err: err}
		}
		return playbackControlMsg{action: "volume", volume: target, setVolume: true}
	}
}

func formatClock(seconds float64) string {
	if seconds < 0 {
		seconds = 0
	}
	total := int(seconds + 0.5)
	min := total / 60
	sec := total % 60
	if sec < 10 {
		return strconv.Itoa(min) + ":0" + strconv.Itoa(sec)
	}
	return strconv.Itoa(min) + ":" + strconv.Itoa(sec)
}

func formatTrackDuration(t music.LegacyTrack) string {
	if t.DurationMS <= 0 {
		return ""
	}
	sec := t.DurationMS / 1000
	min := sec / 60
	rem := sec % 60
	return fmt.Sprintf("%d:%02d", min, rem)
}
