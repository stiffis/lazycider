package mpd

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/stiffis/lazycider/internal/backend"
)

const (
	commandTimeout = 2 * time.Second
	maxLine        = 64 << 10
	maxReply       = 4 << 20
	maxItems       = 10_000
	maxFields      = 100_000
	maxChunk       = 8 << 20
	maxArtwork     = 20 << 20
)

var errResponse = errors.New("mpd: invalid or oversized response")

type field struct{ key, value string }

type reply struct {
	fields []field
	binary []byte
}

func (r reply) get(key string) string {
	for _, f := range r.fields {
		if f.key == key {
			return f.value
		}
	}
	return ""
}

type ack struct {
	code    int
	message string
}

func (*ack) Error() string { return "mpd: command rejected" }

type wire struct {
	net.Conn
	reader       *bufio.Reader
	noListWindow bool
}

func newWire(conn net.Conn) *wire {
	return &wire{Conn: conn, reader: bufio.NewReaderSize(conn, maxLine)}
}

func (w *wire) deadline(ctx context.Context, timeout time.Duration) (func(), error) {
	at := time.Now().Add(timeout)
	if limit, ok := ctx.Deadline(); ok && limit.Before(at) {
		at = limit
	}
	if err := w.SetDeadline(at); err != nil {
		return nil, err
	}
	done := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		_ = w.SetDeadline(time.Now())
		close(done)
	})
	return func() {
		if !stop() {
			<-done
		}
	}, nil
}

func (w *wire) hello(ctx context.Context) error {
	finish, err := w.deadline(ctx, commandTimeout)
	if err != nil {
		return err
	}
	defer finish()
	line, err := w.reader.ReadSlice('\n')
	if err != nil {
		return err
	}
	if !strings.HasPrefix(string(line), "OK MPD ") {
		return errResponse
	}
	return nil
}

func (w *wire) run(ctx context.Context, commands ...command) ([]reply, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	data, err := encode(commands)
	if err != nil {
		return nil, err
	}
	finish, err := w.deadline(ctx, commandTimeout)
	if err != nil {
		return nil, err
	}
	defer finish()
	if _, err := io.WriteString(w, data); err != nil {
		return nil, err
	}
	binary := len(commands) == 1 && (commands[0].name == "albumart" || commands[0].name == "readpicture")
	return readReplies(w.reader, len(commands), binary)
}

func readReplies(reader *bufio.Reader, n int, binary bool) ([]reply, error) {
	out := make([]reply, n)
	index, budget, items, fields := 0, maxReply, 0, 0
	for budget > 0 {
		raw, err := reader.ReadSlice('\n')
		if err != nil {
			if errors.Is(err, bufio.ErrBufferFull) {
				return nil, errResponse
			}
			return nil, err
		}
		budget -= len(raw)
		if budget < 0 {
			return nil, errResponse
		}
		line := strings.TrimSuffix(string(raw), "\n")
		switch {
		case line == "OK":
			if (n > 1 && index != n) || (n == 1 && index != 0) {
				return nil, errResponse
			}
			return out, nil
		case line == "list_OK" && n > 1 && index < n:
			index++
			continue
		case strings.HasPrefix(line, "ACK "):
			return nil, parseACK(line)
		}
		key, value, ok := strings.Cut(line, ": ")
		if !ok || key == "" || index >= len(out) {
			return nil, errResponse
		}
		r := &out[index]
		if key == "binary" {
			size, err := strconv.Atoi(value)
			if !binary || err != nil || size < 0 || size > maxChunk || r.binary != nil {
				return nil, errResponse
			}
			r.binary = make([]byte, size)
			if _, err := io.ReadFull(reader, r.binary); err != nil {
				return nil, err
			}
			end, err := reader.ReadByte()
			if err != nil || end != '\n' {
				return nil, errResponse
			}
			continue
		}
		if key == "file" || key == "playlist" || key == "directory" {
			items++
			if items > maxItems {
				return nil, errResponse
			}
		}
		fields++
		if fields > maxFields {
			return nil, errResponse
		}
		r.fields = append(r.fields, field{key, value})
	}
	return nil, errResponse
}

func parseACK(line string) error {
	if !strings.HasPrefix(line, "ACK [") {
		return errResponse
	}
	code, after, ok := strings.Cut(line[len("ACK ["):], "@")
	if !ok {
		return errResponse
	}
	n, err := strconv.Atoi(code)
	_, msg, found := strings.Cut(after, "} ")
	if err != nil || !found {
		return errResponse
	}
	return &ack{code: n, message: msg}
}

func (m *client) failure(ctx context.Context, op string, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	var reject *ack
	if errors.As(err, &reject) {
		kind := backend.KindProtocol
		switch reject.code {
		case 3, 4:
			kind = backend.KindAuth
		case 5:
			kind = backend.KindUnsupported
		case 50:
			kind = backend.KindNotFound
		}
		message := reject.message
		if m.password.IsSet() || kind == backend.KindAuth {
			message = ""
		}
		return backend.NewError(op, kind, reject.code, message)
	}
	var netErr net.Error
	switch {
	case errors.As(err, &netErr) && netErr.Timeout():
		return backend.NewError(op, backend.KindTimeout, 0, "")
	case errors.Is(err, errResponse), errors.Is(err, errArgument):
		return backend.NewError(op, backend.KindProtocol, 0, "")
	}
	var typed *backend.Error
	if errors.As(err, &typed) {
		return typed
	}
	return backend.NewError(op, backend.KindUnreachable, 0, "")
}
