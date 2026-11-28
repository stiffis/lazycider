package cider

import (
	"context"
	"errors"
	"net"
	"net/url"
	"strconv"
	"strings"

	"github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/httpx"
)

var (
	ErrMissingTrackID = errors.New("missing track id")
	ErrEmptyLyrics    = errors.New("empty lyrics")
	errShape          = errors.New("unexpected response shape")
	errOverCap        = errors.New("response over its cap")
)

type protoError struct{ reason string }

func (e *protoError) Error() string { return e.reason }

func protocol(reason string) error { return &protoError{reason: reason} }

func sizeExceeded(limit int64) error {
	return protocol("response exceeds " + sizeLabel(limit))
}

func sizeLabel(n int64) string {
	switch {
	case n >= 1<<20 && n%(1<<20) == 0:
		return strconv.FormatInt(n>>20, 10) + " MiB"
	case n >= 1<<10 && n%(1<<10) == 0:
		return strconv.FormatInt(n>>10, 10) + " KiB"
	}
	return strconv.FormatInt(n, 10) + " bytes"
}

type wireError struct {
	msg   string
	err   *backend.Error
	cause error
}

func (e *wireError) Error() string { return e.msg }

func (e *wireError) Unwrap() []error { return []error{e.err, e.cause} }

func wrapped(be *backend.Error, cause error) error {
	return &wireError{msg: be.Error(), err: be, cause: cause}
}

func kindForStatus(code int) backend.ErrKind {
	switch code {
	case 401, 403:
		return backend.KindAuth
	case 404:
		return backend.KindNotFound
	case 429:
		return backend.KindRateLimited
	case 503:
		return backend.KindBusy
	case 408, 504:
		return backend.KindTimeout
	}
	return backend.KindUnknown
}

func statusMessage(op string, se *httpx.StatusError) string {
	if op != opRunV3 {
		return se.Error()
	}
	msg := op + " status " + strconv.Itoa(se.Status)
	if se.Snippet != "" {
		msg += ": " + se.Snippet
	}
	return msg
}

func (c *Client) fail(op string, err error) error {
	if err == nil {
		return nil
	}
	var be *backend.Error
	if errors.As(err, &be) {
		return err
	}
	tok := c.auth.Cred.Value
	var se *httpx.StatusError
	var pe *protoError
	switch {
	case errors.As(err, &se):
		e := backend.NewError(op, kindForStatus(se.Status), se.Status, se.Snippet, tok)
		return &wireError{msg: tok.Redact(statusMessage(op, se)), err: e, cause: se}
	case errors.As(err, &pe):
		return wrapped(backend.NewError(op, backend.KindProtocol, 0, pe.reason, tok), err)
	case errors.Is(err, context.Canceled):
		return wrapped(backend.NewError(op, backend.KindTimeout, 0, "canceled", tok), err)
	case errors.Is(err, context.DeadlineExceeded) || isTimeout(err):
		return wrapped(backend.NewError(op, backend.KindTimeout, 0, "timed out", tok), err)
	}
	return wrapped(backend.NewError(op, backend.KindUnreachable, 0, netReason(err), tok), err)
}

func opFor(path string) string {
	path, _, _ = strings.Cut(path, "?")
	switch {
	case strings.HasPrefix(path, "/api/v1/lyrics/"):
		return "lyrics"
	case strings.HasPrefix(path, "/api/v1/playback/"):
		return strings.TrimPrefix(path, "/api/v1/playback/")
	}
	return strings.TrimPrefix(path, "/api/v1/")
}

func isTimeout(err error) bool {
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

func netReason(err error) string {
	var ue *url.Error
	if errors.As(err, &ue) && ue.Err != nil {
		return ue.Err.Error()
	}
	return err.Error()
}
