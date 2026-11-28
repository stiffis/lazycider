package cider

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/text"
)

func benchRow(i int) map[string]any {
	id := fmt.Sprintf("i.T%05d", i)
	return map[string]any{
		"id": id, "type": "library-songs", "href": "/v1/me/library/songs/" + id,
		"attributes": map[string]any{
			"name": fmt.Sprintf("Song number %d", i), "artistName": "Some Artist", "albumName": "Some Album",
			"composerName": "Writer One, Writer Two", "genreNames": []string{"Pop", "Music"},
			"durationInMillis": 180000 + i, "trackNumber": i%12 + 1, "discNumber": 1, "hasLyrics": true,
			"releaseDate": "2021-04-02", "isrc": "USAB12100001", "contentRating": "explicit",
			"url":         "https://music.apple.com/us/album/some-album/1?i=" + strconv.Itoa(i),
			"artwork":     map[string]any{"url": "https://is1-ssl.mzstatic.com/image/thumb/x/{w}x{h}bb.jpg", "width": 3000, "height": 3000, "bgColor": "101010", "textColor1": "f0f0f0", "textColor2": "e0e0e0"},
			"playParams":  map[string]any{"id": id, "kind": "song", "isLibrary": true, "reporting": true, "catalogId": "1550000000"},
			"previews":    []any{map[string]any{"url": "https://audio-ssl.itunes.apple.com/preview.m4a"}},
			"audioTraits": []string{"lossless", "lossy-stereo"},
		},
		"_state": map[string]any{"current": 0},
	}
}

func benchQueueBody(n int) []byte {
	rows := make([]any, n)
	for i := range rows {
		rows[i] = benchRow(i)
	}
	b, _ := json.Marshal(rows)
	return b
}

func benchPageBody(n int) []byte {
	rows := make([]any, n)
	for i := range rows {
		rows[i] = benchRow(i)
	}
	b, _ := json.Marshal(map[string]any{"data": map[string]any{"data": rows, "next": "/v1/me/library/playlists/p/tracks?offset=100"}})
	return b
}

func v1ExtractAny(m map[string]any, path ...string) any {
	var cur any = m
	for _, p := range path {
		switch node := cur.(type) {
		case map[string]any:
			cur = node[p]
		case []any:
			if p == "0" && len(node) > 0 {
				cur = node[0]
			} else {
				return nil
			}
		default:
			return nil
		}
	}
	return cur
}

func v1ExtractString(m map[string]any, path ...string) string {
	s, _ := v1ExtractAny(m, path...).(string)
	return s
}

func v1Int(v any) int64 {
	switch n := v.(type) {
	case float64:
		return int64(n)
	case string:
		i, _ := strconv.ParseInt(strings.TrimSpace(n), 10, 64)
		return i
	}
	return 0
}

func v1DecodeQueue(body []byte) ([]music.LegacyTrack, int, error) {
	var shape []json.RawMessage
	if err := json.Unmarshal(body, &shape); err != nil {
		return nil, -1, err
	}
	var raw []map[string]any
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, -1, err
	}
	out := make([]music.LegacyTrack, 0, len(raw))
	current := -1
	for _, item := range raw {
		title := text.Clean(v1ExtractString(item, "attributes", "name"), text.MaxName)
		if title == "" {
			continue
		}
		id := strings.TrimSpace(v1ExtractString(item, "attributes", "playParams", "id"))
		if id == "" {
			id = strings.TrimSpace(v1ExtractString(item, "id"))
		}
		out = append(out, music.LegacyTrack{
			ID: id, Title: title,
			Artist:     text.Clean(v1ExtractString(item, "attributes", "artistName"), text.MaxName),
			Album:      text.Clean(v1ExtractString(item, "attributes", "albumName"), text.MaxName),
			DurationMS: v1Int(v1ExtractAny(item, "attributes", "durationInMillis")),
			URL:        strings.TrimSpace(v1ExtractString(item, "attributes", "url")),
		})
		if st, ok := v1ExtractAny(item, "_state").(map[string]any); ok && v1Int(st["current"]) == 2 && current < 0 {
			current = len(out) - 1
		}
	}
	return out, current, nil
}

