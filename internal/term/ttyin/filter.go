package ttyin

import (
	"bytes"
	"io"
	"os"
	"sync"
	"time"

	"github.com/stiffis/lazycider/internal/term/probe"
)

const (
	maxSeq     = 512
	maxCapture = 4096
)

type Filter struct {
	src      io.Reader
	now      func() time.Time
	mu       sync.Mutex
	until    time.Time
	captured []byte
	onScheme func(dark bool)
}

func New(src io.Reader, now func() time.Time) *Filter {
	if now == nil {
		now = time.Now
	}
	return &Filter{src: src, now: now}
}

func (f *Filter) Arm(d time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.until = f.now().Add(d)
	f.captured = f.captured[:0]
}

func (f *Filter) Armed() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.now().Before(f.until)
}

func (f *Filter) OnScheme(fn func(dark bool)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.onScheme = fn
}

func (f *Filter) Captured() probe.Result {
	f.mu.Lock()
	defer f.mu.Unlock()
	return probe.Parse(f.captured)
}

func (f *Filter) Read(p []byte) (int, error) {
	n, err := f.src.Read(p)
	if n <= 0 {
		return n, err
	}
	f.mu.Lock()
	armed := f.now().Before(f.until)
	notify := f.onScheme
	var capture *[]byte
	if armed {
		capture = &f.captured
	}
	out := Strip(p[:n], armed, capture, notify)
	f.mu.Unlock()
	return len(out), err
}

func (f *Filter) Write(p []byte) (int, error) {
	if w, ok := f.src.(io.Writer); ok {
		return w.Write(p)
	}
	return 0, io.ErrClosedPipe
}

func (f *Filter) Close() error {
	if c, ok := f.src.(io.Closer); ok {
		return c.Close()
	}
	return nil
}

func (f *Filter) Fd() uintptr {
	if file, ok := f.src.(*os.File); ok {
		return file.Fd()
	}
	return ^uintptr(0)
}

func (f *Filter) Name() string {
	if file, ok := f.src.(*os.File); ok {
		return file.Name()
	}
	return "ttyin"
}

func Strip(b []byte, armed bool, capture *[]byte, onScheme func(dark bool)) []byte {
	if bytes.IndexByte(b, 0x1b) < 0 {
		return b
	}
	out := b[:0]
	for i := 0; i < len(b); {
		if b[i] != 0x1b {
			out = append(out, b[i])
			i++
			continue
		}
		n, kind := match(b[i:])
		switch {
		case n > 0 && kind == kindScheme:
			if onScheme != nil {
				onScheme(b[i+n-2] == '1')
			}
			i += n
		case n > 0 && armed:
			if capture != nil && len(*capture)+n <= maxCapture {
				*capture = append(*capture, b[i:i+n]...)
			}
			i += n
		default:
			out = append(out, b[i])
			i++
		}
	}
	return out
}

type kind uint8

const (
	kindNone kind = iota
	kindReply
	kindScheme
)

func match(b []byte) (int, kind) {
	if len(b) < 3 {
		return 0, kindNone
	}
	switch b[1] {
	case ']':
		return matchOSC(b)
	case '[':
		return matchCSI(b)
	}
	return 0, kindNone
}

func matchOSC(b []byte) (int, kind) {
	j := 2
	for j < len(b) && b[j] >= '0' && b[j] <= '9' {
		j++
	}
	switch string(b[2:j]) {
	case "4", "10", "11", "12":
	default:
		return 0, kindNone
	}
	if j >= len(b) || b[j] != ';' {
		return 0, kindNone
	}
	for k := j; k < len(b) && k < maxSeq; k++ {
		switch {
		case b[k] == 0x07:
			return k + 1, kindReply
		case b[k] == 0x1b:
			if k+1 < len(b) && b[k+1] == '\\' {
				return k + 2, kindReply
			}
			return 0, kindNone
		case b[k] < 0x20:
			return 0, kindNone
		}
	}
	return 0, kindNone
}

func matchCSI(b []byte) (int, kind) {
	if b[2] != '?' {
		return 0, kindNone
	}
	j := 3
	for j < len(b) && j < maxSeq && (b[j] >= '0' && b[j] <= '9' || b[j] == ';') {
		j++
	}
	if j >= len(b) || j == 3 {
		return 0, kindNone
	}
	params := b[3:j]
	switch {
	case b[j] == 'c':
		return j + 1, kindReply
	case b[j] == '$' && j+1 < len(b) && b[j+1] == 'y':
		return j + 2, kindReply
	case b[j] == 'n' && (string(params) == "997;1" || string(params) == "997;2"):
		return j + 1, kindScheme
	}
	return 0, kindNone
}
