package cider

import (
	"context"
	"errors"
	"strings"

	"github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/httpx"
	"github.com/stiffis/lazycider/internal/secret"
)

const (
	OptAPIBase     = "apiBase"
	OptToken       = "token"
	OptTokenHeader = "tokenHeader"
	OptStorefront  = "storefront"
)

var errStorefront = errors.New("storefront must be auto or two letters")

func validateBase(v string) error {
	_, err := httpx.ParseBase(strings.TrimSpace(v))
	return err
}

func validateStorefront(v string) error {
	v = strings.TrimSpace(v)
	if v == "auto" {
		return nil
	}
	if len(v) != 2 {
		return errStorefront
	}
	for i := 0; i < 2; i++ {
		if c := v[i] | 0x20; c < 'a' || c > 'z' {
			return errStorefront
		}
	}
	return nil
}

func Descriptor() backend.Descriptor {
	return backend.Descriptor{
		Kind:   kindName,
		Name:   displayName,
		Static: (&Adapter{}).buildFacets().Caps(),
		Options: []backend.Option{
			{Key: OptAPIBase, Kind: backend.OptURL, Default: defaultBase, Env: "CIDER_API_BASE", Staged: true, Validate: validateBase},
			{Key: OptToken, Kind: backend.OptSecret, Env: "CIDER_API_TOKEN"},
			{Key: OptTokenHeader, Kind: backend.OptEnum, Default: "apptoken", Env: "CIDER_API_TOKEN_HEADER", Enum: []string{"apptoken", "apitoken"}},
			{Key: OptStorefront, Kind: backend.OptString, Default: "auto", Env: "CIDER_STOREFRONT", Staged: true, Validate: validateStorefront},
			{Key: OptCAFile, Kind: backend.OptPath, Staged: true, Validate: validateCAFile},
		},
		ArtHosts: []string{"*.mzstatic.com"},
		Open:     open,
	}
}

func open(ctx context.Context, opts map[string]string, env backend.Env) (backend.Backend, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	raw := strings.TrimSpace(opts[OptAPIBase])
	if raw == "" {
		raw = defaultBase
	}
	if err := validateBase(raw); err != nil {
		reason := "invalid"
		var be *httpx.BaseError
		if errors.As(err, &be) {
			reason = be.Reason
		}
		return nil, backend.NewError("open", backend.KindRejectedConfig, 0, OptAPIBase+": "+reason)
	}
	header := strings.ToLower(strings.TrimSpace(opts[OptTokenHeader]))
	switch header {
	case "":
		header = "apptoken"
	case "apptoken", "apitoken":
	default:
		return nil, backend.NewError("open", backend.KindRejectedConfig, 0, OptTokenHeader+": use apptoken or apitoken")
	}
	var tok secret.Secret
	if env.Secret != nil {
		s, err := env.Secret(OptToken)
		if err != nil {
			return nil, backend.NewError("open", backend.KindRejectedConfig, 0, OptToken+": unreadable")
		}
		tok = s
	}
	pool, err := loadCAFile(opts[OptCAFile])
	if err != nil {
		return nil, backend.NewError("open", backend.KindRejectedConfig, 0, caReason(err))
	}
	c := newClientWith(env.HTTP, pool)
	c.auth.Header = header
	c.configure(raw, "")
	c.setStorefront(opts[OptStorefront])
	if tok.IsSet() {
		c.bind(tok)
	}
	return NewAdapter(c, env.Clock), nil
}
