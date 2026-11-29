package lyrics

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/stiffis/lazycider/internal/clock"
	"github.com/stiffis/lazycider/internal/httpx"
)

const providerBurst = 3

var errRateLimited = errors.New("lyrics: provider rate limited")

type Remote struct {
	client *http.Client
	ua     string
	allow  func(*http.Request, []*http.Request) error
	clock  clock.Clock
	mu     sync.Mutex
	hosts  map[string]*rateLimit
}

type rateLimit struct {
	tokens     int
	lastRefill time.Time
	retryAt    time.Time
}

func NewRemote(env Env, hosts []string) *Remote {
	if env.Clock == nil {
		env.Clock = clock.Real{}
	}
	allowed := httpx.HostAllowlist(hosts, 4)
	allow := func(req *http.Request, via []*http.Request) error {
		if req.URL.Scheme != "https" || req.URL.User != nil || (req.URL.Port() != "" && req.URL.Port() != "443") {
			return errors.New("lyrics: refused provider URL")
		}
		return allowed(req, via)
	}
	hc, err := httpx.NewClient(httpx.Opts{
		Timeout:       ProviderTimeout,
		HeaderTimeout: 3 * time.Second,
		Transport:     env.HTTP,
		CheckRedirect: allow,
		HTTPSOnly:     true,
	})
	if err != nil {
		panic(err)
	}
	ua := env.UserAgent
	if ua == "" {
		ua = httpx.UserAgent("")
	}
	return &Remote{client: hc, ua: ua, allow: allow, clock: env.Clock, hosts: make(map[string]*rateLimit)}
}

func (r *Remote) Get(ctx context.Context, rawURL string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	if err := r.allow(req, nil); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	host := strings.ToLower(req.URL.Hostname())
	if !r.take(host, r.clock.Now()) {
		return nil, errRateLimited
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", r.ua)
	resp, err := r.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusTooManyRequests {
		r.backoff(host, resp.Header.Get("Retry-After"))
		return nil, errRateLimited
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, &httpx.StatusError{Status: resp.StatusCode}
	}
	return httpx.ReadCapped(resp.Body, MaxBody)
}

func (r *Remote) take(host string, now time.Time) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	limit := r.hosts[host]
	if limit == nil {
		limit = &rateLimit{tokens: providerBurst, lastRefill: now}
		r.hosts[host] = limit
	}
	if now.Before(limit.retryAt) {
		return false
	}
	if elapsed := now.Sub(limit.lastRefill); elapsed >= time.Second {
		limit.tokens = min(providerBurst, limit.tokens+int(min(elapsed/time.Second, providerBurst)))
		limit.lastRefill = now.Add(-(elapsed % time.Second))
	}
	if limit.tokens == 0 {
		return false
	}
	limit.tokens--
	return true
}

func (r *Remote) backoff(host, header string) {
	now := r.clock.Now()
	delay := time.Second
	if seconds, err := strconv.ParseInt(header, 10, 64); err == nil && seconds > 0 {
		delay = time.Duration(min(seconds, 600)) * time.Second
	} else if at, err := http.ParseTime(header); err == nil {
		delay = max(time.Second, min(10*time.Minute, at.Sub(now)))
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if limit := r.hosts[host]; limit.retryAt.Before(now.Add(delay)) {
		limit.retryAt = now.Add(delay)
	}
}
