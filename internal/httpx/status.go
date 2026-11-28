package httpx

import (
	"io"
	"strings"
	"unicode/utf8"

	"github.com/stiffis/lazycider/internal/secret"
	"github.com/stiffis/lazycider/internal/text"
)

const (
	MaxSnippet   = 160
	snippetRead  = 64 << 10
	maxSecretLen = 4096
)

func NewStatusError(status int, body io.Reader, redact ...secret.Secret) *StatusError {
	e := &StatusError{Status: status}
	if status == 401 || status == 403 || body == nil {
		return e
	}
	raw, err := io.ReadAll(io.LimitReader(body, snippetRead+1))
	if err != nil && len(raw) == 0 {
		return e
	}
	truncated := len(raw) > snippetRead
	if truncated {
		raw = raw[:snippetRead]
	}
	s := string(raw)
	for _, r := range redact {
		s = r.Redact(s)
	}
	s = text.Clean(s, snippetRead)
	for _, r := range redact {
		s = r.Redact(s)
	}
	if truncated && len(s) < MaxSnippet+maxSecretLen {
		return e
	}
	e.Snippet = capBytes(s, MaxSnippet)
	return e
}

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
