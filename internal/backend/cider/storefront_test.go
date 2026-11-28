package cider

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stiffis/lazycider/internal/backend"
)

func storefrontClient(t *testing.T, discover func() (*http.Response, error)) (*Client, *atomic.Int32, *[]string) {
	t.Helper()
	c := New("http://cider.test", "")
	var n atomic.Int32
	var catalog []string
	c.http.Transport = mockTransport(func(r *http.Request) (*http.Response, error) {
		path := runV3RequestedPath(t, r)
		if path == storefrontPath {
			n.Add(1)
			return discover()
		}
		catalog = append(catalog, path)
		return reply(200, `{"data":{"results":{}}}`), nil
	})
	return c, &n, &catalog
}

func catalogStorefronts(paths []string) []string {
	var out []string
	for _, p := range paths {
		if rest, ok := strings.CutPrefix(p, "/v1/catalog/"); ok {
			out = append(out, rest[:strings.IndexByte(rest, '/')])
		}
	}
	return out
}

func TestStorefrontIsDiscoveredOnce(t *testing.T) {
	c, n, catalog := storefrontClient(t, func() (*http.Response, error) {
		return reply(200, `{"data":{"data":[{"id":"PE","type":"storefronts"}]}}`), nil
	})
	for range 3 {
		if _, err := c.SearchAll(context.Background(), "q", 5); err != nil {
			t.Fatal(err)
		}
	}
	if n.Load() != 1 {
		t.Fatalf("storefront discovered %d times, want once", n.Load())
	}
	if got := catalogStorefronts(*catalog); strings.Join(got, ",") != "pe,pe,pe" {
		t.Fatalf("catalog storefronts = %q", got)
	}
}

func TestStorefrontOverrideSkipsDiscovery(t *testing.T) {
	t.Setenv("CIDER_STOREFRONT", " JP ")
	c, n, catalog := storefrontClient(t, func() (*http.Response, error) {
		return reply(200, `{"data":{"data":[{"id":"pe"}]}}`), nil
	})
	if _, err := c.SearchAll(context.Background(), "q", 5); err != nil {
		t.Fatal(err)
	}
	if n.Load() != 0 || strings.Join(catalogStorefronts(*catalog), ",") != "jp" {
		t.Fatalf("override: %d discoveries, storefronts %q", n.Load(), catalogStorefronts(*catalog))
	}
}

func TestStorefrontDescriptorOptionWins(t *testing.T) {
	b, err := open(context.Background(), map[string]string{OptStorefront: "mx"}, backend.Env{})
	if err != nil {
		t.Fatal(err)
	}
	a := b.(*Adapter)
	if got := a.c.storefront(context.Background()); got != "mx" {
		t.Fatalf("storefront option = %q, want mx", got)
	}
	b, err = open(context.Background(), map[string]string{OptStorefront: "auto"}, backend.Env{})
	if err != nil {
		t.Fatal(err)
	}
	a = b.(*Adapter)
	a.c.sf.mu.Lock()
	v := a.c.sf.value
	a.c.sf.mu.Unlock()
	if v != "" {
		t.Fatalf("auto pinned the storefront to %q before discovery", v)
	}
}

func TestStorefrontFallsBackToUSOnAnAnswerThatIsNotAStorefront(t *testing.T) {
	for name, body := range map[string]string{
		"empty":   `{"data":{"data":[]}}`,
		"invalid": `{"data":{"data":[{"id":"../x"}]}}`,
		"long":    `{"data":{"data":[{"id":"usa"}]}}`,
	} {
		t.Run(name, func(t *testing.T) {
			c, n, catalog := storefrontClient(t, func() (*http.Response, error) { return reply(200, body), nil })
			for range 2 {
				if _, err := c.SearchAll(context.Background(), "q", 5); err != nil {
					t.Fatal(err)
				}
			}
			if n.Load() != 1 || strings.Join(catalogStorefronts(*catalog), ",") != "us,us" {
				t.Fatalf("%d discoveries, storefronts %q", n.Load(), catalogStorefronts(*catalog))
			}
		})
	}
	c, n, _ := storefrontClient(t, func() (*http.Response, error) { return reply(404, `{"errors":[]}`), nil })
	c.storefront(context.Background())
	if got := c.storefront(context.Background()); got != "us" || n.Load() != 1 {
		t.Fatalf("a 404 discovery gave %q after %d requests; want us, cached", got, n.Load())
	}
}

func TestStorefrontTransientFailureIsRetriedLater(t *testing.T) {
	var fail atomic.Bool
	fail.Store(true)
	c, n, _ := storefrontClient(t, func() (*http.Response, error) {
		if fail.Load() {
			return nil, errors.New("connection refused")
		}
		return reply(200, `{"data":{"data":[{"id":"pe"}]}}`), nil
	})
	if got := c.storefront(context.Background()); got != "us" {
		t.Fatalf("unreachable discovery = %q, want the us fallback", got)
	}
	fail.Store(false)
	if got := c.storefront(context.Background()); got != "pe" || n.Load() != 2 {
		t.Fatalf("after recovery storefront = %q after %d requests", got, n.Load())
	}
}
