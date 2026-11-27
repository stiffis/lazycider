package httpx

import (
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

func tune(t *http.Transport, o Opts) *http.Transport {
	if o.NoProxy {
		t.Proxy = nil
	}
	if o.DialControl != nil || o.DialTimeout > 0 {
		timeout := o.DialTimeout
		if timeout <= 0 {
			timeout = 30 * time.Second
		}
		d := &net.Dialer{Timeout: timeout, KeepAlive: 30 * time.Second, Control: o.DialControl}
		t.DialContext = d.DialContext
	}
	if o.RootCAs != nil {
		t.TLSClientConfig = &tls.Config{RootCAs: o.RootCAs, MinVersion: tls.VersionTLS12}
	}
	return t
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
