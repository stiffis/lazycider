package cider

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/url"
	"strconv"
	"strings"

	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/text"
)

const (
	maxPlaybackBody = 64 << 10
	maxQueueBody    = 2 << 20
	maxPageBody     = 4 << 20
	maxLyricsBody   = 512 << 10
	maxControlBody  = 64 << 10
	maxPages        = 100
	maxTotalRows    = 10000
	maxTotalBytes   = 32 << 20
	maxURLBytes     = 2048
	artSize         = "600"
)

type jsonInt int64

func (n *jsonInt) UnmarshalJSON(b []byte) error {
	if len(b) > 0 && b[0] == '"' {
		var s string
		if json.Unmarshal(b, &s) == nil {
			if v, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64); err == nil {
				*n = jsonInt(v)
			}
		}
		return nil
	}
	if v, err := strconv.ParseFloat(string(b), 64); err == nil {
		*n = jsonInt(int64(v))
	}
	return nil
}

type currentMark bool

func (c *currentMark) UnmarshalJSON(b []byte) error {
	if len(b) > 0 && b[0] == '"' {
		var s string
		if json.Unmarshal(b, &s) != nil {
			return nil
		}
		s = strings.TrimSpace(s)
		if strings.EqualFold(s, "current") {
			*c = true
		} else if v, err := strconv.ParseInt(s, 10, 64); err == nil && v == 2 {
			*c = true
		}
		return nil
	}
	if v, err := strconv.ParseFloat(string(b), 64); err == nil && int64(v) == 2 {
		*c = true
	}
	return nil
}

type amArtwork struct {
	URL string `json:"url"`
}

type amAttributes struct {
	Name        string    `json:"name"`
	ArtistName  string    `json:"artistName"`
	AlbumName   string    `json:"albumName"`
	CuratorName string    `json:"curatorName"`
	GenreNames  []string  `json:"genreNames"`
	URL         string    `json:"url"`
	Duration    jsonInt   `json:"durationInMillis"`
	Artwork     amArtwork `json:"artwork"`
	AudioTraits []string  `json:"audioTraits"`
	PlayParams  struct {
		ID string `json:"id"`
	} `json:"playParams"`
}

type amResource struct {
	ID         string       `json:"id"`
	Type       string       `json:"type"`
	Attributes amAttributes `json:"attributes"`
	Artwork    amArtwork    `json:"artwork"`
	Assets     []struct {
		ArtworkURL string `json:"artworkURL"`
	} `json:"assets"`
	State struct {
		Current currentMark `json:"current"`
	} `json:"_state"`
}

func (r *amResource) artwork() string {
	switch {
	case r.Attributes.Artwork.URL != "":
		return r.Attributes.Artwork.URL
	case r.Artwork.URL != "":
		return r.Artwork.URL
	case len(r.Assets) > 0:
		return r.Assets[0].ArtworkURL
	}
	return ""
}

func (r *amResource) genre() string {
	if len(r.Attributes.GenreNames) == 0 {
		return ""
	}
	return cleanName(r.Attributes.GenreNames[0])
}

func (r *amResource) trackID() string {
	if id := cleanID(r.Attributes.PlayParams.ID); id != "" {
		return id
	}
	return cleanID(r.ID)
}

type amPage struct {
	rows []amResource
	next string
}

func (p *amPage) nextPath() string { return p.next }

func decodePage(b []byte, p *amPage) error {
	var nested struct {
		Data struct {
			Data []amResource `json:"data"`
			Next string       `json:"next"`
		} `json:"data"`
	}
	err := json.Unmarshal(b, &nested)
	var te *json.UnmarshalTypeError
	if errors.As(err, &te) && te.Field == "data" {
		var flat struct {
			Data []amResource `json:"data"`
			Next string       `json:"next"`
		}
		if lenient(json.Unmarshal(b, &flat)) != nil {
			return protocol("invalid run-v3 body")
		}
		p.rows, p.next = flat.Data, flat.Next
		return nil
	}
	if lenient(err) != nil {
		return protocol("invalid run-v3 body")
	}
	p.rows, p.next = nested.Data.Data, nested.Data.Next
	return nil
}

