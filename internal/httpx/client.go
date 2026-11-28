package httpx

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"net/http"
	"syscall"
	"time"
)

type Opts struct {
	Timeout       time.Duration
	Transport     http.RoundTripper
	CheckRedirect func(*http.Request, []*http.Request) error
	DialControl   func(network, address string, c syscall.RawConn) error
	DialTimeout   time.Duration
	HeaderTimeout time.Duration
	HTTPSOnly     bool
	NoProxy       bool
	RootCAs       *x509.CertPool
}

var ErrNoTimeout = errors.New("httpx: client without timeout")

var errPlainHTTP = errors.New("httpx: plain http refused")

func NewClient(o Opts) (*http.Client, error) {
	if o.Timeout <= 0 {
		return nil, ErrNoTimeout
	}
	rt := o.Transport
	if rt == nil {
		if def, ok := http.DefaultTransport.(*http.Transport); ok {
			rt = tune(def.Clone(), o)
		}
	}
	redirect := o.CheckRedirect
	if o.HTTPSOnly {
		rt = httpsOnly{next: rt}
		redirect = httpsOnlyRedirect(redirect)
	}
	return &http.Client{Timeout: o.Timeout, Transport: rt, CheckRedirect: redirect}, nil
}

const (
	remoteDialTimeout      = 2 * time.Second
	loopbackDialTimeout    = 500 * time.Millisecond
	tlsHandshakeTimeout    = 5 * time.Second
	responseHeaderTimeout  = 5 * time.Second
	maxIdleConnsPerHost    = 2
	idleConnTimeout        = 30 * time.Second
	maxResponseHeaderBytes = 64 << 10
)

func tune(t *http.Transport, o Opts) *http.Transport {
	if o.NoProxy {
		t.Proxy = nil
	}
	d := &net.Dialer{KeepAlive: 30 * time.Second, Control: o.DialControl}
	fixed := o.DialTimeout
	t.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		timeout := fixed
		if timeout <= 0 {
			timeout = dialTimeout(addr)
		}
		ctx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		return d.DialContext(ctx, network, addr)
	}
	t.TLSHandshakeTimeout = tlsHandshakeTimeout
	t.ResponseHeaderTimeout = responseHeaderTimeout
	if o.HeaderTimeout > 0 {
		t.ResponseHeaderTimeout = o.HeaderTimeout
	}
	t.MaxIdleConnsPerHost = maxIdleConnsPerHost
	t.IdleConnTimeout = idleConnTimeout
	t.MaxResponseHeaderBytes = maxResponseHeaderBytes
	t.TLSClientConfig = &tls.Config{RootCAs: o.RootCAs, MinVersion: tls.VersionTLS12}
	return t
}

func dialTimeout(addr string) time.Duration {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		host = addr
	}
	if IsLoopbackHost(host) {
		return loopbackDialTimeout
	}
	return remoteDialTimeout
}

type httpsOnly struct{ next http.RoundTripper }

func (h httpsOnly) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL == nil || r.URL.Scheme != "https" {
		if r.Body != nil {
			_ = r.Body.Close()
		}
		return nil, errPlainHTTP
	}
	next := h.next
	if next == nil {
		next = http.DefaultTransport
	}
	return next.RoundTrip(r)
}

func httpsOnlyRedirect(next func(*http.Request, []*http.Request) error) func(*http.Request, []*http.Request) error {
	return func(req *http.Request, via []*http.Request) error {
		if req.URL.Scheme != "https" {
			return errPlainHTTP
		}
		if next != nil {
			return next(req, via)
		}
		if len(via) >= 10 {
			return errTooManyRedirects
		}
		return nil
	}
}
