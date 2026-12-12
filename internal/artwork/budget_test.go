package artwork

import (
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/stiffis/lazycider/internal/clock"
	"github.com/stiffis/lazycider/internal/music"
)

type hostCounter map[string]int

func budgetStore(t *testing.T, clk clock.Clock, calls hostCounter, redirect func(*http.Request) string) *Store {
	t.Helper()
	return testStore(t, StoreOptions{Clock: clk, HTTP: mockTransport(func(req *http.Request) (*http.Response, error) {
		calls[req.URL.Hostname()]++
		if redirect != nil {
			if to := redirect(req); to != "" {
				r := response(nil)
				r.StatusCode = http.StatusFound
				r.Header.Set("Location", to)
				return r, nil
			}
		}
		return response(pngBytes()), nil
	})})
}

func loadURL(t *testing.T, s *Store, raw string) error {
	t.Helper()
	_, err := s.Load(t.Context(), music.ArtworkRef{URL: raw, Origin: music.ArtUntrusted}, 0, nil)
	return err
}

var budgetEpoch = time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)

func TestREQ04RES_ArtworkBurstToOneHostIsBudgeted(t *testing.T) {
	clk := clock.NewFake(budgetEpoch)
	calls := hostCounter{}
	s := budgetStore(t, clk, calls, nil)
	n := 0
	next := func() error {
		n++
		return loadURL(t, s, fmt.Sprintf("https://covers.test/%d.png", n))
	}
	for i := 0; i < HostBurst; i++ {
		if err := next(); err != nil {
			t.Fatalf("request %d inside the burst: %v", i+1, err)
		}
	}
	for i := 0; i < 3; i++ {
		if err := next(); !errors.Is(err, ErrBudget) {
			t.Fatalf("request past the burst: %v", err)
		}
	}
	if calls["covers.test"] != HostBurst {
		t.Fatalf("transport saw %d requests, budget is %d", calls["covers.test"], HostBurst)
	}
	clk.Advance(HostRefill - time.Millisecond)
	if err := next(); !errors.Is(err, ErrBudget) {
		t.Fatalf("token refilled early: %v", err)
	}
	clk.Advance(time.Millisecond)
	if err := next(); err != nil {
		t.Fatalf("token after one refill interval: %v", err)
	}
	if err := next(); !errors.Is(err, ErrBudget) {
		t.Fatalf("second token from one refill interval: %v", err)
	}
	clk.Advance(time.Hour)
	for i := 0; i < HostBurst; i++ {
		if err := next(); err != nil {
			t.Fatalf("request %d after a full refill: %v", i+1, err)
		}
	}
	if err := next(); !errors.Is(err, ErrBudget) {
		t.Fatalf("an idle hour refilled more than one burst: %v", err)
	}
	if want := 2*HostBurst + 1; calls["covers.test"] != want {
		t.Fatalf("transport saw %d requests, want %d", calls["covers.test"], want)
	}
}

func TestREQ04RES_ArtworkHostsHaveIndependentBudgets(t *testing.T) {
	clk := clock.NewFake(budgetEpoch)
	calls := hostCounter{}
	s := budgetStore(t, clk, calls, nil)
	for i := 0; i <= HostBurst; i++ {
		_ = loadURL(t, s, fmt.Sprintf("https://one.test/%d.png", i))
	}
	for _, host := range []string{"two.test", "TWO.test.", "three.test"} {
		if err := loadURL(t, s, "https://"+host+"/fresh.png"); err != nil {
			t.Fatalf("%s blocked by another host's budget: %v", host, err)
		}
	}
	if calls["one.test"] != HostBurst || calls["two.test"] != 1 || calls["three.test"] != 1 {
		t.Fatalf("per-host requests %v", calls)
	}
	if err := loadURL(t, s, "https://One.Test./again.png"); !errors.Is(err, ErrBudget) {
		t.Fatalf("host spelling bypassed the budget: %v", err)
	}
}

func TestREQ04RES_ArtworkRedirectsSpendBudget(t *testing.T) {
	t.Run("same host", func(t *testing.T) {
		calls := hostCounter{}
		s := budgetStore(t, clock.NewFake(budgetEpoch), calls, func(req *http.Request) string {
			if req.URL.Query().Get("hop") == "" {
				return req.URL.String() + "?hop=1"
			}
			return ""
		})
		ok := 0
		for i := 0; i < HostBurst; i++ {
			if loadURL(t, s, fmt.Sprintf("https://hops.test/%d.png", i)) == nil {
				ok++
			}
		}
		if ok != HostBurst/2 || calls["hops.test"] != HostBurst {
			t.Fatalf("%d loads and %d requests with one redirect each, budget %d", ok, calls["hops.test"], HostBurst)
		}
	})
	t.Run("cross host", func(t *testing.T) {
		calls := hostCounter{}
		s := budgetStore(t, clock.NewFake(budgetEpoch), calls, func(req *http.Request) string {
			if req.URL.Hostname() == "entry.test" {
				return "https://cdn.test/" + req.URL.Path
			}
			return ""
		})
		for i := 0; i < HostBurst; i++ {
			if err := loadURL(t, s, fmt.Sprintf("https://cdn.test/%d.png", i)); err != nil {
				t.Fatal(err)
			}
		}
		if err := loadURL(t, s, "https://entry.test/x.png"); !errors.Is(err, ErrBudget) {
			t.Fatalf("redirect into an exhausted host: %v", err)
		}
		if calls["cdn.test"] != HostBurst || calls["entry.test"] != 1 {
			t.Fatalf("per-host requests %v", calls)
		}
	})
}

func TestREQ04RES_BudgetMemoryIsBounded(t *testing.T) {
	clk := clock.NewFake(budgetEpoch)
	b := newHostBudget(clk)
	for i := 0; i < MaxBudgetHosts; i++ {
		if !b.take(fmt.Sprintf("h%d.test", i)) || !b.take(fmt.Sprintf("h%d.test", i)) {
			t.Fatalf("host %d refused below the cap", i)
		}
	}
	if b.take("overflow.test") {
		t.Fatal("new host admitted while every tracked host is still draining")
	}
	if b.size() != MaxBudgetHosts {
		t.Fatalf("tracking %d hosts, cap %d", b.size(), MaxBudgetHosts)
	}
	clk.Advance(HostRefill)
	if b.take("overflow.test") {
		t.Fatal("partially refilled buckets were evicted")
	}
	clk.Advance(HostBurst * HostRefill)
	if !b.take("overflow.test") || b.size() != 1 {
		t.Fatalf("full buckets not reclaimed: tracking %d hosts", b.size())
	}
	for i := 0; i < 50_000; i++ {
		b.take(fmt.Sprintf("churn%d.test", i))
		clk.Advance(time.Millisecond)
		if b.size() > MaxBudgetHosts {
			t.Fatalf("tracking %d hosts after %d distinct hosts", b.size(), i+1)
		}
	}
	clk.Advance(time.Hour)
	if !b.take("back.test") || b.size() != 1 {
		t.Fatalf("idle buckets not reclaimed: tracking %d hosts", b.size())
	}
	clk.Set(budgetEpoch)
	if !b.take("back.test") {
		t.Fatal("a clock stepping backwards stalled a bucket")
	}
}
