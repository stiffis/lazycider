package memo

type RowKey struct {
	Index int
	W     int
	Cols  uint32
	Env   uint64
}

type Rows struct {
	limit int
	m     map[RowKey]string
}

func NewRows(limit int) *Rows { return &Rows{limit: max(limit, 1), m: map[RowKey]string{}} }

func (r *Rows) Len() int { return len(r.m) }

func (r *Rows) Get(k RowKey, render func() string) string {
	if s, ok := r.m[k]; ok {
		return s
	}
	s := render()
	if len(r.m) >= r.limit {
		r.evict(k)
	}
	r.m[k] = s
	return s
}

func (r *Rows) evict(near RowKey) {
	far, at := -1, RowKey{}
	for k := range r.m {
		if k.W != near.W || k.Cols != near.Cols || k.Env != near.Env {
			delete(r.m, k)
			continue
		}
		if d := abs(k.Index - near.Index); d > far {
			far, at = d, k
		}
	}
	if len(r.m) >= r.limit && far >= 0 {
		delete(r.m, at)
	}
}

func (r *Rows) Trim(lo, hi int) {
	for k := range r.m {
		if k.Index < lo || k.Index > hi {
			delete(r.m, k)
		}
	}
}

func (r *Rows) Reset() { clear(r.m) }

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
