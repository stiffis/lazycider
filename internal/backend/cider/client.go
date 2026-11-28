package cider

import (
	"bytes"
	"context"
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
	return c
}

func newClient(rt http.RoundTripper) *Client {
	hc, err := httpx.NewClient(httpx.Opts{Timeout: defaultWire, Transport: rt, CheckRedirect: httpx.SameOriginRedirect})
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

func (c *Client) send(ctx context.Context, method, path string, payload []byte) ([]byte, int, error) {
	wctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), c.tr.wire)
	defer cancel()
	var body io.Reader
	if payload != nil {
		body = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(wctx, method, httpx.Join(c.base, path).String(), body)
	if err != nil {
		return nil, 0, err
	}
	httpx.Authorize(req, c.auth)
	req.Header.Set("Accept", "application/json")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, resp.StatusCode, httpx.NewStatusError(resp.StatusCode, resp.Body, c.auth.Cred.Value)
	}
	b, err := readResponseBody(resp.Body)
	if err != nil {
		return nil, resp.StatusCode, err
	}
	return b, resp.StatusCode, nil
}

func (c *Client) fetch(ctx context.Context, path string) ([]byte, int, error) {
	if err := c.tr.waitSettle(ctx); err != nil {
		return nil, 0, err
	}
	for attempt := 1; ; attempt++ {
		body, status, err := c.send(ctx, http.MethodGet, path, nil)
		if err != nil || validPlaybackResponse(path, body) {
			return body, status, err
		}
		if attempt == shapeAttempts {
			return nil, status, protocol("unexpected Cider response for " + opFor(path))
		}
		if err := c.tr.sleep(ctx, c.tr.retryGap); err != nil {
			return nil, status, err
		}
	}
}

func (c *Client) push(ctx context.Context, path string, payload any) ([]byte, int, error) {
	b, err := json.Marshal(payload)
	if err != nil {
		return nil, 0, err
	}
	if err := c.tr.waitSettle(ctx); err != nil {
		return nil, 0, err
	}
	body, status, err := c.send(ctx, http.MethodPost, path, b)
	if err != nil {
		return body, status, err
	}
	c.tr.settled()
	if t := bytes.TrimSpace(body); len(t) > 0 && !json.Valid(t) {
		return nil, status, protocol("unexpected Cider response for " + opFor(path))
	}
	return body, status, nil
}

func (c *Client) amapi(ctx context.Context, path string) (map[string]any, error) {
	b, err := json.Marshal(map[string]string{"path": path})
	if err != nil {
		return nil, err
	}
	if err := c.tr.waitSettle(ctx); err != nil {
		return nil, err
	}
	body, _, err := c.send(ctx, http.MethodPost, "/api/v1/amapi/run-v3", b)
	if err != nil {
		return nil, err
	}
	var root map[string]any
	if err := json.Unmarshal(body, &root); err != nil {
		return nil, protocol("invalid run-v3 body")
	}
	return root, nil
}

func (c *Client) get(ctx context.Context, p prio, path string) ([]byte, error) {
	var out []byte
	err := c.tr.hold(ctx, p, func(ctx context.Context) error {
		b, _, err := c.fetch(ctx, path)
		out = b
		return err
	})
	if err != nil {
		return nil, c.fail(opFor(path), err)
	}
	return out, nil
}

func (c *Client) post(ctx context.Context, path string, payload any) ([]byte, error) {
	var out []byte
	err := c.tr.hold(ctx, prioControl, func(ctx context.Context) error {
		b, _, err := c.push(ctx, path, payload)
		out = b
		return err
	})
	if err != nil {
		return nil, c.fail(opFor(path), err)
	}
	return out, nil
}

func (c *Client) doGET(path string) ([]byte, int, error) {
	var body []byte
	var status int
	err := c.tr.hold(context.Background(), prioBulk, func(ctx context.Context) error {
		var err error
		body, status, err = c.fetch(ctx, path)
		return err
	})
	return body, status, c.fail(opFor(path), err)
}

