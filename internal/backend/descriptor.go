package backend

import (
	"context"
	"net/http"

	"github.com/stiffis/lazycider/internal/caps"
	"github.com/stiffis/lazycider/internal/clock"
	"github.com/stiffis/lazycider/internal/secret"
)

type OptionKind uint8

const (
	OptString OptionKind = iota
	OptURL
	OptSecret
	OptEnum
	OptBool
	OptInt
	OptPath
)

type Option struct {
	Key      string
	Kind     OptionKind
	Default  string
	Env      string
	Enum     []string
	Staged   bool
	Validate func(string) error
}

type Env struct {
	HTTP      http.RoundTripper
	Secret    func(name string) (secret.Secret, error)
	Clock     clock.Clock
	UserAgent string
}

type Descriptor struct {
	Kind     string
	Name     string
	Static   caps.Set
	Options  []Option
	ArtHosts []string
	Open     func(ctx context.Context, opts map[string]string, env Env) (Backend, error)
}
