package cider

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/text"
)

func (c *Client) LyricsDocument(ctx context.Context, trackID string) (music.Lyrics, error) {
	if strings.TrimSpace(trackID) == "" {
		return music.Lyrics{}, ErrMissingTrackID
	}
	raw, err := c.ciderLyrics(ctx, trackID)
	if err != nil {
		return music.Lyrics{}, err
	}
	doc := music.ParseLyrics(cleanLyricsText(raw), "Cider")
	if len(doc.Lines) == 0 && doc.Text == "" {
		return music.Lyrics{}, ErrEmptyLyrics
	}
	return doc, nil
}

func cleanLyricsText(s string) string {
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		lines[i] = text.Clean(line, text.MaxLyricLine)
	}
	return strings.TrimRight(text.Truncate(strings.Join(lines, "\n"), text.MaxLyricsDoc), " \n")
}

func (c *Client) ciderLyrics(ctx context.Context, trackID string) (string, error) {
	id, ok := segment(trackID)
	if !ok {
		return "", ErrMissingTrackID
	}
	var body []byte
	err := c.get(ctx, prioBulk, "/api/v1/lyrics/"+id, maxLyricsBody, func(b []byte) error {
		body = b
		return nil
	})
	if err != nil {
		return "", err
	}
	text := parseLyricsText(body)
	if strings.TrimSpace(text) == "" {
		return "", ErrEmptyLyrics
	}
	return text, nil
}

func parseLyricsText(body []byte) string {
	raw := strings.TrimSpace(string(body))
	if raw == "" || raw == "[]" || raw == "{}" {
		return ""
	}

	var anyJSON any
	if err := json.Unmarshal(body, &anyJSON); err != nil {
		return raw
	}

	lines := make([]string, 0, 64)
	collectLyricStrings(anyJSON, &lines)
	if len(lines) == 0 {
		return ""
	}

	out := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		out = append(out, line)
	}

	return strings.Join(out, "\n")
}

func collectLyricStrings(node any, out *[]string) {
	switch v := node.(type) {
	case map[string]any:
		for k, val := range v {
			lk := strings.ToLower(k)
			switch vv := val.(type) {
			case string:
				if lk == "text" || lk == "line" || lk == "lyric" || lk == "lyrics" || lk == "content" {
					*out = append(*out, vv)
				}
			default:
				collectLyricStrings(vv, out)
			}
		}
	case []any:
		for _, item := range v {
			collectLyricStrings(item, out)
		}
	case string:
		if strings.Contains(v, "\n") {
			*out = append(*out, v)
		}
	}
}
