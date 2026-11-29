package text

import "github.com/stiffis/lazycider/internal/ui/theme"

const sgrReset = "\x1b[0m"

type Row struct {
	buf  []byte
	left int
}

func NewRow(buf []byte, w int) Row { return Row{buf: buf[:0], left: max(w, 0)} }

func (r *Row) Left() int { return r.left }

func (r *Row) Space(n int) {
	n = min(max(n, 0), r.left)
	r.buf = appendSpaces(r.buf, n)
	r.left -= n
}

func (r *Row) Text(s string, w int) {
	w = min(max(w, 0), r.left)
	r.buf = appendFit(r.buf, s, w)
	r.left -= w
}

func (r *Row) TextRight(s string, w int) {
	w = min(max(w, 0), r.left)
	r.buf = appendFitRight(r.buf, s, w)
	r.left -= w
}

func (r *Row) Paint(t *theme.Theme, role theme.Role, s string, w int) {
	w = min(max(w, 0), r.left)
	if w == 0 {
		return
	}
	open := t.Open(role)
	r.buf = append(r.buf, open...)
	r.buf = appendFit(r.buf, s, w)
	if open != "" {
		r.buf = append(r.buf, sgrReset...)
	}
	r.left -= w
}

func (r *Row) PaintRight(t *theme.Theme, role theme.Role, s string, w int) {
	w = min(max(w, 0), r.left)
	if w == 0 {
		return
	}
	open := t.Open(role)
	r.buf = append(r.buf, open...)
	r.buf = appendFitRight(r.buf, s, w)
	if open != "" {
		r.buf = append(r.buf, sgrReset...)
	}
	r.left -= w
}

func (r *Row) Styled(s string, w int) {
	if w > r.left || w < 0 {
		return
	}
	r.buf = append(r.buf, s...)
	r.left -= w
}

func (r *Row) Bytes() []byte {
	r.buf = appendSpaces(r.buf, r.left)
	r.left = 0
	return r.buf
}

func (r *Row) String() string { return string(r.Bytes()) }
