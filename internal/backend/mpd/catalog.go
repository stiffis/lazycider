package mpd

import (
	"context"
	"slices"
	"strings"

	"github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/text"
)

func (m *client) Search(ctx context.Context, query music.SearchQuery) (music.SearchResults, error) {
	term := text.Clean(query.Text, text.MaxName)
	if term == "" {
		return music.SearchResults{}, nil
	}
	limit := query.Limit
	if limit <= 0 {
		limit = 25
	}
	limit = min(limit, pageSize)
	want := func(kind music.Kind) bool { return len(query.Kinds) == 0 || slices.Contains(query.Kinds, kind) }
	var result music.SearchResults
	if want(music.KindSong) || want(music.KindAlbum) || want(music.KindArtist) {
		rs, err := m.request(ctx, cmd("search", "any", term, "window", window(0, limit)))
		if err != nil {
			return music.SearchResults{}, err
		}
		songs := tracks(rs[0])
		songs = songs[:min(len(songs), limit)]
		if want(music.KindSong) {
			result.Songs = songs
		}
		if want(music.KindAlbum) {
			result.Albums = related(songs, music.KindAlbum)
		}
		if want(music.KindArtist) {
			result.Artists = related(songs, music.KindArtist)
		}
	}
	if want(music.KindPlaylist) {
		playlists, err := m.Playlists(ctx)
		if err != nil {
			return music.SearchResults{}, err
		}
		for _, p := range playlists {
			if strings.Contains(strings.ToLower(p.Name), strings.ToLower(term)) {
				result.Playlists = append(result.Playlists, music.Item{Ref: p.Ref, Title: p.Name})
				if len(result.Playlists) == limit {
					break
				}
			}
		}
	}
	return result, nil
}

func related(songs []music.Track, kind music.Kind) []music.Item {
	seen := make(map[music.ItemRef]bool)
	var items []music.Item
	for _, song := range songs {
		title, subtitle := song.Album, song.Artist
		if kind == music.KindArtist {
			title, subtitle = song.Artist, ""
		}
		ref := makeRef(kind, title)
		if ref.IsZero() || seen[ref] {
			continue
		}
		seen[ref] = true
		items = append(items, music.Item{Ref: ref, Title: title, Subtitle: subtitle, Art: song.Art})
	}
	return items
}

func (m *client) Detail(ctx context.Context, ref music.ItemRef) (music.Detail, error) {
	value, ok := refValue(ref, ref.Kind)
	if !ok {
		return music.Detail{}, backend.NewError("detail", backend.KindNotFound, 0, "")
	}
	if ref.Kind == music.KindSong {
		if !localPath(value) {
			return music.Detail{}, backend.NewError("detail", backend.KindNotFound, 0, "")
		}
		rs, err := m.request(ctx, cmd("find", "file", value, "window", window(0, 1)))
		if err != nil {
			return music.Detail{}, err
		}
		song := track(rs[0])
		if song.Ref.IsZero() {
			return music.Detail{}, backend.NewError("detail", backend.KindNotFound, 0, "")
		}
		return music.Detail{Ref: ref, Title: song.Title, Subtitle: song.Artist, Art: song.Art, Tracks: []music.Track{song}}, nil
	}
	page, err := m.Tracks(ctx, ref, "")
	if err != nil {
		return music.Detail{}, err
	}
	detail := music.Detail{Ref: ref, Title: text.Clean(value, text.MaxName), Tracks: page.Tracks, Next: page.Next}
	if len(page.Tracks) > 0 {
		detail.Art = page.Tracks[0].Art
		if ref.Kind == music.KindAlbum {
			detail.Subtitle = page.Tracks[0].Artist
		}
	}
	if ref.Kind == music.KindArtist {
		detail.Shelves = []music.Shelf{{ID: "albums", Title: "Albums", Items: related(page.Tracks, music.KindAlbum)}}
	}
	return detail, nil
}
