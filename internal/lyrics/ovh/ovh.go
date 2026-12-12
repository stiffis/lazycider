package ovh

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"

	"github.com/stiffis/lazycider/internal/lyrics"
	"github.com/stiffis/lazycider/internal/music"
)

const (
	ID     = "lyricsovh"
	Name   = "lyrics.ovh"
	Host   = "api.lyrics.ovh"
	source = "lyrics.ovh"
)

func Descriptor() lyrics.Descriptor {
	return lyrics.Descriptor{
		ID:     ID,
		Name:   Name,
		Synced: false,
		Remote: true,
		Hosts:  []string{Host},
		New:    func(env lyrics.Env) lyrics.Provider { return &provider{remote: lyrics.NewRemote(env, []string{Host})} },
	}
}

type provider struct{ remote *lyrics.Remote }

func (p *provider) ID() string { return ID }

func (p *provider) Synced() bool { return false }

func (p *provider) Applicable(q lyrics.Query) bool { return lyrics.HasTitleAndArtist(q) }

func requestURL(q lyrics.Query) string {
	return "https://" + Host + "/v1/" + url.PathEscape(q.Track.Artist) + "/" + url.PathEscape(q.Track.Title)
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
		Lyrics string `json:"lyrics"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return ""
	}
	return lyrics.StripTimestamps(payload.Lyrics)
}
