package lyrics

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stiffis/lazycider/internal/clock"
)

type remoteTransport func(*http.Request) (*http.Response, error)

func (rt remoteTransport) RoundTrip(req *http.Request) (*http.Response, error) { return rt(req) }

func TestREQ04RES_429RetryAfter(t *testing.T) {
	clk := clock.NewFake(time.Now())
	calls := 0
	transport := remoteTransport(func(*http.Request) (*http.Response, error) {
		calls++
		resp := &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("{}"))}
		if calls == 1 {
			resp.StatusCode = http.StatusTooManyRequests
			resp.Header.Set("Retry-After", "3600")
		}
		return resp, nil
	})
	r := NewRemote(Env{HTTP: transport, Clock: clk}, []string{"provider.test"})
	get := func() error {
		_, err := r.Get(t.Context(), "https://provider.test/lyrics")
		return err
	}
	if err := get(); !errors.Is(err, errRateLimited) || calls != 1 {
		t.Fatalf("initial request: %v, %d calls", err, calls)
	}
	clk.Advance(10*time.Minute - time.Second)
	if err := get(); !errors.Is(err, errRateLimited) || calls != 1 {
		t.Fatalf("during backoff: %v, %d calls", err, calls)
	}
	clk.Advance(time.Second)
	for range providerBurst {
		if err := get(); err != nil {
			t.Fatal(err)
		}
	}
	if err := get(); !errors.Is(err, errRateLimited) || calls != 1+providerBurst {
		t.Fatalf("burst exceeded: %v, %d calls", err, calls)
	}
	clk.Advance(time.Second)
	if err := get(); err != nil || calls != 2+providerBurst {
		t.Fatalf("token did not refill: %v, %d calls", err, calls)
	}
}

func TestNET07_ProviderRejectsCredentialsAndOffHostRequests(t *testing.T) {
	transport := remoteTransport(func(r *http.Request) (*http.Response, error) {
		t.Fatalf("unapproved request reached the HTTP transport: %s", r.URL.Host)
		return nil, nil
	})
	r := NewRemote(Env{HTTP: transport}, []string{"provider.test"})
	for _, url := range []string{"http://provider.test/lyrics", "https://other.test/lyrics", "https://user:password@provider.test/lyrics", "https://provider.test:8443/lyrics"} {
		if _, err := r.Get(t.Context(), url); err == nil {
			t.Errorf("request was accepted")
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := r.Get(ctx, "https://provider.test/lyrics"); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled request: %v", err)
	}
}