func (c *Client) doPOSTJSON(path string, payload any) ([]byte, int, error) {
	var body []byte
	var status int
	err := c.tr.hold(context.Background(), prioBulk, func(ctx context.Context) error {
		var err error
		body, status, err = c.push(ctx, path, payload)
		return err
	})
	return body, status, c.fail(opFor(path), err)
}

func (c *Client) runV3(ctx context.Context, path string) (map[string]any, error) {
	var out map[string]any
	err := c.tr.hold(ctx, prioBulk, func(ctx context.Context) error {
		root, err := c.amapi(ctx, path)
		out = root
		return err
	})
	if err != nil {
		return nil, c.fail(opRunV3, err)
	}
	return out, nil
}

func normalizeArtworkURL(raw string) string {
	if strings.TrimSpace(raw) == "" {
		return ""
	}
	replaced := strings.ReplaceAll(raw, "{w}", "600")
	replaced = strings.ReplaceAll(replaced, "{h}", "600")
	replaced = strings.ReplaceAll(replaced, "{f}", "jpg")
	return replaced
}

func parseRunV3DataAndNext(root map[string]any) ([]map[string]any, string) {
	if root == nil {
		return nil, ""
	}

	container := root
	if dataObj, ok := root["data"].(map[string]any); ok {
		container = dataObj
	}

	raw, _ := container["data"].([]any)
	rows := make([]map[string]any, 0, len(raw))
	for _, it := range raw {
		if m, ok := it.(map[string]any); ok {
			rows = append(rows, m)
		}
	}
	next, _ := container["next"].(string)
	return rows, next
}

func extractMapAny(m map[string]any, path ...string) any {
	var cur any = m
	for _, p := range path {
		switch node := cur.(type) {
		case map[string]any:
			cur = node[p]
		case []any:
			if p == "0" && len(node) > 0 {
				cur = node[0]
			} else {
				return nil
			}
		default:
			return nil
		}
	}
	return cur
}

func extractMapString(m map[string]any, path ...string) string {
	v := extractMapAny(m, path...)
	s, _ := v.(string)
	return s
}

func anyToInt64(v any) (int64, bool) {
	switch n := v.(type) {
	case int:
		return int64(n), true
	case int64:
		return n, true
	case float64:
		return int64(n), true
	case string:
		i, err := strconv.ParseInt(strings.TrimSpace(n), 10, 64)
		if err == nil {
			return i, true
		}
	case json.Number:
		i, err := n.Int64()
		if err == nil {
			return i, true
		}
	}
	return 0, false
}

const (
	opRunV3          = "amapi/run-v3"
	maxResponseBytes = 8 * 1024 * 1024
)

func readResponseBody(r io.Reader) ([]byte, error) {
	body, err := io.ReadAll(io.LimitReader(r, maxResponseBytes+1))
	if err != nil {
		return nil, err
	}
	if len(body) > maxResponseBytes {
		return nil, sizeExceeded(maxResponseBytes)
	}
	return body, nil
}

func validPlaybackResponse(path string, body []byte) bool {
	field := ""
	switch path {
	case "/api/v1/playback/now-playing":
		field = "info"
	case "/api/v1/playback/is-playing":
		field = "is_playing"
	case "/api/v1/playback/autoplay":
		field = "value"
	case "/api/v1/playback/volume":
		field = "volume"
	case "/api/v1/playback/queue":
		var rows []json.RawMessage
		return json.Unmarshal(body, &rows) == nil
	default:
		return true
	}
	var envelope map[string]json.RawMessage
	if json.Unmarshal(body, &envelope) != nil {
		return false
	}
	raw := strings.TrimSpace(string(envelope[field]))
	switch field {
	case "info":
		return raw == "null" || strings.HasPrefix(raw, "{")
	case "is_playing", "value":
		return raw == "true" || raw == "false"
	case "volume":
		_, err := strconv.ParseFloat(strings.Trim(raw, "\""), 64)
		return err == nil
	}
	return true
}
