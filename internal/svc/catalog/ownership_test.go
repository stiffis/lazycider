package catalog

import (
	"context"
	"runtime"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/stiffis/lazycider/internal/backend/fake"
	"github.com/stiffis/lazycider/internal/clock"
	"github.com/stiffis/lazycider/internal/event"
)

func settle(base int) int {
	n := runtime.NumGoroutine()
	for deadline := time.Now().Add(3 * time.Second); n > base && time.Now().Before(deadline); n = runtime.NumGoroutine() {
		time.Sleep(5 * time.Millisecond)
	}
	return n
}

func TestREQ01RES_CatalogGoroutinesReturnToBaseline(t *testing.T) {
	ends := map[string]func(e *Engine, cancel context.CancelFunc){
		"root": func(_ *Engine, cancel context.CancelFunc) { cancel() },
		"stop": func(e *Engine, _ context.CancelFunc) { e.Stop() },
		"swap": func(e *Engine, _ context.CancelFunc) {
			other := fake.New(fake.Options{Clock: clock.NewFake(time.Unix(1_000_000, 0))})
			e.OnEvent(event.BackendSwapped{B: other, Info: other.Info()})
		},
	}
	for name, end := range ends {
		t.Run(name, func(t *testing.T) {
			base := runtime.NumGoroutine()
			be := fake.New(fake.Options{Clock: clock.NewFake(time.Unix(1_000_000, 0))})
			root, cancel := context.WithCancel(context.Background())
			defer cancel()
			e := NewEngine(Deps{Ctx: root, Backend: be})
			be.Control().Hang(fake.EndpointCatalog)
			out := e.Search("song")
			done := make(chan tea.Msg, 1)
			go func() { done <- out.Cmd() }()
			waitCalls(t, be, fake.EndpointCatalog, 1)
			end(e, cancel)
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				t.Fatal("a hung catalog search outlived its owner")
			}
			if n := settle(base); n > base {
				t.Fatalf("goroutines %d, baseline %d", n, base)
			}
		})
	}
}
