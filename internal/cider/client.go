package cider

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/stiffis/lazycider/internal/httpx"
	"github.com/stiffis/lazycider/internal/secret"
	"github.com/stiffis/lazycider/internal/text"
)

const defaultBase = "http://localhost:10767"

type Client struct {
	rpcMu   sync.Mutex
	base    *url.URL
	auth    httpx.Auth
	warning string
	http    *http.Client
}

func NewFromEnv() *Client {
	c := New(os.Getenv("CIDER_API_BASE"), os.Getenv("CIDER_API_TOKEN"))
	if strings.EqualFold(strings.TrimSpace(os.Getenv("CIDER_API_TOKEN_HEADER")), "apitoken") {
		c.auth.Header = "apitoken"
	}
	return c
}

func New(baseURL, token string) *Client {
	hc, err := httpx.NewClient(httpx.Opts{Timeout: 8 * time.Second, CheckRedirect: httpx.SameOriginRedirect})
	if err != nil {
		panic(err)
	}
	c := &Client{http: hc, auth: httpx.Auth{Header: "apptoken"}}
	c.configure(strings.TrimSpace(baseURL), strings.TrimSpace(token))
	return c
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
	if base.Scheme == "http" && !httpx.IsLoopbackHost(base.Hostname()) {
		c.warning = "token not sent over plain http to " + text.Clean(base.Host, text.MaxLabel)
		return
	}
	c.auth.Cred = secret.Bound{Origin: secret.Origin(base), Value: value}
}

func (c *Client) Warning() string { return c.warning }

func (c *Client) newRequest(method, path string, body io.Reader) (*http.Request, error) {
	req, err := http.NewRequest(method, httpx.Join(c.base, path).String(), body)
	if err != nil {
		return nil, err
	}
	httpx.Authorize(req, c.auth)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return req, nil
}

// Cider 3.x resolves RPC reads on shared response channels. Concurrent API
// requests can receive each other's values, so serialize access to the bridge.
func (c *Client) doGET(path string) ([]byte, int, error) {
	c.rpcMu.Lock()
	defer c.rpcMu.Unlock()
	for attempt := 0; ; attempt++ {
		body, status, err := c.doGETOnce(path)
		if err != nil || validPlaybackResponse(path, body) {
			return body, status, err
		}
		if attempt == 2 {
			return nil, status, fmt.Errorf("unexpected Cider response for %s", path)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func (c *Client) doGETOnce(path string) ([]byte, int, error) {
	req, err := c.newRequest(http.MethodGet, path, nil)
	if err != nil {
		return nil, 0, err
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()

	body, err := readResponseBody(resp.Body)
	if err != nil {
		return nil, resp.StatusCode, err
	}

	if resp.StatusCode >= 300 {
		return body, resp.StatusCode, fmt.Errorf("http %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	return body, resp.StatusCode, nil
}

func (c *Client) doPOSTJSON(path string, payload any) ([]byte, int, error) {
	c.rpcMu.Lock()
	defer c.rpcMu.Unlock()
	b, err := json.Marshal(payload)
	if err != nil {
		return nil, 0, err
	}
	req, err := c.newRequest(http.MethodPost, path, bytes.NewReader(b))
	if err != nil {
		return nil, 0, err
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	body, err := readResponseBody(resp.Body)
	if err != nil {
		return nil, resp.StatusCode, err
	}
	if resp.StatusCode >= 300 {
		return body, resp.StatusCode, fmt.Errorf("http %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	// Playback POSTs acknowledge before their JavaScript operation has completed.
	// Allow its response to drain before starting another bridge request.
	time.Sleep(150 * time.Millisecond)
	return body, resp.StatusCode, nil
}

func (c *Client) runV3(path string) (map[string]any, error) {
	c.rpcMu.Lock()
	defer c.rpcMu.Unlock()
	payload := map[string]string{"path": path}
	b, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	req, err := c.newRequest(http.MethodPost, "/api/v1/amapi/run-v3", bytes.NewReader(b))
	if err != nil {
		return nil, err
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := readResponseBody(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("amapi/run-v3 status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var root map[string]any
	if err := json.Unmarshal(body, &root); err != nil {
		return nil, err
	}
	return root, nil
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

const maxResponseBytes = 8 * 1024 * 1024

func readResponseBody(r io.Reader) ([]byte, error) {
	return httpx.ReadCapped(r, maxResponseBytes)
}

// Retry only read responses with an impossible shape, never playback mutations.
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
