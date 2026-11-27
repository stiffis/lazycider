package httpx

import (
	"net/netip"
	"net/url"
	"strconv"
	"strings"
)

const maxBaseLen = 256

type BaseError struct{ Reason string }

func (e *BaseError) Error() string { return "invalid API base: " + e.Reason }

func baseErr(reason string) error { return &BaseError{Reason: reason} }

func ParseBase(raw string) (*url.URL, error) {
	if raw == "" {
		return nil, baseErr("empty")
	}
	if len(raw) > maxBaseLen {
		return nil, baseErr("longer than 256 bytes")
	}
	for i := 0; i < len(raw); i++ {
		if raw[i] < 0x21 || raw[i] == 0x7f {
			return nil, baseErr("contains spaces or control characters")
		}
	}
	if strings.ContainsAny(raw, "?#") {
		return nil, baseErr("query or fragment not allowed")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, baseErr("not a valid URL")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, baseErr("scheme must be http or https")
	}
	if u.Opaque != "" || u.Host == "" {
		return nil, baseErr("missing host")
	}
	if u.User != nil {
		return nil, baseErr("user info not allowed")
	}
	if u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return nil, baseErr("query or fragment not allowed")
	}
	if u.Path != "" && u.Path != "/" {
		return nil, baseErr("path not allowed")
	}
	host := u.Hostname()
	if host == "" {
		return nil, baseErr("missing host")
	}
	if strings.HasSuffix(u.Host, ":") {
		return nil, baseErr("invalid port")
	}
	if p := u.Port(); p != "" {
		n, err := strconv.Atoi(p)
		if err != nil || n < 1 || n > 65535 {
			return nil, baseErr("invalid port")
		}
	}
	if a, err := netip.ParseAddr(host); err == nil && a.IsUnspecified() {
		return nil, baseErr("unspecified address")
	}
	u.Path, u.RawPath = "", ""
	return u, nil
}

func IsLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	a, err := netip.ParseAddr(host)
	if err != nil || a.Zone() != "" {
		return false
	}
	a = a.Unmap()
	if a.Is4() {
		return a.As4()[0] == 127
	}
	return a == netip.IPv6Loopback()
}

func Join(base *url.URL, path string) *url.URL {
	p, q, hasQuery := strings.Cut(path, "?")
	b := *base
	b.User = nil
	b.RawQuery, b.ForceQuery, b.Fragment, b.RawFragment = "", false, "", ""
	if b.Path == "" {
		b.Path, b.RawPath = "/", ""
	}
	u := b.JoinPath(p)
	if hasQuery {
		if _, err := url.ParseQuery(q); err == nil {
			u.RawQuery = q
		}
	}
	return u
}
