package mpd

import (
	"context"
	"encoding/base64"
	"errors"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/text"
)

const (
	refPrefix = "mpd:"
	allSongs  = `(file != "")`
)

func makeRef(kind music.Kind, raw string) music.ItemRef {
	if raw == "" || len(raw) > 4096 || !utf8.ValidString(raw) || strings.ContainsAny(raw, "\x00\r\n") {
		return music.ItemRef{}
	}
	return music.ItemRef{Kind: kind, Origin: music.OriginLocal, ID: refPrefix + base64.RawURLEncoding.EncodeToString([]byte(raw))}
}

func refValue(ref music.ItemRef, kind music.Kind) (string, bool) {
	encoded, ok := strings.CutPrefix(ref.ID, refPrefix)
	if ref.Origin != music.OriginLocal || ref.Kind != kind || !ok || len(encoded) > base64.RawURLEncoding.EncodedLen(4096) {
		return "", false
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(encoded)
	value := string(raw)
	return value, err == nil && value != "" && utf8.ValidString(value) && !strings.ContainsAny(value, "\x00\r\n")
}

func localPath(raw string) bool {
	if !filepath.IsLocal(raw) || strings.ContainsAny(raw, "\x00\r\n\\") {
		return false
	}
	first, _, _ := strings.Cut(raw, "/")
	if strings.Contains(first, ":") {
		return false
	}
	for segment := range strings.SplitSeq(raw, "/") {
		if segment == ".." || segment == "." || segment == "" {
			return false
		}
	}
	return true
}

func track(r reply) music.Track {
	path := r.get("file")
	ref := makeRef(music.KindSong, path)
	if ref.IsZero() {
		return music.Track{}
	}
	title := text.Clean(r.get("Title"), text.MaxName)
	if title == "" {
		title = text.Clean(filepath.Base(path), text.MaxName)
	}
	duration := seconds(r.get("duration"))
	if duration == 0 {
		duration = seconds(r.get("Time"))
	}
	t := music.Track{
		Ref: ref, Title: title, Artist: text.Clean(r.get("Artist"), text.MaxName), Album: text.Clean(r.get("Album"), text.MaxName),
		Genre: text.Clean(r.get("Genre"), text.MaxName), Duration: duration, Playable: localPath(path),
	}
	if t.Playable {
		t.Art = music.ArtworkRef{Key: ref.ID, Origin: music.ArtBackend, Backend: kindName}
	}
	return t
}

func tracks(r reply) []music.Track {
	var out []music.Track
	for start := 0; start < len(r.fields); {
		if r.fields[start].key != "file" {
			start++
			continue
		}
		end := start + 1
		for end < len(r.fields) && r.fields[end].key != "file" {
			end++
		}
		if song := track(reply{fields: r.fields[start:end]}); !song.Ref.IsZero() {
			out = append(out, song)
		}
		start = end
	}
	return out
}

func offset(page music.PageToken) (int, error) {
	if page == "" {
		return 0, nil
	}
	n := integer(string(page), -1)
	if n < 0 || n >= maxItems || n%pageSize != 0 {
		return 0, backend.NewError("page", backend.KindProtocol, 0, "invalid page")
	}
	return n, nil
}

func nextPage(start, count int) (music.PageToken, int) {
	if count >= pageSize && start+pageSize < maxItems {
		return music.PageToken(number(start + pageSize)), 0
	}
	return "", min(maxItems, start+count)
}

func (m *client) Playlists(ctx context.Context) ([]music.Playlist, error) {
	r, err := m.request(ctx, cmd("listplaylists"))
	if err != nil {
		return nil, err
	}
	var results []music.Playlist
	for _, f := range r[0].fields {
		if f.key != "playlist" || !localPath(f.value) {
			continue
		}
		if ref := makeRef(music.KindPlaylist, f.value); !ref.IsZero() {
			results = append(results, music.Playlist{Ref: ref, Name: text.Clean(f.value, text.MaxName)})
		}
	}
	return results, nil
}

func (m *client) Tracks(ctx context.Context, ref music.ItemRef, page music.PageToken) (music.TrackPage, error) {
	start, err := offset(page)
	if err != nil {
		return music.TrackPage{}, err
	}
	value, ok := refValue(ref, ref.Kind)
	if !ok {
		return music.TrackPage{}, backend.NewError("tracks", backend.KindNotFound, 0, "")
	}
	w := window(start, start+pageSize)
	var c command
	switch ref.Kind {
	case music.KindPlaylist:
		if !localPath(value) {
			return music.TrackPage{}, backend.NewError("tracks", backend.KindNotFound, 0, "")
		}
		c = cmd("listplaylistinfo", value, w)
	case music.KindAlbum:
		c = cmd("find", "album", value, "window", w)
	case music.KindArtist:
		c = cmd("find", "artist", value, "window", w)
	default:
		return music.TrackPage{}, backend.NewError("tracks", backend.KindUnsupported, 0, "")
	}
	return m.trackPage(ctx, c, start)
}

func (m *client) Songs(ctx context.Context, page music.PageToken) (music.TrackPage, error) {
	start, err := offset(page)
	if err != nil {
		return music.TrackPage{}, err
	}
	return m.trackPage(ctx, cmd("find", allSongs, "window", window(start, start+pageSize)), start)
}

func (m *client) trackPage(ctx context.Context, c command, start int) (music.TrackPage, error) {
	rs, err := m.request(ctx, c)
	if err != nil {
		return music.TrackPage{}, err
	}
	list := tracks(rs[0])
	count := len(list)
	if count > pageSize {
		list = list[:pageSize]
	}
	next, total := nextPage(start, count)
	return music.TrackPage{Tracks: list, Next: next, Total: total}, nil
}

func (m *client) Section(ctx context.Context, section music.Section, page music.PageToken) (music.ItemPage, error) {
	start, err := offset(page)
	if err != nil {
		return music.ItemPage{}, err
	}
	w := window(start, start+pageSize)
	if section == music.SectionRecentlyAdded {
		p, err := m.trackPage(ctx, cmd("find", allSongs, "sort", "-Last-Modified", "window", w), start)
		if err != nil {
			return music.ItemPage{}, err
		}
		items := make([]music.Item, 0, len(p.Tracks))
		for _, song := range p.Tracks {
			items = append(items, music.Item{Ref: song.Ref, Title: song.Title, Subtitle: song.Artist, Art: song.Art})
		}
		return music.ItemPage{Items: items, Next: p.Next, Total: p.Total}, nil
	}
	var tag string
	var kind music.Kind
	switch section {
	case music.SectionAlbums:
		tag, kind = "Album", music.KindAlbum
	case music.SectionArtists:
		tag, kind = "Artist", music.KindArtist
	default:
		return music.ItemPage{}, backend.NewError("section", backend.KindUnsupported, 0, "")
	}
	r, skip, err := m.listTag(ctx, tag, start)
	if err != nil {
		return music.ItemPage{}, err
	}
	var items []music.Item
	for _, f := range r.fields {
		if f.key != tag {
			continue
		}
		if skip > 0 {
			skip--
			continue
		}
		if len(items) == pageSize {
			break
		}
		if ref := makeRef(kind, f.value); !ref.IsZero() {
			items = append(items, music.Item{Ref: ref, Title: text.Clean(f.value, text.MaxName)})
		}
	}
	next, total := nextPage(start, len(items))
	return music.ItemPage{Items: items, Next: next, Total: total}, nil
}

func (m *client) listTag(ctx context.Context, tag string, start int) (reply, int, error) {
	var result reply
	skip := 0
	err := m.use(ctx, "list", func(ctx context.Context, w *wire) error {
		if !w.noListWindow {
			r, err := w.run(ctx, cmd("list", tag, "window", window(start, start+pageSize)))
			if err == nil {
				result = r[0]
				return nil
			}
			var rejected *ack
			if !errors.As(err, &rejected) || rejected.code != 2 {
				return err
			}
			w.noListWindow = true
		}
		r, err := w.run(ctx, cmd("list", tag))
		if err != nil {
			return err
		}
		result, skip = r[0], start
		return nil
	})
	return result, skip, err
}
