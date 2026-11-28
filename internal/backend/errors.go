package backend

import (
	"errors"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/stiffis/lazycider/internal/secret"
	"github.com/stiffis/lazycider/internal/text"
)

type ErrKind uint8

const (
	KindUnknown ErrKind = iota
	KindAuth
	KindUnreachable
	KindTimeout
	KindProtocol
	KindNotFound
	KindRateLimited
	KindBusy
	KindUnsupported
	KindRejectedConfig
)

func (k ErrKind) name() string {
	switch k {
	case KindAuth:
		return "unauthorized"
	case KindUnreachable:
		return "unreachable"
	case KindTimeout:
		return "timeout"
	case KindProtocol:
		return "protocol error"
	case KindNotFound:
		return "not found"
	case KindRateLimited:
		return "rate limited"
	case KindBusy:
		return "busy"
	case KindUnsupported:
		return "unsupported"
	case KindRejectedConfig:
		return "rejected config"
	}
	return "error"
}

type Error struct {
	Op     string
	Kind   ErrKind
	Status int
	Reason string
}

const maxOp = 64

func capBytes(s string, n int) string {
	if len(s) <= n {
		return s
	}
	i := n
	for i > 0 && !utf8.RuneStart(s[i]) {
		i--
	}
	return strings.TrimRight(s[:i], " ")
}

func NewError(op string, kind ErrKind, status int, reason string, redact ...secret.Secret) *Error {
	if status == 401 || status == 403 {
		reason = ""
	}
	for _, s := range redact {
		reason = s.Redact(reason)
		op = s.Redact(op)
	}
	reason = text.Clean(reason, text.MaxReason)
	for _, s := range redact {
		reason = s.Redact(reason)
	}
	return &Error{
		Op:     capBytes(text.Clean(op, maxOp), maxOp),
		Kind:   kind,
		Status: status,
		Reason: capBytes(reason, text.MaxReason),
	}
}

func (e *Error) Error() string {
	var b strings.Builder
	b.Grow(len(e.Op) + len(e.Reason) + 32)
	if e.Op != "" {
		b.WriteString(e.Op)
		b.WriteString(": ")
	}
	b.WriteString(e.Kind.name())
	if e.Status != 0 {
		b.WriteString(" (status ")
		b.WriteString(strconv.Itoa(e.Status))
		b.WriteByte(')')
	}
	if e.Reason != "" {
		b.WriteString(": ")
		b.WriteString(e.Reason)
	}
	return b.String()
}

func (e *Error) Is(target error) bool {
	switch target {
	case ErrUnauthorized:
		return e.Kind == KindAuth
	case ErrDisconnected:
		return e.Kind == KindUnreachable || e.Kind == KindTimeout
	case ErrBusy:
		return e.Kind == KindBusy
	case ErrUnsupported:
		return e.Kind == KindUnsupported
	}
	return false
}

var (
	ErrUnsupported  = errors.New("unsupported by this backend")
	ErrDisconnected = errors.New("backend unreachable")
	ErrUnauthorized = errors.New("backend rejected credentials")
	ErrBusy         = errors.New("backend busy")
)
