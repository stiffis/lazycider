package all

import (
	"time"

	"github.com/stiffis/lazycider/internal/lyrics"
	"github.com/stiffis/lazycider/internal/lyrics/lrclib"
	"github.com/stiffis/lazycider/internal/lyrics/ovh"
)

func Providers() []lyrics.Descriptor {
	return []lyrics.Descriptor{Backend(), lrclib.Descriptor(), ovh.Descriptor()}
}

func Defaults(backendKind string) lyrics.ChainConfig {
	cfg := lyrics.ChainConfig{
		Order:        []string{BackendID, lrclib.ID, ovh.ID},
		CacheEntries: 64,
		MissTTL:      10 * time.Minute,
		Timeout:      lyrics.ProviderTimeout,
		BreakAfter:   map[string]int{BackendID: 5, lrclib.ID: 5, ovh.ID: 5},
		HalfOpen:     30 * time.Minute,
	}
	if backendKind == "cider" {
		cfg.BreakAfter[BackendID] = 1
	} else {
		cfg.Disabled = map[string]bool{lrclib.ID: true, ovh.ID: true}
	}
	return cfg
}
