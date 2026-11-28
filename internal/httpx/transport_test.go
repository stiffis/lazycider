package httpx

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"testing"
	"time"
)

func tunedTransport(t *testing.T, o Opts) *http.Transport {
	t.Helper()
	withDefaultTransport(t, &http.Transport{})
	o.Timeout = 5 * time.Second
	c, err := NewClient(o)
	if err != nil {
		t.Fatal(err)
	}
	tr, ok := c.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("transport = %T", c.Transport)
	}
	return tr
}

func TestNET12_DialTimeoutLoopback(t *testing.T) {
	for addr, want := range map[string]time.Duration{
		"127.0.0.1:10767":    loopbackDialTimeout,
		"[::1]:10767":        loopbackDialTimeout,
		"localhost:10767":    loopbackDialTimeout,
		"127.9.9.9:1":        loopbackDialTimeout,
		"cider.example:443":  remoteDialTimeout,
		"10.0.0.7:10767":     remoteDialTimeout,
		"[::ffff:7f00:1]:1":  loopbackDialTimeout,
		"127.0.0.1.nip.io:1": remoteDialTimeout,
	} {
		if got := dialTimeout(addr); got != want {
			t.Errorf("dialTimeout(%q) = %v, want %v", addr, got, want)
		}
	}
	tr := tunedTransport(t, Opts{DialTimeout: time.Nanosecond})
	start := time.Now()
	_, err := tr.DialContext(context.Background(), "tcp", "127.0.0.1:9")
	var ne net.Error
	if err == nil || !errors.As(err, &ne) || !ne.Timeout() {
		t.Fatalf("a dial past its timeout returned %v", err)
	}
	if time.Since(start) > time.Second {
		t.Fatalf("the dial took %v", time.Since(start))
	}
}

func TestNET12_TunedTransportLimits(t *testing.T) {
	tr := tunedTransport(t, Opts{})
	switch {
	case tr.DialContext == nil:
		t.Error("no dial timeout")
	case tr.TLSHandshakeTimeout != 5*time.Second:
		t.Errorf("TLSHandshakeTimeout = %v", tr.TLSHandshakeTimeout)
	case tr.ResponseHeaderTimeout != 5*time.Second:
		t.Errorf("ResponseHeaderTimeout = %v", tr.ResponseHeaderTimeout)
	case tr.MaxIdleConnsPerHost != 2:
		t.Errorf("MaxIdleConnsPerHost = %d", tr.MaxIdleConnsPerHost)
	case tr.IdleConnTimeout != 30*time.Second:
		t.Errorf("IdleConnTimeout = %v", tr.IdleConnTimeout)
	case tr.MaxResponseHeaderBytes != 64<<10:
		t.Errorf("MaxResponseHeaderBytes = %d", tr.MaxResponseHeaderBytes)
	}
	if tr.TLSClientConfig == nil || tr.TLSClientConfig.MinVersion != tls.VersionTLS12 || tr.TLSClientConfig.RootCAs != nil {
		t.Errorf("TLS config = %#v, want system roots with TLS 1.2 or newer", tr.TLSClientConfig)
	}
}

func TestNET12_DialHonoursTheCallerContext(t *testing.T) {
	tr := tunedTransport(t, Opts{})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := tr.DialContext(ctx, "tcp", "127.0.0.1:9"); err == nil {
		t.Fatal("a cancelled dial succeeded")
	}
}
