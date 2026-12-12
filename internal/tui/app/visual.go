package app

import (
	"slices"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/stiffis/lazycider/internal/config"
	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/i18n"
	"github.com/stiffis/lazycider/internal/intent"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/term/osc"
	"github.com/stiffis/lazycider/internal/tui/comp"
	"github.com/stiffis/lazycider/internal/tui/comp/tracklist/pane"
	"github.com/stiffis/lazycider/internal/ui/keymap"
	"github.com/stiffis/lazycider/internal/ui/listview"
)

const (
	maxRegisterItems = 200
	maxPutItems      = 50
)

type selector interface {
	comp.Actor
	Selection() *listview.View
	Refs(lo, hi int) []music.ItemRef
	Labels(lo, hi int) []string
	Touch()
}

type register struct {
	refs   []music.ItemRef
	labels []string
}

type registers struct {
	m map[rune]register
}

func capped[T any](s []T) []T { return slices.Clone(s[:min(len(s), maxRegisterItems)]) }

func (r *registers) store(reg rune, refs []music.ItemRef, labels []string, yank bool) {
	if reg == '_' || len(refs) == 0 {
		return
	}
	if r.m == nil {
		r.m = make(map[rune]register, 8)
	}
	e := register{refs: capped(refs), labels: capped(labels)}
	switch {
	case reg >= 'A' && reg <= 'Z':
		low := reg - 'A' + 'a'
		old := r.m[low]
		e = register{refs: capped(append(slices.Clone(old.refs), e.refs...)), labels: capped(append(slices.Clone(old.labels), e.labels...))}
		r.m[low] = e
	case reg >= 'a' && reg <= 'z' || reg == '0':
		r.m[reg] = e
	case reg == 0 && yank:
		r.m['0'] = e
	}
	r.m['"'] = e
}

func (r *registers) entry(reg rune) register {
	switch {
	case reg == 0:
		reg = '"'
	case reg >= 'A' && reg <= 'Z':
		reg = reg - 'A' + 'a'
	case reg == '_' || reg == '+':
		return register{}
	}
	return r.m[reg]
}

func (r *registers) get(reg rune) []music.ItemRef { return r.entry(reg).refs }

func registerName(reg rune) string {
	if reg == 0 {
		reg = '"'
	}
	return `"` + string(reg)
}

func (a *App) selection(actor comp.Actor) (selector, *listview.View) {
	s, ok := actor.(selector)
	if !ok {
		return nil, nil
	}
	v := s.Selection()
	if v == nil {
		return nil, nil
	}
	return s, v
}

func (a *App) leaveVisual() {
	st := a.ist()
	if s := st.visual; s != nil {
		if v := s.Selection(); v != nil {
			v.StopVisual()
		}
		s.Touch()
	}
	st.visual = nil
	if a.mode == keymap.ModeVisual {
		a.setMode(keymap.ModeNormal)
	}
}

func (a *App) syncVisual(actor comp.Actor) {
	st := a.ist()
	if st.visual == nil || a.mode != keymap.ModeVisual {
		return
	}
	if s, ok := actor.(selector); !ok || s != st.visual || s.Selection() == nil || !s.Selection().Visual {
		a.leaveVisual()
	}
}

func (a *App) enterVisual(s selector, v *listview.View, reselect bool) {
	ok := false
	if reselect {
		ok = v.Reselect()
		if !ok {
			a.notice(event.SevInfo, i18n.InputMsgNoVisual)
		}
	} else {
		ok = v.StartVisual()
	}
	if !ok {
		return
	}
	s.Touch()
	a.ist().visual = s
	a.setMode(keymap.ModeVisual)
}

func rangeAction(act keymap.Action) bool {
	switch act {
	case keymap.ActYank, keymap.ActRemove, keymap.ActPlayNext, keymap.ActPlayLater:
		return true
	}
	return false
}

