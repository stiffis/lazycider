package cider

import (
	"context"
	"errors"
	"strings"
	"sync"

	"github.com/stiffis/lazycider/internal/backend"
)

const (
	fallbackStorefront = "us"
	storefrontPath     = "/v1/me/storefront"
)

type storefronts struct {
	mu    sync.Mutex
	value string
}

func normalizeStorefront(v string) (string, bool) {
	v = strings.ToLower(strings.TrimSpace(v))
	if v == "" || v == "auto" || validateStorefront(v) != nil {
		return "", false
	}
	return v, true
}

func (c *Client) setStorefront(v string) {
	sf, _ := normalizeStorefront(v)
	c.sf.mu.Lock()
	c.sf.value = sf
	c.sf.mu.Unlock()
}

func (c *Client) storefront(ctx context.Context) string {
	c.sf.mu.Lock()
	v := c.sf.value
	c.sf.mu.Unlock()
	if v != "" {
		return v
	}
	v, err := c.discoverStorefront(ctx)
	if transient(err) {
		return fallbackStorefront
	}
	c.sf.mu.Lock()
	defer c.sf.mu.Unlock()
	if c.sf.value == "" {
		c.sf.value = v
	}
	return c.sf.value
}

func transient(err error) bool {
	if err == nil {
		return false
	}
	var be *backend.Error
	if errors.As(err, &be) {
		return be.Kind == backend.KindUnreachable || be.Kind == backend.KindTimeout || be.Kind == backend.KindRateLimited
	}
	return true
}

func (c *Client) discoverStorefront(ctx context.Context) (string, error) {
	var p amPage
	if _, err := c.runV3(ctx, storefrontPath, &p); err != nil {
		return fallbackStorefront, err
	}
	for i := range p.rows {
		if v, ok := normalizeStorefront(p.rows[i].ID); ok {
			return v, nil
		}
	}
	return fallbackStorefront, nil
}
