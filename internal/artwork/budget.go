package artwork

import (
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/stiffis/lazycider/internal/clock"
)

const (
	HostBurst      = 32
	HostRefill     = 250 * time.Millisecond
	MaxBudgetHosts = 64
)

var ErrBudget = errors.New("artwork: host request budget exhausted")

type hostBudget struct {
	clock clock.Clock
	mu    sync.Mutex
	hosts map[string]*bucket
}

type bucket struct {
	tokens int
	at     time.Time
}

func newHostBudget(c clock.Clock) *hostBudget {
	return &hostBudget{clock: c, hosts: make(map[string]*bucket, MaxBudgetHosts)}
}

func (b *hostBudget) take(host string) bool {
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	now := b.clock.Now()
	b.mu.Lock()
	defer b.mu.Unlock()
	k := b.hosts[host]
	if k == nil {
		if len(b.hosts) >= MaxBudgetHosts {
			b.prune(now)
		}
		if len(b.hosts) >= MaxBudgetHosts {
			return false
		}
		k = &bucket{tokens: HostBurst, at: now}
		b.hosts[host] = k
	}
	k.refill(now)
	if k.tokens == 0 {
		return false
	}
	k.tokens--
	return true
}

func (b *hostBudget) prune(now time.Time) {
	for host, k := range b.hosts {
		k.refill(now)
		if k.tokens == HostBurst {
			delete(b.hosts, host)
		}
	}
}

func (b *hostBudget) size() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.hosts)
}

func (k *bucket) refill(now time.Time) {
	elapsed := now.Sub(k.at)
	if elapsed < 0 {
		k.at = now
		return
	}
	steps := elapsed / HostRefill
	if steps == 0 {
		return
	}
	k.tokens = min(HostBurst, k.tokens+int(min(steps, HostBurst)))
	k.at = k.at.Add(steps * HostRefill)
}
