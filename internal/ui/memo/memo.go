package memo

import (
	"fmt"
	"slices"
)

type LinesKey struct {
	Rev     uint64
	W, H    int
	Focused bool
	Env     uint64
}

type Lines struct {
	key   LinesKey
	lines []string
	ok    bool
}

func (l *Lines) Get(k LinesKey, render func() []string) []string {
	if l.ok && l.key == k {
		return l.lines
	}
	l.lines = render()
	l.key = k
	l.ok = true
	return l.lines
}

func (l *Lines) Peek() ([]string, LinesKey, bool) { return l.lines, l.key, l.ok }

func (l *Lines) Reset() { *l = Lines{} }

const FrameKeyWords = 48

type FrameKey [FrameKeyWords]uint64

type Frame struct {
	key FrameKey
	s   string
	ok  bool
	buf []byte
}

func NewFrame() *Frame { return &Frame{} }

func (f *Frame) Get(k FrameKey) (string, bool) {
	if f.ok && f.key == k {
		return f.s, true
	}
	return "", false
}

func (f *Frame) Buffer() []byte { return f.buf[:0] }

func (f *Frame) Put(k FrameKey, b []byte) string {
	f.buf = b
	f.s = string(b)
	f.key = k
	f.ok = true
	return f.s
}

func (f *Frame) Reset() {
	f.ok = false
	f.s = ""
}

type Mismatch struct {
	Region string
	Line   int
	Cached string
	Fresh  string
}

func (m *Mismatch) Error() string {
	return fmt.Sprintf("memo: stale region %s at line %d: cached %q, fresh %q", m.Region, m.Line, m.Cached, m.Fresh)
}

func Verify(region string, cached, fresh []string) error {
	if slices.Equal(cached, fresh) {
		return nil
	}
	n := min(len(cached), len(fresh))
	for i := 0; i < n; i++ {
		if cached[i] != fresh[i] {
			return &Mismatch{Region: region, Line: i, Cached: cached[i], Fresh: fresh[i]}
		}
	}
	m := &Mismatch{Region: region, Line: n}
	if n < len(cached) {
		m.Cached = cached[n]
	}
	if n < len(fresh) {
		m.Fresh = fresh[n]
	}
	return m
}
