package cider

import (
	"bytes"
	"context"
	"crypto/x509"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/stiffis/lazycider/internal/httpx"
	"github.com/stiffis/lazycider/internal/secret"
	"github.com/stiffis/lazycider/internal/text"
)

const defaultBase = "http://localhost:10767"

type Client struct {
	base    *url.URL
	auth    httpx.Auth
	warning string
	http    *http.Client
	tr      *transport
	sf      storefronts
}

func NewFromEnv() *Client {
	c := New(os.Getenv("CIDER_API_BASE"), os.Getenv("CIDER_API_TOKEN"))
	if strings.EqualFold(strings.TrimSpace(os.Getenv("CIDER_API_TOKEN_HEADER")), "apitoken") {
		c.auth.Header = "apitoken"
	}
	return c
}

func New(baseURL, token string) *Client {
	c := newClient(nil)
	c.configure(strings.TrimSpace(baseURL), strings.TrimSpace(token))
	c.setStorefront(os.Getenv("CIDER_STOREFRONT"))
	return c
}

func newClient(rt http.RoundTripper) *Client { return newClientWith(rt, nil) }

func newClientWith(rt http.RoundTripper, roots *x509.CertPool) *Client {
	hc, err := httpx.NewClient(httpx.Opts{Timeout: defaultWire, Transport: rt, CheckRedirect: httpx.SameOriginRedirect, RootCAs: roots})
	if err != nil {
		panic(err)
	}
	return &Client{http: hc, auth: httpx.Auth{Header: "apptoken"}, tr: newTransport()}
}

func (c *Client) configure(raw, token string) {
	if raw == "" {
		raw = defaultBase
	}
	base, err := httpx.ParseBase(raw)
	if err != nil {
		reason := "invalid"
		var be *httpx.BaseError
		if errors.As(err, &be) {
			reason = be.Reason
		}
		c.base, _ = httpx.ParseBase(defaultBase)
		c.warning = "CIDER_API_BASE rejected: " + reason
		return
	}
	c.base = base
	if token == "" {
		return
	}
	value, err := secret.New(token)
	if err != nil {
		c.warning = "CIDER_API_TOKEN rejected: use 1-4096 visible ASCII characters"
		return
	}
	c.bind(value)
}

func (c *Client) bind(value secret.Secret) {
	if c.base.Scheme == "http" && !httpx.IsLoopbackHost(c.base.Hostname()) {
		c.warning = "token not sent over plain http to " + text.Clean(c.base.Host, text.MaxLabel)
		return
	}
	c.auth.Cred = secret.Bound{Origin: secret.Origin(c.base), Value: value}
}

func (c *Client) Warning() string { return c.warning }

type capReader struct {
	r    io.Reader
	left int64
	n    int64
	over bool
}

func (c *capReader) Read(p []byte) (int, error) {
	if c.left <= 0 {
		var one [1]byte
		n, err := c.r.Read(one[:])
		if n > 0 {
			c.over = true
			return 0, errOverCap
		}
		return 0, err
	}
	if int64(len(p)) > c.left {
		p = p[:c.left]
	}
	n, err := c.r.Read(p)
	c.left -= int64(n)
	c.n += int64(n)
	return n, err
}

func readAll(dst *[]byte) func(io.Reader) error {
	return func(r io.Reader) error {
		b, err := io.ReadAll(r)
		*dst = b
		return err
	}
}

func (c *Client) send(ctx context.Context, method, path string, payload []byte, limit int64, in func(io.Reader) error) (int, int64, error) {
	wctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), c.tr.wire)
	defer cancel()
	var body io.Reader
	if payload != nil {
		body = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(wctx, method, httpx.Join(c.base, path).String(), body)
	if err != nil {
		return 0, 0, err
	}
	httpx.Authorize(req, c.auth)
	req.Header.Set("Accept", "application/json")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return resp.StatusCode, 0, httpx.NewStatusError(resp.StatusCode, resp.Body, c.auth.Cred.Value)
	}
	cr := capReader{r: resp.Body, left: limit}
	if in != nil {
		err = in(&cr)
	}
	if cr.over {
		return resp.StatusCode, cr.n, sizeExceeded(limit)
	}
	return resp.StatusCode, cr.n, err
}

func (c *Client) fetch(ctx context.Context, path string, limit int64, decode func([]byte) error) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if err := c.tr.waitSettle(ctx); err != nil {
		return 0, err
	}
	for attempt := 1; ; attempt++ {
		var body []byte
		status, _, err := c.send(ctx, http.MethodGet, path, nil, limit, readAll(&body))
		if err != nil {
			return status, err
		}
		if decode == nil {
			return status, nil
		}
		err = decode(body)
		if !errors.Is(err, errShape) {
			return status, err
		}
		if attempt == shapeAttempts {
			return status, protocol("unexpected Cider response for " + opFor(path))
		}
		if err := c.tr.sleep(ctx, c.tr.retryGap); err != nil {
			return status, err
		}
	}
}

func (c *Client) push(ctx context.Context, path string, payload any, out *[]byte) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	b, err := json.Marshal(payload)
	if err != nil {
		return 0, err
	}
	if err := c.tr.waitSettle(ctx); err != nil {
		return 0, err
	}
	var body []byte
	status, _, err := c.send(ctx, http.MethodPost, path, b, maxControlBody, readAll(&body))
	if err != nil {
		return status, err
	}
	c.tr.settled()
	if t := bytes.TrimSpace(body); len(t) > 0 && !json.Valid(t) {
		return status, protocol("unexpected Cider response for " + opFor(path))
	}
	if out != nil {
		*out = body
	}
	return status, nil
}