func v1DecodePage(body []byte) ([]music.LegacyTrack, string, error) {
	var root map[string]any
	if err := json.Unmarshal(body, &root); err != nil {
		return nil, "", err
	}
	container := root
	if d, ok := root["data"].(map[string]any); ok {
		container = d
	}
	raw, _ := container["data"].([]any)
	out := make([]music.LegacyTrack, 0, len(raw))
	for _, r := range raw {
		it, ok := r.(map[string]any)
		if !ok {
			continue
		}
		title := text.Clean(v1ExtractString(it, "attributes", "name"), text.MaxName)
		if title == "" {
			continue
		}
		out = append(out, music.LegacyTrack{
			ID: strings.TrimSpace(v1ExtractString(it, "id")), Type: strings.TrimSpace(v1ExtractString(it, "type")), Title: title,
			Artist:     text.Clean(v1ExtractString(it, "attributes", "artistName"), text.MaxName),
			Album:      text.Clean(v1ExtractString(it, "attributes", "albumName"), text.MaxName),
			URL:        strings.TrimSpace(v1ExtractString(it, "attributes", "url")),
			DurationMS: v1Int(v1ExtractAny(it, "attributes", "durationInMillis")),
		})
	}
	next, _ := container["next"].(string)
	return out, next, nil
}

func typedDecodeQueue(body []byte) ([]music.LegacyTrack, int, error) {
	rows, err := decodeQueue(body)
	if err != nil {
		return nil, -1, err
	}
	ts, current := queueTracksFrom(rows)
	return ts, current, nil
}

func typedDecodePage(body []byte) ([]music.LegacyTrack, string, error) {
	var p amPage
	if err := decodeRunV3(body, &p); err != nil {
		return nil, "", err
	}
	return appendTracks(make([]music.LegacyTrack, 0, len(p.rows)), p.rows, "songs"), p.nextPath(), nil
}

func TestRES04_TypedDecodersMatchTheV1Decoders(t *testing.T) {
	for _, n := range []int{14, 100} {
		q := benchQueueBody(n)
		a, ac, err1 := v1DecodeQueue(q)
		b, bc, err2 := typedDecodeQueue(q)
		if err1 != nil || err2 != nil || ac != bc || fmt.Sprint(a) != fmt.Sprint(b) {
			t.Fatalf("queue %d: v1 %v/%d/%v, typed %v/%d/%v", n, len(a), ac, err1, len(b), bc, err2)
		}
		p := benchPageBody(n)
		pa, na, err1 := v1DecodePage(p)
		pb, nb, err2 := typedDecodePage(p)
		if err1 != nil || err2 != nil || na != nb || fmt.Sprint(pa) != fmt.Sprint(pb) {
			t.Fatalf("page %d: v1 %v/%q/%v, typed %v/%q/%v", n, len(pa), na, err1, len(pb), nb, err2)
		}
	}
}

func BenchmarkDecodeQueue(b *testing.B) {
	for _, n := range []int{14, 100} {
		body := benchQueueBody(n)
		for name, dec := range map[string]func([]byte) ([]music.LegacyTrack, int, error){"v1": v1DecodeQueue, "typed": typedDecodeQueue} {
			b.Run(fmt.Sprintf("%s/%d", name, n), func(b *testing.B) {
				b.ReportAllocs()
				b.SetBytes(int64(len(body)))
				for b.Loop() {
					if _, _, err := dec(body); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}

func BenchmarkDecodeRunV3Page(b *testing.B) {
	for _, n := range []int{14, 100} {
		body := benchPageBody(n)
		for name, dec := range map[string]func([]byte) ([]music.LegacyTrack, string, error){"v1": v1DecodePage, "typed": typedDecodePage} {
			b.Run(fmt.Sprintf("%s/%d", name, n), func(b *testing.B) {
				b.ReportAllocs()
				b.SetBytes(int64(len(body)))
				for b.Loop() {
					if _, _, err := dec(body); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}
