package mpd

import (
	"bytes"
	"context"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"time"

	"github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/text"
)

const maxSidecarBytes = 256 << 10

func (m *client) Lyrics(ctx context.Context, song music.Track) (music.Lyrics, error) {
	if err := ctx.Err(); err != nil {
		return music.Lyrics{}, err
	}
	path, ok := refValue(song.Ref, music.KindSong)
	if m.files == nil || !ok || !localPath(path) {
		return music.Lyrics{}, music.ErrNoLyrics
	}
	name := strings.TrimSuffix(path, filepath.Ext(path)) + ".lrc"
	f, _, err := m.files.OpenRegular(name, maxSidecarBytes, false)
	if err != nil {
		return music.Lyrics{}, music.ErrNoLyrics
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, maxSidecarBytes+1))
	if err != nil || len(raw) > maxSidecarBytes {
		return music.Lyrics{}, music.ErrNoLyrics
	}
	if err := ctx.Err(); err != nil {
		return music.Lyrics{}, err
	}
	var clean strings.Builder
	lines := 0
	for line := range strings.SplitSeq(strings.TrimPrefix(string(raw), "\ufeff"), "\n") {
		if lines == 5000 {
			break
		}
		clean.WriteString(text.Clean(line, text.MaxLyricLine))
		clean.WriteByte('\n')
		lines++
	}
	doc := music.ParseLyrics(clean.String(), "MPD")
	if doc.Text == "" && len(doc.Lines) == 0 {
		return music.Lyrics{}, music.ErrNoLyrics
	}
	return doc, nil
}

func (m *client) Artwork(ctx context.Context, ref music.ArtworkRef, _ int) (io.ReadCloser, error) {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	path, ok := refValue(music.ItemRef{ID: ref.Key, Kind: music.KindSong, Origin: music.OriginLocal}, music.KindSong)
	if !ok || !localPath(path) {
		return nil, backend.NewError("artwork", backend.KindNotFound, 0, "")
	}
	if m.files != nil {
		for _, name := range []string{"cover.jpg", "folder.jpg", "front.png"} {
			f, _, err := m.files.OpenRegular(filepath.Join(filepath.Dir(path), name), maxArtwork, false)
			if err == nil {
				return f, nil
			}
		}
	}
	var data []byte
	err := m.use(ctx, "artwork", func(ctx context.Context, w *wire) error {
		if _, err := w.run(ctx, cmd("binarylimit", number(maxChunk))); err != nil {
			var rejected *ack
			if !errors.As(err, &rejected) || (rejected.code != 2 && rejected.code != 5) {
				return err
			}
		}
		var err error
		data, err = readPicture(ctx, w, "readpicture", path)
		var rejected *ack
		if errors.As(err, &rejected) && (rejected.code == 5 || rejected.code == 50) {
			data, err = readPicture(ctx, w, "albumart", path)
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return io.NopCloser(bytes.NewReader(data)), nil
}

func readPicture(ctx context.Context, w *wire, commandName, path string) ([]byte, error) {
	var data []byte
	for range 4096 {
		rs, err := w.run(ctx, cmd(commandName, path, number(len(data))))
		if err != nil {
			return nil, err
		}
		chunk := rs[0]
		size := integer(chunk.get("size"), -1)
		if size < 1 || size > maxArtwork || len(chunk.binary) == 0 || len(chunk.binary) > size-len(data) {
			if len(data) == 0 && size <= 0 && len(chunk.binary) == 0 {
				return nil, &ack{code: 50}
			}
			return nil, errResponse
		}
		if data == nil {
			data = make([]byte, 0, size)
		} else if size != cap(data) {
			return nil, errResponse
		}
		data = append(data, chunk.binary...)
		if len(data) == size {
			return data, nil
		}
	}
	return nil, errResponse
}
