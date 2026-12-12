package keymap

import (
	"slices"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/stiffis/lazycider/internal/caps"
	"github.com/stiffis/lazycider/internal/i18n"
)

const DefaultTimeout = time.Second

type Options struct {
	Timeout   time.Duration
	NoTimeout bool
	WhichKey  bool
}

type Resolver struct {
	t        *Table
	o        Options
	keys     [8]Key
	n        int
	count    int
	reg      rune
	regWait  bool
	arg      *Binding
	node     *node
	mode     Mode
	ctx      Context
	deadline time.Time
	armed    bool
	show     string
	showOK   bool
}

func NewResolver(t *Table, o Options) *Resolver {
	r := &Resolver{t: t}
	r.SetOptions(o)
	return r
}

func (r *Resolver) SetOptions(o Options) {
	if o.Timeout <= 0 {
		o.Timeout = DefaultTimeout
	}
	r.o = o
}

func (r *Resolver) Reset() {
	r.n, r.count, r.node, r.armed = 0, 0, nil, false
	r.reg, r.regWait, r.arg = 0, false, nil
	r.showOK = false
}

func (r *Resolver) Deadline() (time.Time, bool) { return r.deadline, r.armed }

func (r *Resolver) Expire(now time.Time) bool {
	if !r.armed || now.Before(r.deadline) {
		return false
	}
	r.Reset()
	return true
}

func counts(m Mode) bool { return m == ModeNormal || m == ModeOperator || m == ModeVisual }

func digit(k Key) (int, bool) {
	if k.Type != tea.KeyRunes || k.Alt || k.Rune < '0' || k.Rune > '9' {
		return 0, false
	}
	return int(k.Rune - '0'), true
}

func (r *Resolver) Feed(k Key, ctx Context, mode Mode, c caps.Set, now time.Time) Result {
	if r.Pending() && (ctx != r.ctx || mode != r.mode) {
		r.Reset()
	}
	r.ctx, r.mode = ctx, mode
	root := r.t.root(mode, ctx)
	if root == nil {
		r.Reset()
		return Result{Dropped: true}
	}
	if b := r.arg; b != nil {
		r.Reset()
		if k.Type != tea.KeyRunes || k.Alt || !b.Arg.Accepts(k.Rune) {
			return Result{Dropped: true}
		}
		inv := Invocation{Action: b.Action, Arg: k.Rune}
		if b.Cap != 0 && !c.Has(b.Cap) {
			return Result{Inv: inv, Unsupported: true}
		}
		return Result{Inv: inv}
	}
	if r.regWait {
		r.regWait, r.showOK = false, false
		if k.Type != tea.KeyRunes || k.Alt || !ValidRegister(k.Rune) {
			r.Reset()
			return Result{Dropped: true}
		}
		r.reg = k.Rune
		return Result{Pending: true}
	}
	if r.n == 0 && r.reg == 0 && counts(mode) && k.Type == tea.KeyRunes && !k.Alt && k.Rune == '"' {
		r.regWait, r.showOK = true, false
		return Result{Pending: true}
	}
	if r.n == 0 && counts(mode) {
		if d, ok := digit(k); ok && (d > 0 || r.count > 0) {
			r.count = min(r.count*10+d, MaxCount)
			r.showOK = false
			return Result{Pending: true}
		}
	}
	if k.Type == tea.KeyEsc && r.Pending() {
		r.Reset()
		return Result{Dropped: true}
	}
	cur := r.node
	if cur == nil {
		cur = root
	}
	next := cur.next[k]
	if next == nil {
		r.Reset()
		return Result{Dropped: true}
	}
	if b := next.leaf; b != nil && b.Arg == ArgNone {
		n, reg := r.count, r.reg
		r.Reset()
		inv := Invocation{Action: b.Action, Reg: reg}
		if b.Motion != ActNone {
			inv.Motion = Motion{Act: b.Motion, N: n}
		}
		if b.Cap != 0 && !c.Has(b.Cap) {
			return Result{Inv: inv, Unsupported: true}
		}
		switch b.Counts {
		case CountRepeat:
			inv.Count = n
		case CountRequired:
			if n == 0 {
				return Result{Dropped: true}
			}
			inv.Count = n
		}
		return Result{Inv: inv}
	}
	if r.n == len(r.keys) {
		r.Reset()
		return Result{Dropped: true}
	}
	r.keys[r.n] = k
	r.n++
	r.node = next
	if b := next.leaf; b != nil {
		r.count, r.reg, r.arg = 0, 0, b
	}
	r.showOK = false
	r.armed = !r.o.NoTimeout
	if r.armed {
		r.deadline = now.Add(r.o.Timeout)
	}
	return Result{Pending: true}
}

func (r *Resolver) Pending() bool {
	return r.n > 0 || r.count > 0 || r.reg != 0 || r.regWait || r.arg != nil
}

func (r *Resolver) Showcmd() string {
	if r.showOK {
		return r.show
	}
	var b strings.Builder
	if r.reg != 0 || r.regWait {
		b.WriteByte('"')
		if r.reg != 0 {
			b.WriteRune(r.reg)
		}
	}
	if r.count > 0 {
		b.WriteString(strconv.Itoa(r.count))
	}
	b.WriteString(SeqString(r.keys[:r.n]))
	r.show, r.showOK = b.String(), true
	return r.show
}

func (r *Resolver) WhichKey(ctx Context) string {
	if !r.o.WhichKey || r.node == nil || r.n == 0 || ctx != r.ctx || len(r.node.next) == 0 {
		return ""
	}
	next := make([]string, 0, len(r.node.next))
	for k := range r.node.next {
		next = append(next, k.String())
	}
	slices.Sort(next)
	return SeqString(r.keys[:r.n]) + ": " + strings.Join(next, " · ")
}

func (r *Resolver) Table() *Table { return r.t }

func (r *Resolver) WhichKeyText(ctx Context, cat *i18n.Catalog) string {
	if !r.o.WhichKey || r.node == nil || r.n == 0 || ctx != r.ctx || cat == nil || len(r.node.next) == 0 {
		return ""
	}
	type item struct{ key, label string }
	items := make([]item, 0, len(r.node.next))
	for k, child := range r.node.next {
		label := "…"
		if child.leaf != nil {
			label = cat.Short(child.leaf.Help)
		}
		items = append(items, item{k.String(), label})
	}
	slices.SortFunc(items, func(a, b item) int { return strings.Compare(a.key, b.key) })
	var b strings.Builder
	b.WriteString(SeqString(r.keys[:r.n]))
	b.WriteString(":")
	for i, it := range items {
		if i > 0 {
			b.WriteString(" ·")
		}
		b.WriteByte(' ')
		b.WriteString(it.key)
		b.WriteByte(' ')
		b.WriteString(it.label)
	}
	return b.String()
}
