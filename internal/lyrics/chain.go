package lyrics

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/clock"
	"github.com/stiffis/lazycider/internal/music"
)

type slot struct {
	id       string
	provider Provider
	enabled  bool
	breaker  *breaker
}

type Chain struct {
	mu    sync.Mutex
	ds    []Descriptor
	env   Env
	cfg   ChainConfig
	slots []slot
	cache *cache
}

func NewChain(ds []Descriptor, env Env, cfg ChainConfig) *Chain {
	if env.Clock == nil {
		env.Clock = clock.Real{}
	}
	c := &Chain{ds: append([]Descriptor(nil), ds...), env: env}
	c.configure(cfg)
	return c
}

func (c *Chain) configure(cfg ChainConfig) {
	c.cfg = cfg
	c.cache = newCache(cfg.CacheEntries, cfg.MissTTL)
	c.rebuild()
}

func (c *Chain) rebuild() {
	order := c.cfg.Order
	if order == nil {
		for _, d := range c.ds {
			order = append(order, d.ID)
		}
	}
	slots := make([]slot, 0, len(order))
	seen := map[string]bool{}
	for _, id := range order {
		if seen[id] {
			continue
		}
		for _, d := range c.ds {
			if d.ID != id || d.New == nil {
				continue
			}
			seen[id] = true
			s := slot{id: id, enabled: !c.cfg.Disabled[id], breaker: &breaker{after: c.cfg.BreakAfter[id]}}
			if s.enabled {
				s.provider = d.New(c.env)
			}
			slots = append(slots, s)
			break
		}
	}
	c.slots = slots
}

func (c *Chain) Reconfigure(cfg ChainConfig) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.configure(cfg)
}

func (c *Chain) SetBackend(src backend.LyricsSource, name string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.env.Backend, c.env.Name = src, name
	c.cache = newCache(c.cfg.CacheEntries, c.cfg.MissTTL)
	c.rebuild()
}

func (c *Chain) Health() []ProviderHealth {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.env.Clock.Now()
	out := make([]ProviderHealth, len(c.slots))
	for i, s := range c.slots {
		out[i] = ProviderHealth{ID: s.id, Enabled: s.enabled, Open: s.breaker.open(now), Misses: s.breaker.misses}
	}
	return out
}

func (c *Chain) Lyrics(ctx context.Context, q Query) (music.Lyrics, []string, error) {
	if err := ctx.Err(); err != nil {
		return music.Lyrics{}, nil, err
	}
	key := cacheKey(q)
	c.mu.Lock()
	now := c.env.Clock.Now()
	cache := c.cache
	if doc, ok := cache.get(key); ok {
		c.mu.Unlock()
		return doc, nil, nil
	}
	if cache.missed(key, now) {
		c.mu.Unlock()
		return music.Lyrics{}, nil, music.ErrNoLyrics
	}
	slots := c.slots
	timeout := c.cfg.Timeout
	halfOpen := c.cfg.HalfOpen
	c.mu.Unlock()

	var held music.Lyrics
	have := false
	throttled := false
	var tried []string
	for _, s := range slots {
		if !s.enabled || s.provider == nil {
			continue
		}
		if have && !s.provider.Synced() {
			continue
		}
		if !s.provider.Applicable(q) {
			continue
		}
		c.mu.Lock()
		open := s.breaker.open(c.env.Clock.Now())
		c.mu.Unlock()
		if open {
			continue
		}
		if err := ctx.Err(); err != nil {
			return music.Lyrics{}, tried, err
		}
		tried = append(tried, s.id)
		doc, err := c.fetch(ctx, s.provider, q, timeout)
		if ctx.Err() != nil {
			return music.Lyrics{}, tried, ctx.Err()
		}
		if errors.Is(err, errRateLimited) {
			throttled = true
			continue
		}
		c.mu.Lock()
		if err != nil || Empty(doc) {
			s.breaker.miss(c.env.Clock.Now(), halfOpen)
			c.mu.Unlock()
			continue
		}
		s.breaker.hit()
		if len(doc.Lines) > 0 {
			cache.put(key, doc)
			c.mu.Unlock()
			return doc, tried, nil
		}
		c.mu.Unlock()
		if !have {
			held, have = doc, true
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if have {
		if !throttled {
			cache.put(key, held)
		}
		return held, tried, nil
	}
	if !throttled {
		cache.miss(key, c.env.Clock.Now())
	}
	return music.Lyrics{}, tried, music.ErrNoLyrics
}

func (c *Chain) fetch(ctx context.Context, p Provider, q Query, timeout time.Duration) (music.Lyrics, error) {
	if timeout <= 0 {
		return p.Lyrics(ctx, q)
	}
	pctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	return p.Lyrics(pctx, q)
}
