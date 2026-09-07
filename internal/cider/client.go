package cider

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Client struct {
	rpcMu       sync.Mutex
	baseURL     string
	token       string
	tokenHeader string
	http        *http.Client
}

func NewFromEnv() *Client {
	base := strings.TrimRight(os.Getenv("CIDER_API_BASE"), "/")
	if base == "" {
		base = "http://localhost:10767"
	}
	c := New(base, strings.TrimSpace(os.Getenv("CIDER_API_TOKEN")))
	if strings.EqualFold(strings.TrimSpace(os.Getenv("CIDER_API_TOKEN_HEADER")), "apitoken") {
		c.tokenHeader = "apitoken"
	}
	return c
}

func New(baseURL, token string) *Client {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		base = "http://localhost:10767"
	}
	return &Client{
		baseURL:     base,
		token:       strings.TrimSpace(token),
		tokenHeader: "apptoken",
		http:        &http.Client{Timeout: 8 * time.Second, CheckRedirect: sameOriginRedirect},
	}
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
	req, err := http.NewRequest(http.MethodGet, c.baseURL+path, nil)
	if err != nil {
		return nil, 0, err
	}
	if c.token != "" {
		req.Header.Set(c.tokenHeader, c.token)
	}
	req.Header.Set("Accept", "application/json")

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
	req, err := http.NewRequest(http.MethodPost, c.baseURL+path, bytes.NewReader(b))
	if err != nil {
		return nil, 0, err
	}
	if c.token != "" {
		req.Header.Set(c.tokenHeader, c.token)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")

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

	req, err := http.NewRequest(http.MethodPost, c.baseURL+"/api/v1/amapi/run-v3", bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if c.token != "" {
		req.Header.Set(c.tokenHeader, c.token)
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

// Keep authentication on the origin that received the initial request.
func sameOriginRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return fmt.Errorf("too many redirects")
	}
	if len(via) == 0 {
		return nil
	}
	origin := via[0].URL
	if !strings.EqualFold(req.URL.Scheme, origin.Scheme) || !strings.EqualFold(req.URL.Host, origin.Host) {
		return fmt.Errorf("redirect outside API origin refused")
	}
	return nil
}

const maxResponseBytes = 8 * 1024 * 1024

func readResponseBody(r io.Reader) ([]byte, error) {
	body, err := io.ReadAll(io.LimitReader(r, maxResponseBytes+1))
	if err != nil {
		return nil, err
	}
	if len(body) > maxResponseBytes {
		return nil, fmt.Errorf("API response exceeds %d bytes", maxResponseBytes)
	}
	return body, nil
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
