package cider

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stiffis/lazycider/internal/backend"
)

func tunedTransport(t *testing.T, c *Client) *http.Transport {
	t.Helper()
	tr, ok := c.http.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("transport is %T, want the tuned *http.Transport", c.http.Transport)
	}
	return tr
}

func withRealDefaultTransport(t *testing.T) {
	old := http.DefaultTransport
	http.DefaultTransport = liveTransport
	t.Cleanup(func() { http.DefaultTransport = old })
}

func serverPEM(srv *httptest.Server) []byte {
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw})
}

func TestNET18_NoSkipVerify(t *testing.T) {
	withRealDefaultTransport(t)
	cfg := tunedTransport(t, newClient(nil)).TLSClientConfig
	if cfg == nil || cfg.InsecureSkipVerify || cfg.MinVersion != tls.VersionTLS12 || cfg.RootCAs != nil {
		t.Fatalf("default TLS config = %+v; want system roots, TLS 1.2 minimum, verification on", cfg)
	}
}

func TestNET18_CAFileTrustsOnlyItsRoots(t *testing.T) {
	withRealDefaultTransport(t)
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	defer srv.Close()
	pool, err := caPool(bytes.NewReader(serverPEM(srv)))
	if err != nil {
		t.Fatal(err)
	}
	trusted := newClientWith(nil, pool)
	cfg := tunedTransport(t, trusted).TLSClientConfig
	if cfg.RootCAs != pool || cfg.InsecureSkipVerify || cfg.MinVersion != tls.VersionTLS12 {
		t.Fatalf("caFile TLS config = %+v", cfg)
	}
	resp, err := trusted.http.Get(srv.URL)
	if err != nil {
		t.Fatalf("the caFile root was not trusted: %v", err)
	}
	resp.Body.Close()
	if _, err := newClient(nil).http.Get(srv.URL); err == nil {
		t.Fatal("a self-signed server was trusted without a caFile")
	}
}

func TestNET18_CAFileIsBoundedAndMustBePEM(t *testing.T) {
	if _, err := caPool(strings.NewReader("not a certificate")); !errors.Is(err, errCAFile) {
		t.Fatalf("garbage caFile = %v", err)
	}
	big := "-----BEGIN CERTIFICATE-----\n" + strings.Repeat("A", maxCAFile) + "\n-----END CERTIFICATE-----\n"
	if _, err := caPool(strings.NewReader(big)); !errors.Is(err, errCASize) {
		t.Fatalf("oversized caFile = %v", err)
	}
	for _, bad := range []string{"relative/ca.pem", "ca.pem", "/tmp/a\x00b"} {
		if validateCAFile(bad) == nil {
			t.Errorf("caFile %q accepted", bad)
		}
	}
	if validateCAFile("") != nil || validateCAFile("/etc/ssl/ca.pem") != nil {
		t.Fatal("an empty or absolute caFile was rejected")
	}
}

func TestNET18_DescriptorCAFileOption(t *testing.T) {
	var opt *backend.Option
	for i, o := range Descriptor().Options {
		if o.Key == OptCAFile {
			opt = &Descriptor().Options[i]
		}
	}
	if opt == nil || opt.Kind != backend.OptPath || opt.Validate == nil {
		t.Fatalf("caFile option = %+v", opt)
	}
	calls := 0
	env := backend.Env{HTTP: mockTransport(func(*http.Request) (*http.Response, error) { calls++; return reply(200, `{}`), nil })}
	for _, path := range []string{"relative.pem", "/nonexistent/lazycider-ca.pem"} {
		_, err := open(context.Background(), map[string]string{OptCAFile: path}, env)
		var be *backend.Error
		if !errors.As(err, &be) || be.Kind != backend.KindRejectedConfig || !strings.Contains(be.Reason, OptCAFile) {
			t.Fatalf("open with caFile %q = %v", path, err)
		}
	}
	if calls != 0 {
		t.Fatalf("a rejected caFile made %d requests", calls)
	}
	if _, err := open(context.Background(), map[string]string{OptCAFile: "  "}, env); err != nil {
		t.Fatalf("an empty caFile failed open: %v", err)
	}
}
