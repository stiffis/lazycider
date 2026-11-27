package httpx

import (
	"errors"
	"net/http"
	"strings"

	"github.com/stiffis/lazycider/internal/secret"
)

var (
	errTooManyRedirects = errors.New("httpx: too many redirects")
	errCrossOrigin      = errors.New("httpx: redirect outside API origin refused")
	errHostNotAllowed   = errors.New("httpx: redirect to a host outside the allowlist refused")
)

func SameOriginRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return errTooManyRedirects
	}
	if len(via) == 0 {
		return nil
	}
	origin := secret.Origin(via[0].URL)
	if origin == "" || secret.Origin(req.URL) != origin {
		return errCrossOrigin
	}
	return nil
}

func HostAllowlist(hosts []string, maxHops int) func(*http.Request, []*http.Request) error {
	allowed := make(map[string]bool, len(hosts))
	for _, h := range hosts {
		allowed[strings.ToLower(h)] = true
	}
	return func(req *http.Request, via []*http.Request) error {
		if len(via) >= maxHops {
			return errTooManyRedirects
		}
		if !allowed[strings.ToLower(req.URL.Hostname())] {
			return errHostNotAllowed
		}
		return nil
	}
}
