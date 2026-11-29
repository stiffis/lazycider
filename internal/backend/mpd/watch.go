package mpd

import (
	"context"
	"io"
	"time"

	"github.com/stiffis/lazycider/internal/music"
)

func (m *client) Watch(ctx context.Context) (<-chan music.Change, error) {
	m.closeMu.Lock()
	defer m.closeMu.Unlock()
	if m.closed {
		return nil, context.Canceled
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	ctx, done := m.joinedContext(ctx)
	out := make(chan music.Change, 1)
	m.watches.Add(1)
	go func() {
		defer m.watches.Done()
		defer done()
		defer close(out)
		m.watch(ctx, out)
	}()
	return out, nil
}

func (m *client) watch(ctx context.Context, out chan<- music.Change) {
	backoff := time.Second
	reconnect := false
	for ctx.Err() == nil {
		w, err := m.dial(ctx)
		if err == nil {
			if reconnect && !emit(ctx, out, music.Change{Fields: music.FieldsAll, Queue: true, Library: true}) {
				w.Close()
				return
			}
			m.listen(ctx, w, out)
			w.Close()
		}
		reconnect = true
		timer := time.NewTimer(backoff)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
		backoff = min(30*time.Second, backoff*2)
	}
}

func (m *client) listen(ctx context.Context, w *wire, out chan<- music.Change) {
	for ctx.Err() == nil {
		if err := w.SetWriteDeadline(time.Now().Add(commandTimeout)); err != nil {
			return
		}
		request, _ := encode([]command{cmd("idle", "player", "mixer", "options", "playlist", "database", "stored_playlist")})
		if _, err := io.WriteString(w, request); err != nil {
			return
		}
		if err := w.SetReadDeadline(time.Now().Add(5 * time.Minute)); err != nil {
			return
		}
		cancelled := make(chan struct{})
		stop := context.AfterFunc(ctx, func() {
			_ = w.SetDeadline(time.Now().Add(100 * time.Millisecond))
			noidle, _ := encode([]command{cmd("noidle")})
			_, _ = io.WriteString(w, noidle)
			close(cancelled)
		})
		r, err := readReplies(w.reader, 1, false)
		if !stop() {
			<-cancelled
		}
		if err != nil || ctx.Err() != nil {
			return
		}
		var c music.Change
		for _, field := range r[0].fields {
			if field.key != "changed" {
				continue
			}
			switch field.value {
			case "player":
				c.Fields |= music.FieldTrack | music.FieldPosition | music.FieldState | music.FieldQuality
			case "mixer":
				c.Fields |= music.FieldVolume
			case "options":
				c.Fields |= music.FieldShuffle | music.FieldRepeat
			case "playlist":
				c.Queue = true
			case "database", "stored_playlist":
				c.Library = true
			}
		}
		if c != (music.Change{}) && !emit(ctx, out, c) {
			return
		}
	}
}

func emit(ctx context.Context, out chan<- music.Change, c music.Change) bool {
	select {
	case <-ctx.Done():
		return false
	case out <- c:
		return true
	}
}
