package persist

import (
	"sync"
	"sync/atomic"
)

type Writer struct {
	mu      sync.Mutex
	issued  atomic.Uint64
	written uint64
}

func (w *Writer) Issue() uint64 { return w.issued.Add(1) }

func (w *Writer) Run(rev uint64, save func() error) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if rev <= w.written {
		return nil
	}
	if err := save(); err != nil {
		return err
	}
	w.written = rev
	return nil
}
