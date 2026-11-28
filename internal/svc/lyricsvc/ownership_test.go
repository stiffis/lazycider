package lyricsvc

import (
	"context"
	"runtime"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/stiffis/lazycider/internal/clock"
	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/lyrics"
	"github.com/stiffis/lazycider/internal/music"
)

type hung struct{ started chan struct{} }

func (h *hung) ID() string                   { return "hung" }
func (h *hung) Synced() bool                 { return true }
func (h *hung) Applicable(lyrics.Query) bool { return true }
func (h *hung) Lyrics(ctx context.Context, _ lyrics.Query) (music.Lyrics, error) {
	h.started <- struct{}{}
	<-ctx.Done()
	return music.Lyrics{}, ctx.Err()
}

func settle(base int) int {
	n := runtime.NumGoroutine()
	for deadline := time.Now().Add(3 * time.Second); n > base && time.Now().Before(deadline); n = runtime.NumGoroutine() {
		time.Sleep(5 * time.Millisecond)
	}
	return n
}

func TestREQ01RES_LyricsGoroutinesReturnToBaseline(t *testing.T) {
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
			p := &hung{started: make(chan struct{}, 1)}
			d := lyrics.Descriptor{ID: "hung", Name: "hung", Synced: true, New: func(lyrics.Env) lyrics.Provider { return p }}
			chain := lyrics.NewChain([]lyrics.Descriptor{d}, lyrics.Env{Clock: clock.Real{}}, lyrics.ChainConfig{CacheEntries: 4, MissTTL: time.Hour})
			e := NewEngine(Deps{Ctx: root, Chain: chain, Clock: clock.Real{}})
			e.SetVisible(true)
			out := e.OnEvent(track("s.1"))
			if out.Cmd == nil {
				t.Fatal("no fetch for a visible track")
			}
			done := make(chan tea.Msg, 1)
			go func() { done <- out.Cmd() }()
			select {
			case <-p.started:
			case <-time.After(5 * time.Second):
				t.Fatal("the provider was never called")
			}
			end(e, cancel)
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				t.Fatal("a hung lyrics fetch outlived its owner")
			}
			if n := settle(base); n > base {
				t.Fatalf("goroutines %d, baseline %d", n, base)
			}
		})
	}
}
