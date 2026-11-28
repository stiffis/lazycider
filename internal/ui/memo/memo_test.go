package memo

import (
	"errors"
	"testing"
)

func TestFrameHitDoesNotAllocate(t *testing.T) {
	f := NewFrame()
	var k FrameKey
	k[0], k[7] = 3, 9
	f.Put(k, append(f.Buffer(), "frame"...))
	allocs := testing.AllocsPerRun(100, func() {
		if s, ok := f.Get(k); !ok || s != "frame" {
			t.Fatal("miss")
		}
	})
	if allocs != 0 {
		t.Fatalf("Get allocates %v", allocs)
	}
	k[47] = 1
	if _, ok := f.Get(k); ok {
		t.Fatal("hit on a different key")
	}
}

func TestFrameBufferIsReused(t *testing.T) {
	f := NewFrame()
	b := append(f.Buffer(), make([]byte, 64)...)
	f.Put(FrameKey{}, b)
	if cap(f.Buffer()) < 64 {
		t.Fatal("buffer not kept")
	}
}

func TestLinesRendersOnlyOnKeyChange(t *testing.T) {
	var l Lines
	n := 0
	render := func() []string { n++; return []string{"a"} }
	k := LinesKey{Rev: 1, W: 10, H: 1}
	l.Get(k, render)
	l.Get(k, render)
	k.Env = 2
	l.Get(k, render)
	if n != 2 {
		t.Fatalf("rendered %d times, want 2", n)
	}
}

func TestVerifyNamesTheFirstDifferingLine(t *testing.T) {
	if err := Verify("page", []string{"a", "b"}, []string{"a", "b"}); err != nil {
		t.Fatal(err)
	}
	err := Verify("page", []string{"a", "b"}, []string{"a", "c"})
	var m *Mismatch
	if !errors.As(err, &m) || m.Line != 1 || m.Region != "page" {
		t.Fatalf("got %v", err)
	}
	if err := Verify("page", []string{"a"}, []string{"a", "b"}); err == nil {
		t.Fatal("length mismatch not reported")
	}
}
