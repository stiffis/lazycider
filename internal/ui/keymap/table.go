package keymap

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/stiffis/lazycider/internal/caps"
	"github.com/stiffis/lazycider/internal/i18n"
)

var ErrConflict = errors.New("keymap: conflicting bindings")

type ArgKind uint8

const (
	ArgNone ArgKind = iota
	ArgMark
	ArgJump
)

func (k ArgKind) Accepts(r rune) bool {
	switch k {
	case ArgMark:
		return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'
	case ArgJump:
		return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r == '\'' || r == '`'
	}
	return false
}

type CountKind uint8

const (
	CountIgnore CountKind = iota
	CountRepeat
	CountRequired
)

type Binding struct {
	Seq    []Key
	Action Action
	Motion Action
	Arg    ArgKind
	Counts CountKind
	Help   i18n.Key
	Ctx    CtxSet
	Modes  ModeSet
	Cap    caps.Set
}

type node struct {
	next map[Key]*node
	leaf *Binding
}

type Table struct {
	binds []Binding
	roots [ModeCount][ContextCount]*node
	err   error
	full  bool
}

func NewTable(binds []Binding) *Table {
	t := &Table{binds: slices.Clone(binds)}
	for m := Mode(0); m < ModeCount; m++ {
		for c := Context(0); c < ContextCount; c++ {
			root, err := t.build(m, c)
			if err != nil && t.err == nil {
				t.err = err
			}
			t.roots[m][c] = root
		}
	}
	return t
}

func (t *Table) layer(m Mode, c Context, global bool) []*Binding {
	var out []*Binding
	for i := range t.binds {
		b := &t.binds[i]
		if !b.Modes.Has(m) || !b.Ctx.Has(c) || (b.Ctx == CtxAll) != global {
			continue
		}
		out = append(out, b)
	}
	return out
}

func (t *Table) build(m Mode, c Context) (*node, error) {
	root := &node{next: map[Key]*node{}}
	for _, global := range []bool{true, false} {
		seen := map[string]bool{}
		for _, b := range t.layer(m, c, global) {
			if len(b.Seq) == 0 || len(b.Seq) > 8 {
				return root, fmt.Errorf("%w: empty or too long sequence for action %d", ErrConflict, b.Action)
			}
			s := SeqString(b.Seq)
			if seen[s] {
				return root, fmt.Errorf("%w: %s bound twice in one layer", ErrConflict, s)
			}
			seen[s] = true
			if err := insert(root, b); err != nil {
				return root, fmt.Errorf("%w: %s %v", ErrConflict, s, err)
			}
		}
	}
	return root, nil
}

func insert(root *node, b *Binding) error {
	n := root
	for i, k := range b.Seq {
		if n.leaf != nil {
			return errors.New("extends a complete command")
		}
		child := n.next[k]
		if child == nil {
			child = &node{}
			if n.next == nil {
				n.next = map[Key]*node{}
			}
			n.next[k] = child
		}
		n = child
		if i == len(b.Seq)-1 {
			if len(n.next) > 0 {
				return errors.New("is a prefix of another command")
			}
			n.leaf = b
		}
	}
	return nil
}

func (t *Table) Validate() error { return t.err }

func (t *Table) root(m Mode, c Context) *node {
	if m >= ModeCount || c >= ContextCount {
		return nil
	}
	return t.roots[m][c]
}

func Bindings(t *Table, ctx Context, c caps.Set) []Binding {
	var out []Binding
	for _, b := range t.binds {
		if b.Ctx.Has(ctx) && c.Has(b.Cap) {
			out = append(out, b)
		}
	}
	return out
}

type hintKey struct {
	ctx Context
	act Action
}

type Hints struct {
	m map[hintKey]string
}

func NewHints(t *Table) *Hints {
	h := &Hints{m: map[hintKey]string{}}
	for _, b := range t.binds {
		s := Display(SeqString(b.Seq))
		for c := Context(0); c < ContextCount; c++ {
			k := hintKey{c, b.Action}
			if _, ok := h.m[k]; !ok && b.Ctx.Has(c) {
				h.m[k] = s
			}
		}
	}
	return h
}

func Display(seq string) string {
	if !strings.Contains(seq, "<lt>") && !strings.Contains(seq, "<Bar>") {
		return seq
	}
	return strings.ReplaceAll(strings.ReplaceAll(seq, "<lt>", "<"), "<Bar>", "|")
}

func (h *Hints) For(ctx Context, a Action) string {
	if h == nil {
		return ""
	}
	return h.m[hintKey{ctx, a}]
}
