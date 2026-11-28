package secret

import (
	"crypto/subtle"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"strings"
	"unicode/utf8"
)

const redacted = "[redacted]"

type Secret struct{ v *string }

var ErrInvalid = errors.New("secret: invalid value")

func New(v string) (Secret, error) {
	if len(v) == 0 || len(v) > 4096 {
		return Secret{}, ErrInvalid
	}
	for i := 0; i < len(v); i++ {
		if v[i] < 0x21 || v[i] > 0x7e {
			return Secret{}, ErrInvalid
		}
	}
	return Secret{v: &v}, nil
}

func NewPassword(v string) (Secret, error) {
	if len(v) == 0 || len(v) > 256 || !utf8.ValidString(v) {
		return Secret{}, ErrInvalid
	}
	for _, r := range v {
		if r < 0x20 || (r >= 0x7f && r <= 0x9f) {
			return Secret{}, ErrInvalid
		}
	}
	return Secret{v: &v}, nil
}

func (s Secret) IsSet() bool { return s.v != nil && *s.v != "" }

func (s Secret) Reveal() string {
	if s.v == nil {
		return ""
	}
	return *s.v
}

func (s Secret) Redact(text string) string {
	if !s.IsSet() {
		return text
	}
	return strings.ReplaceAll(text, *s.v, redacted)
}

func (s Secret) Equal(o Secret) bool {
	if s.IsSet() != o.IsSet() {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(s.Reveal()), []byte(o.Reveal())) == 1
}

func (s Secret) String() string { return redacted }

func (s Secret) GoString() string { return redacted }

func (s Secret) Format(f fmt.State, _ rune) { _, _ = f.Write([]byte(redacted)) }

func (s Secret) MarshalJSON() ([]byte, error) { return []byte(`"` + redacted + `"`), nil }

func (s Secret) MarshalText() ([]byte, error) { return []byte(redacted), nil }

func (s *Secret) UnmarshalJSON([]byte) error { return ErrInvalid }

func (s Secret) LogValue() slog.Value { return slog.StringValue(redacted) }

type Bound struct {
	Origin string
	Value  Secret
}

func Origin(u *url.URL) string {
	if u == nil {
		return ""
	}
	scheme := strings.ToLower(u.Scheme)
	host := strings.ToLower(u.Hostname())
	if scheme == "" || host == "" {
		return ""
	}
	port := u.Port()
	if port == "" {
		switch scheme {
		case "http":
			port = "80"
		case "https":
			port = "443"
		}
	}
	if port == "" {
		return scheme + "://" + host
	}
	return scheme + "://" + net.JoinHostPort(host, port)
}

type Source uint8

const (
	SourceNone Source = iota
	SourceEnv
	SourceEnvFile
	SourceFile
)
