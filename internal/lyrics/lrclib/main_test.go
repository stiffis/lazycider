package lrclib

import (
	"errors"
	"net/http"
	"os"
	"testing"
)

type blockedTransport struct{}

func (blockedTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Body != nil {
		_ = r.Body.Close()
	}
	return nil, errors.New("network disabled in tests")
}

func TestMain(m *testing.M) {
	http.DefaultTransport = blockedTransport{}
	os.Exit(m.Run())
}
