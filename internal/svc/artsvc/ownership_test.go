package artsvc

import (
	"context"
	"runtime"
	"sync"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/stiffis/lazycider/internal/event"
)

func settle(base int) int {
	n := runtime.NumGoroutine()
	for deadline := time.Now().Add(3 * time.Second); n > base && time.Now().Before(deadline); n = runtime.NumGoroutine() {
		time.Sleep(5 * time.Millisecond)
	}
	return n
}

func TestREQ01RES_ArtGoroutinesReturnToBaseline(t *testing.T) {
	ends := map[string]func(e *Engine, cancel context.CancelFunc){
		"root": func(_ *Engine, cancel context.CancelFunc) { cancel() },
		"stop": func(e *Engine, _ context.CancelFunc) { e.Stop() },
		"swap": func(e *Engine, _ context.CancelFunc) { e.OnEvent(event.BackendSwapped{}) },
	}
	for name, end := range ends {
		t.Run(name, func(t *testing.T) {
			base := runtime.NumGoroutine()
			root, cancel := context.WithCancel(context.Background())
			defer cancel()
			r := &recorder{ctxs: map[string]context.Context{}, block: make(chan struct{})}
			e := NewEngine(Deps{Ctx: root})
			e.load = r.load
			var wg sync.WaitGroup
			var spawn func(c tea.Cmd)
			spawn = func(c tea.Cmd) {
				if c == nil {
					return
				}
				wg.Add(1)
				go func() {
					defer wg.Done()
					if b, ok := c().(tea.BatchMsg); ok {
						for _, sub := range b {
							spawn(sub)
						}
					}
				}()
			}
			spawn(e.Want(reqs(0, 4)).Cmd)
			for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(time.Millisecond) {
				r.mu.Lock()
				n := len(r.urls)
				r.mu.Unlock()
				if n == 4 {
					break
				}
				if time.Now().After(deadline) {
					t.Fatalf("only %d loads started", n)
				}
			}
			end(e, cancel)
			done := make(chan struct{})
			go func() { wg.Wait(); close(done) }()
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				t.Fatal("a blocked artwork load outlived its owner")
			}
			if n := settle(base); n > base {
				t.Fatalf("goroutines %d, baseline %d", n, base)
			}
		})
	}
}
