package clock

import (
	"sync"
	"testing"
	"time"
)

func TestFakeIsDeterministic(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	var c Clock = NewFake(t0)
	f := c.(*Fake)
	if !c.Now().Equal(t0) {
		t.Fatal("Now")
	}
	if got := f.Advance(1500 * time.Millisecond); !got.Equal(t0.Add(1500*time.Millisecond)) || !c.Now().Equal(got) {
		t.Fatal("Advance")
	}
	f.Set(t0)
	if !c.Now().Equal(t0) {
		t.Fatal("Set")
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			f.Advance(time.Second)
			_ = f.Now()
		}()
	}
	wg.Wait()
	if !c.Now().Equal(t0.Add(8 * time.Second)) {
		t.Fatalf("concurrent Advance lost time: %v", c.Now().Sub(t0))
	}
}

func TestRealMoves(t *testing.T) {
	var c Clock = Real{}
	a := c.Now()
	if c.Now().Before(a) {
		t.Fatal("Real went backwards")
	}
}