func (a *App) editAction(actor comp.Actor, ctx keymap.Context, inv keymap.Invocation) bool {
	st := a.ist()
	visual := a.mode == keymap.ModeVisual
	s, v := a.selection(actor)
	switch inv.Action {
	case keymap.ActVisual, keymap.ActVisualReselect:
		if v != nil {
			a.enterVisual(s, v, inv.Action == keymap.ActVisualReselect)
		}
		return true
	case keymap.ActEscape:
		if !visual {
			return false
		}
		a.leaveVisual()
		return true
	case keymap.ActVisualSwap:
		if v != nil {
			v.SwapEnds()
			s.Touch()
		}
		return true
	case keymap.ActPut, keymap.ActPutBefore:
		a.put(inv)
		st.last = inv
		return true
	case keymap.ActDot:
		a.repeat(actor, ctx, inv)
		return true
	case keymap.ActMark:
		a.setMark(inv.Arg)
		return true
	case keymap.ActJumpMark:
		a.jumpMark(inv.Arg)
		return true
	case keymap.ActUndo, keymap.ActRedo:
		a.undoRedo(inv.Action == keymap.ActRedo, inv.N())
		return true
	case keymap.ActExchangeDown, keymap.ActExchangeUp:
		st.last = inv
		return false
	case keymap.ActOpen:
		if !visual || v == nil {
			return false
		}
		lo, hi := v.Span()
		a.leaveVisual()
		v.GoTo(lo)
		s.Touch()
		if out := actor.Act(&a.env, keymap.Invocation{Action: keymap.ActOpen}); out.Handled {
			a.effect(out.Effect)
		}
		if hi > lo {
			a.dispatch(intent.Enqueue{Refs: s.Refs(lo+1, hi), Next: true})
		}
		return true
	}
	if !rangeAction(inv.Action) || v == nil {
		return false
	}
	if inv.Action == keymap.ActRemove && ctx != keymap.CtxQueue {
		return false
	}
	lo, hi := pane.Span(*v, inv)
	if hi < lo {
		a.leaveVisual()
		return true
	}
	refs := s.Refs(lo, hi)
	if visual {
		a.leaveVisual()
	}
	v.GoTo(lo)
	s.Touch()
	n := hi - lo + 1
	switch inv.Action {
	case keymap.ActYank:
		a.yank(inv.Reg, refs, s.Labels(lo, hi))
		return true
	case keymap.ActPlayNext, keymap.ActPlayLater:
		a.dispatch(intent.Enqueue{Refs: refs, Next: inv.Action == keymap.ActPlayNext})
	case keymap.ActRemove:
		st.regs.store(inv.Reg, refs, s.Labels(lo, hi), false)
		del := keymap.Invocation{Action: keymap.ActRemove, Count: n}
		if n > confirmOver {
			a.askConfirm(del, nil, i18n.InputMsgConfirmRemove, n)
		} else if out := actor.Act(&a.env, del); out.Handled {
			a.effect(out.Effect)
		}
	}
	st.last = keymap.Invocation{Action: inv.Action, Count: n, Reg: inv.Reg}
	return true
}

func (a *App) yank(reg rune, refs []music.ItemRef, labels []string) {
	st := a.ist()
	st.regs.store(reg, refs, labels, true)
	if reg == '+' && a.deps.Clipboard != nil && st.keys.Clipboard == config.ClipboardOSC52 {
		if seq := osc.Clipboard(strings.Join(labels, "\n")); seq != "" {
			clip := a.deps.Clipboard
			a.cmds = append(a.cmds, func() tea.Msg {
				clip(seq)
				return nil
			})
		}
	}
	a.notice(event.SevInfo, i18n.InputMsgYanked, strconv.Itoa(len(refs)))
}

func (a *App) put(inv keymap.Invocation) {
	refs := a.ist().regs.get(inv.Reg)
	if len(refs) == 0 {
		a.notice(event.SevError, i18n.InputMsgNothingInRegister, registerName(inv.Reg))
		return
	}
	out := make([]music.ItemRef, 0, min(maxPutItems, len(refs)*inv.N()))
	for i := 0; i < inv.N() && len(out) < maxPutItems; i++ {
		out = append(out, refs[:min(len(refs), maxPutItems-len(out))]...)
	}
	a.dispatch(intent.Enqueue{Refs: out, Next: inv.Action == keymap.ActPut})
}

func (a *App) repeat(actor comp.Actor, ctx keymap.Context, inv keymap.Invocation) {
	last := a.ist().last
	if last.Action == keymap.ActNone {
		a.notice(event.SevInfo, i18n.InputMsgNothingToRepeat)
		return
	}
	if inv.Count > 0 {
		last.Count = inv.Count
	}
	if a.editAction(actor, ctx, last) {
		return
	}
	if actor != nil {
		if out := actor.Act(&a.env, last); out.Handled {
			a.effect(out.Effect)
		}
	}
}
