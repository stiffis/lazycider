package mpd

import (
	"context"
	"strconv"

	"github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/music"
)

const pageSize = 1000

func window(start, end int) string { return number(start) + ":" + number(end) }

func (m *client) Queue(ctx context.Context) (music.Queue, error) {
	queue := music.Queue{Current: -1}
	err := m.use(ctx, "queue", func(ctx context.Context, w *wire) error {
		r, err := w.run(ctx, cmd("status"), cmd("playlistinfo", window(0, pageSize)))
		if err != nil {
			return err
		}
		queue.Current = integer(r[0].get("song"), -1)
		queue.Items = tracks(r[1])
		total := min(maxItems, integer(r[0].get("playlistlength"), 0))
		for start := pageSize; start < total; start += pageSize {
			rs, err := w.run(ctx, cmd("playlistinfo", window(start, min(total, start+pageSize))))
			if err != nil {
				return err
			}
			queue.Items = append(queue.Items, tracks(rs[0])...)
		}
		return nil
	})
	return queue.ResolveCurrent(""), err
}

func (m *client) Remove(ctx context.Context, index int) error {
	if index < 0 {
		return backend.NewError("remove", backend.KindNotFound, 0, "")
	}
	return m.send(ctx, cmd("delete", number(index)))
}

func (m *client) Move(ctx context.Context, from, to int) error {
	if from < 0 || to < 0 {
		return backend.NewError("move", backend.KindNotFound, 0, "")
	}
	return m.send(ctx, cmd("move", number(from), number(to)))
}

func (m *client) Clear(ctx context.Context) error { return m.send(ctx, cmd("clear")) }

func (m *client) PlayNext(ctx context.Context, refs []music.ItemRef) error {
	return m.enqueue(ctx, refs, true)
}

func (m *client) PlayLater(ctx context.Context, refs []music.ItemRef) error {
	return m.enqueue(ctx, refs, false)
}

func (m *client) enqueue(ctx context.Context, refs []music.ItemRef, next bool) error {
	if len(refs) == 0 {
		return nil
	}
	if len(refs) > maxItems {
		return backend.NewError("enqueue", backend.KindRejectedConfig, 0, "too many songs")
	}
	commands := make([]command, 0, len(refs))
	for _, ref := range refs {
		path, ok := refValue(ref, music.KindSong)
		if !ok || !localPath(path) {
			return backend.NewError("enqueue", backend.KindNotFound, 0, "")
		}
		if next {
			commands = append(commands, cmd("addid", path, "+0"))
		} else {
			commands = append(commands, cmd("addid", path))
		}
	}
	if next {
		for i, j := 0, len(commands)-1; i < j; i, j = i+1, j-1 {
			commands[i], commands[j] = commands[j], commands[i]
		}
	}
	return m.send(ctx, commands...)
}

func (m *client) CanPlay(ref music.ItemRef) bool {
	value, ok := refValue(ref, ref.Kind)
	if !ok {
		return false
	}
	switch ref.Kind {
	case music.KindSong, music.KindPlaylist:
		return localPath(value)
	case music.KindAlbum, music.KindArtist:
		return true
	}
	return false
}

func (m *client) Play(ctx context.Context, req music.PlayRequest) error {
	if m.CanPlay(req.Container) && req.Container.Kind != music.KindSong && req.Index >= 0 {
		return m.playContainer(ctx, req.Container, req.Index, req.Shuffle)
	}
	if !m.CanPlay(req.Item) {
		return backend.NewError("play", backend.KindNotFound, 0, "")
	}
	if req.Item.Kind != music.KindSong {
		return m.playContainer(ctx, req.Item, 0, req.Shuffle)
	}
	path, _ := refValue(req.Item, music.KindSong)
	return m.use(ctx, "play", func(ctx context.Context, w *wire) error {
		added, err := w.run(ctx, cmd("addid", path))
		if err != nil {
			return err
		}
		id, err := strconv.ParseUint(added[0].get("Id"), 10, 32)
		if err != nil {
			return errResponse
		}
		_, err = w.run(ctx, cmd("playid", strconv.FormatUint(id, 10)))
		return err
	})
}

func (m *client) playContainer(ctx context.Context, ref music.ItemRef, index int, shuffle bool) error {
	value, _ := refValue(ref, ref.Kind)
	var add command
	switch ref.Kind {
	case music.KindAlbum:
		add = cmd("findadd", "album", value)
	case music.KindArtist:
		add = cmd("findadd", "artist", value)
	case music.KindPlaylist:
		add = cmd("load", value)
	default:
		return backend.NewError("play", backend.KindNotFound, 0, "")
	}
	return m.use(ctx, "play", func(ctx context.Context, w *wire) error {
		rs, err := w.run(ctx, cmd("status"), add, cmd("status"))
		if err != nil {
			return err
		}
		before := integer(rs[0].get("playlistlength"), -1)
		after := integer(rs[2].get("playlistlength"), -1)
		if index < 0 || before < 0 || index >= after-before {
			return backend.NewError("play", backend.KindNotFound, 0, "")
		}
		commands := []command{cmd("play", number(before+index))}
		if shuffle {
			commands = append(commands, cmd("random", "1"))
		}
		_, err = w.run(ctx, commands...)
		return err
	})
}
