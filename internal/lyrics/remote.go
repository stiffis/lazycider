package lyrics

import (
	"context"
	"net/http"

	"github.com/stiffis/lazycider/internal/httpx"
)

type Remote struct {
	client *http.Client
	ua     string
}

func NewRemote(env Env, hosts []string) *Remote {
	hc, err := httpx.NewClient(httpx.Opts{
		Timeout:       ProviderTimeout,
		Transport:     env.HTTP,
		CheckRedirect: httpx.HostAllowlist(hosts, 3),
		HTTPSOnly:     true,
	})
	if err != nil {
		panic(err)
	}
	ua := env.UserAgent
	if ua == "" {
		ua = httpx.UserAgent("")
	}
	return &Remote{client: hc, ua: ua}
}

func (r *Remote) Get(ctx context.Context, rawURL string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", r.ua)
	resp, err := r.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := httpx.ReadCapped(resp.Body, MaxBody)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, &httpx.StatusError{Status: resp.StatusCode}
	}
	return body, nil
}
