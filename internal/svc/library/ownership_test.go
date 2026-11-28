package library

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

func TestREQ01RES_LibraryGoroutinesReturnToBaseline(t *testing.T) {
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
			e := NewEngine(Deps{Ctx: root, Backend: be, Clock: clock.Real{}})
			be.Control().Hang(fake.EndpointLibrary)
			out := e.Start()
			done := make(chan tea.Msg, 1)
			go func() { done <- out.Cmd() }()
			for deadline := time.Now().Add(5 * time.Second); be.Control().Calls()[fake.EndpointLibrary] == 0; {
				if time.Now().After(deadline) {
					t.Fatal("the playlists request never started")
				}
				time.Sleep(time.Millisecond)
			}
			end(e, cancel)
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				t.Fatal("a hung library request outlived its owner")
			}
			if n := settle(base); n > base {
				t.Fatalf("goroutines %d, baseline %d", n, base)
			}
		})
	}
}
