package memo

import (
	"strconv"
	"testing"
)

func TestRowsStayBounded(t *testing.T) {
	r := NewRows(8)
	calls := 0
	render := func(i int) func() string {
		return func() string { calls++; return strconv.Itoa(i) }
	}
	for i := 0; i < 100; i++ {
		if got := r.Get(RowKey{Index: i, W: 40}, render(i)); got != strconv.Itoa(i) {
			t.Fatalf("row %d = %q", i, got)
		}
		if r.Len() > 8 {
			t.Fatalf("%d rows cached, limit 8", r.Len())
		}
	}
	before := calls
	r.Get(RowKey{Index: 99, W: 40}, render(99))
	if calls != before {
		t.Fatal("the most recent row was evicted")
	}
	r.Get(RowKey{Index: 99, W: 41}, render(99))
	if r.Len() > 8 {
		t.Fatal("a width change kept stale rows beyond the bound")
	}
	r.Trim(95, 99)
	for k := range r.m {
		if k.Index < 95 {
			t.Fatalf("Trim kept row %d", k.Index)
		}
	}
	r.Reset()
	if r.Len() != 0 {
		t.Fatal("Reset kept rows")
	}
}

func TestLinesMemoRendersOncePerKey(t *testing.T) {
	var l Lines
	n := 0
	render := func() []string { n++; return []string{"a"} }
	k := LinesKey{Rev: 1, W: 10, H: 1, Env: 1}
	l.Get(k, render)
	l.Get(k, render)
	k.Env = 2
	l.Get(k, render)
	if n != 2 {
		t.Fatalf("rendered %d times", n)
	}
	if a := testing.AllocsPerRun(100, func() { l.Get(k, render) }); a != 0 {
		t.Fatalf("a memo hit allocates %v", a)
	}
}