type amBucket struct {
	Data []amResource `json:"data"`
}

type amSearch struct {
	Data struct {
		Results struct {
			LibrarySongs amBucket `json:"library-songs"`
			Songs        amBucket `json:"songs"`
			Artists      amBucket `json:"artists"`
			Albums       amBucket `json:"albums"`
			Playlists    amBucket `json:"playlists"`
		} `json:"results"`
	} `json:"data"`
}

func (s *amSearch) bucket(key string) []amResource {
	r := &s.Data.Results
	switch key {
	case "library-songs":
		return r.LibrarySongs.Data
	case "songs":
		return r.Songs.Data
	case "artists":
		return r.Artists.Data
	case "albums":
		return r.Albums.Data
	case "playlists":
		return r.Playlists.Data
	}
	return nil
}

func lenient(err error) error {
	var te *json.UnmarshalTypeError
	if errors.As(err, &te) {
		return nil
	}
	return err
}

func decodeRunV3(b []byte, v any) error {
	if p, ok := v.(*amPage); ok {
		return decodePage(b, p)
	}
	if lenient(json.Unmarshal(b, v)) != nil {
		return protocol("invalid run-v3 body")
	}
	return nil
}

func decodeQueue(b []byte) ([]amResource, error) {
	t := bytes.TrimLeft(b, " \t\r\n")
	if len(t) == 0 || t[0] != '[' {
		return nil, errShape
	}
	var rows []amResource
	if lenient(json.Unmarshal(t, &rows)) != nil {
		return nil, errShape
	}
	return rows, nil
}

func normalizeArtworkURL(raw string) string {
	if strings.TrimSpace(raw) == "" {
		return ""
	}
	replaced := strings.ReplaceAll(raw, "{w}", artSize)
	replaced = strings.ReplaceAll(replaced, "{h}", artSize)
	replaced = strings.ReplaceAll(replaced, "{f}", "jpg")
	return cleanURL(replaced)
}

func cleanURL(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" || len(s) > maxURLBytes {
		return ""
	}
	for i := 0; i < len(s); i++ {
		if c := s[i]; c < 0x21 || c >= 0x7f {
			return ""
		}
	}
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return ""
	}
	return s
}

func cleanName(s string) string { return text.Clean(s, text.MaxName) }

func cleanID(s string) string {
	s = strings.TrimSpace(s)
	if !validID(s) {
		return ""
	}
	return s
}

func segment(id string) (string, bool) {
	id = strings.TrimSpace(id)
	if id == "." || id == ".." || !validID(id) {
		return "", false
	}
	return url.PathEscape(id), true
}

func keepLimit(next, original string) string {
	_, q, ok := strings.Cut(original, "?")
	if !ok {
		return next
	}
	limit := ""
	if v, err := url.ParseQuery(q); err == nil {
		limit = v.Get("limit")
	}
	if limit == "" {
		return next
	}
	p, nq, has := strings.Cut(next, "?")
	if !has {
		return p + "?limit=" + url.QueryEscape(limit)
	}
	if v, err := url.ParseQuery(nq); err == nil && v.Has("limit") {
		return next
	}
	if nq == "" {
		return p + "?limit=" + url.QueryEscape(limit)
	}
	return p + "?" + nq + "&limit=" + url.QueryEscape(limit)
}

func legacyTrack(r *amResource, fallbackType string) (music.LegacyTrack, bool) {
	title := cleanName(r.Attributes.Name)
	if title == "" {
		return music.LegacyTrack{}, false
	}
	kind := strings.TrimSpace(r.Type)
	if kind == "" {
		kind = fallbackType
	}
	return music.LegacyTrack{
		ID: cleanID(r.ID), Type: kind, Title: title,
		Artist:     cleanName(r.Attributes.ArtistName),
		Album:      cleanName(r.Attributes.AlbumName),
		URL:        cleanURL(r.Attributes.URL),
		DurationMS: int64(r.Attributes.Duration),
	}, true
}
