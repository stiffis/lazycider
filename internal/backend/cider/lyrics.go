package cider

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"regexp"
	"strconv"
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
	doc := music.ParseLyrics(cleanLyricsText(raw), displayName)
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

var lrcHead = regexp.MustCompile(`^\[(?:\d{1,3}:[0-5]\d(?:[.:]\d{1,3})?|[a-zA-Z]+:[^\]\n]*)\]`)

func isTTML(s string) bool {
	s = strings.TrimPrefix(s, "\ufeff")
	if strings.HasPrefix(s, "<?xml") {
		end := strings.Index(s, "?>")
		if end < 0 {
			return false
		}
		s = strings.TrimSpace(s[end+2:])
	}
	return strings.HasPrefix(s, "<tt") && len(s) > 3 && (s[3] == ' ' || s[3] == '>' || s[3] == ':' || s[3] == '\n' || s[3] == '\t' || s[3] == '\r')
}

func lyricsForm(s string) string {
	s = strings.TrimSpace(strings.TrimPrefix(s, "\ufeff"))
	switch {
	case isTTML(s):
		return ttmlToLRC(s)
	case lrcHead.MatchString(s):
		return s
	}
	return ""
}

const maxTTMLTokens = 1 << 16

func ttmlToLRC(s string) string {
	d := xml.NewDecoder(strings.NewReader(s))
	d.Strict = false
	var out strings.Builder
	var line strings.Builder
	depth, begin := 0, ""
	for range maxTTMLTokens {
		tok, err := d.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch {
			case depth > 0:
				depth++
				if t.Name.Local == "br" {
					line.WriteByte(' ')
				}
			case t.Name.Local == "p":
				depth, begin = 1, ""
				line.Reset()
				for _, a := range t.Attr {
					if a.Name.Local == "begin" {
						begin = a.Value
					}
				}
			}
		case xml.EndElement:
			if depth == 0 {
				continue
			}
			depth--
			if depth > 0 {
				continue
			}
			words := strings.Join(strings.Fields(line.String()), " ")
			if words == "" {
				continue
			}
			if stamp, ok := ttmlStamp(begin); ok {
				out.WriteString(stamp)
			}
			out.WriteString(words)
			out.WriteByte('\n')
		case xml.CharData:
			if depth > 0 && line.Len() < text.MaxLyricsDoc {
				line.Write(t)
			}
		}
	}
	return strings.TrimSpace(out.String())
}

func ttmlStamp(v string) (string, bool) {
	v = strings.TrimSpace(v)
	if v == "" {
		return "", false
	}
	var ms int64
	if sec, ok := strings.CutSuffix(v, "s"); ok && !strings.Contains(sec, ":") {
		f, err := strconv.ParseFloat(sec, 64)
		if err != nil || f < 0 || f > 359999 {
			return "", false
		}
		ms = int64(f * 1000)
	} else {
		parts := strings.Split(v, ":")
		if len(parts) > 3 {
			return "", false
		}
		var total float64
		for _, p := range parts {
			f, err := strconv.ParseFloat(p, 64)
			if err != nil || f < 0 || f >= 3600 {
				return "", false
			}
			total = total*60 + f
		}
		if total > 359999 {
			return "", false
		}
		ms = int64(total * 1000)
	}
	mins := ms / 60000
	if mins > 999 {
		return "", false
	}
	return fmt.Sprintf("[%02d:%02d.%03d]", mins, ms/1000%60, ms%1000), true
}

func parseLyricsText(body []byte) string {
	raw := strings.TrimSpace(string(body))
	if raw == "" || raw == "[]" || raw == "{}" {
		return ""
	}

	var anyJSON any
	if err := json.Unmarshal(body, &anyJSON); err != nil {
		return lyricsForm(raw)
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
		if isTTML(line) {
			line = ttmlToLRC(line)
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
