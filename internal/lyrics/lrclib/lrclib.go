package lrclib

import (
	"context"
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/stiffis/lazycider/internal/lyrics"
	"github.com/stiffis/lazycider/internal/music"
)

const (
	ID     = "lrclib"
	Name   = "LRCLIB"
	Host   = "lrclib.net"
	source = "LRCLIB"
)

func Descriptor() lyrics.Descriptor {
	return lyrics.Descriptor{
		ID:     ID,
		Name:   Name,
		Synced: true,
		Remote: true,
		Hosts:  []string{Host},
		New:    func(env lyrics.Env) lyrics.Provider { return &provider{remote: lyrics.NewRemote(env, []string{Host})} },
	}
}

type provider struct{ remote *lyrics.Remote }

func (p *provider) ID() string { return ID }

func (p *provider) Synced() bool { return true }

func (p *provider) Applicable(q lyrics.Query) bool { return lyrics.HasTitleAndArtist(q) }

func requestURL(q lyrics.Query) string {
	v := url.Values{}
	v.Set("track_name", q.Track.Title)
	v.Set("artist_name", q.Track.Artist)
	if q.Track.Album != "" {
		v.Set("album_name", q.Track.Album)
	}
	if q.Duration > 0 {
		v.Set("duration", strconv.FormatInt(int64((q.Duration+time.Second/2)/time.Second), 10))
	}
	return "https://" + Host + "/api/get?" + v.Encode()
}

func (p *provider) Lyrics(ctx context.Context, q lyrics.Query) (music.Lyrics, error) {
	body, err := p.remote.Get(ctx, requestURL(q))
	if err != nil {
		return music.Lyrics{}, err
	}
	raw := parse(body)
	if strings.TrimSpace(raw) == "" {
		return music.Lyrics{}, music.ErrNoLyrics
	}
	doc := lyrics.Document(raw, source)
	if lyrics.Empty(doc) {
		return music.Lyrics{}, music.ErrNoLyrics
	}
	return doc, nil
}

func parse(body []byte) string {
	var payload struct {
		SyncedLyrics string `json:"syncedLyrics"`
		PlainLyrics  string `json:"plainLyrics"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return ""
	}
	if strings.TrimSpace(payload.SyncedLyrics) != "" {
		return strings.TrimSpace(payload.SyncedLyrics)
	}
	return lyrics.StripTimestamps(payload.PlainLyrics)
}