func (c *Client) amapi(ctx context.Context, path string, v any) (int64, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	b, err := json.Marshal(map[string]string{"path": path})
	if err != nil {
		return 0, err
	}
	if err := c.tr.waitSettle(ctx); err != nil {
		return 0, err
	}
	var body []byte
	_, n, err := c.send(ctx, http.MethodPost, "/api/v1/amapi/run-v3", b, maxPageBody, readAll(&body))
	if err != nil {
		return n, err
	}
	return n, decodeRunV3(body, v)
}

func (c *Client) get(ctx context.Context, p prio, path string, limit int64, decode func([]byte) error) error {
	err := c.tr.hold(ctx, p, func(ctx context.Context) error {
		_, err := c.fetch(ctx, path, limit, decode)
		return err
	})
	return c.fail(opFor(path), err)
}

func (c *Client) post(ctx context.Context, path string, payload any) error {
	err := c.tr.hold(ctx, prioControl, func(ctx context.Context) error {
		_, err := c.push(ctx, path, payload, nil)
		return err
	})
	return c.fail(opFor(path), err)
}

func (c *Client) doGET(path string) ([]byte, int, error) {
	var body []byte
	var status int
	err := c.tr.hold(context.Background(), prioBulk, func(ctx context.Context) error {
		var err error
		status, err = c.fetch(ctx, path, maxPlaybackBody, func(b []byte) error {
			body = b
			return shapeOf(path, b)
		})
		return err
	})
	return body, status, c.fail(opFor(path), err)
}

func (c *Client) doPOSTJSON(path string, payload any) ([]byte, int, error) {
	var body []byte
	var status int
	err := c.tr.hold(context.Background(), prioBulk, func(ctx context.Context) error {
		var err error
		status, err = c.push(ctx, path, payload, &body)
		return err
	})
	return body, status, c.fail(opFor(path), err)
}

func (c *Client) runV3(ctx context.Context, path string, v any) (int64, error) {
	var n int64
	err := c.tr.hold(ctx, prioBulk, func(ctx context.Context) error {
		var err error
		n, err = c.amapi(ctx, path, v)
		return err
	})
	if err != nil {
		return 0, c.fail(opRunV3, err)
	}
	return n, nil
}

func (c *Client) pages(ctx context.Context, path string, each func([]amResource)) error {
	original := path
	seen := make(map[string]struct{}, 2)
	rows, size := 0, int64(0)
	for page := 0; page < maxPages; page++ {
		if _, dup := seen[path]; dup || !strings.HasPrefix(path, "/v1/") {
			return c.fail(opRunV3, protocol("invalid or repeated pagination path"))
		}
		seen[path] = struct{}{}
		var p amPage
		n, err := c.runV3(ctx, path, &p)
		if err != nil {
			return err
		}
		rows += len(p.rows)
		size += n
		switch {
		case rows > maxTotalRows:
			return c.fail(opRunV3, protocol("more than "+strconv.Itoa(maxTotalRows)+" rows across pages"))
		case size > maxTotalBytes:
			return c.fail(opRunV3, protocol("pages exceed "+sizeLabel(maxTotalBytes)+" in total"))
		}
		each(p.rows)
		next := strings.TrimSpace(p.nextPath())
		if next == "" {
			return nil
		}
		if err := ctx.Err(); err != nil {
			return c.fail(opRunV3, err)
		}
		path = keepLimit(next, original)
	}
	return c.fail(opRunV3, protocol("more than "+strconv.Itoa(maxPages)+" pages"))
}

const opRunV3 = "amapi/run-v3"

func shapeOf(path string, body []byte) error {
	field := ""
	switch path {
	case "/api/v1/playback/now-playing":
		field = "info"
	case "/api/v1/playback/is-playing":
		field = "is_playing"
	case "/api/v1/playback/autoplay", "/api/v1/playback/shuffle-mode", "/api/v1/playback/repeat-mode":
		field = "value"
	case "/api/v1/playback/volume":
		field = "volume"
	case "/api/v1/playback/queue":
		t := bytes.TrimLeft(body, " \t\r\n")
		if len(t) == 0 || t[0] != '[' || !json.Valid(t) {
			return errShape
		}
		return nil
	default:
		return nil
	}
	var envelope map[string]json.RawMessage
	if json.Unmarshal(body, &envelope) != nil {
		return errShape
	}
	raw := strings.TrimSpace(string(envelope[field]))
	ok := true
	switch field {
	case "info":
		ok = raw == "null" || strings.HasPrefix(raw, "{")
	case "is_playing":
		ok = raw == "true" || raw == "false"
	case "value":
		if path == "/api/v1/playback/autoplay" {
			ok = raw == "true" || raw == "false"
		} else {
			_, err := strconv.ParseFloat(raw, 64)
			ok = err == nil
		}
	case "volume":
		_, err := strconv.ParseFloat(strings.Trim(raw, "\""), 64)
		ok = err == nil
	}
	if !ok {
		return errShape
	}
	return nil
}
