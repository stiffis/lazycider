package httpx

import (
	"net/http"

	"github.com/stiffis/lazycider/internal/secret"
)

type Auth struct {
	Header string
	Cred   secret.Bound
}

func Authorize(req *http.Request, a Auth) bool {
	if req == nil || req.URL == nil || a.Header == "" || !a.Cred.Value.IsSet() {
		return false
	}
	if a.Cred.Origin == "" || secret.Origin(req.URL) != a.Cred.Origin {
		return false
	}
	req.Header.Set(a.Header, a.Cred.Value.Reveal())
	return true
}
