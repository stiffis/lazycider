package app

import (
	"slices"
	"strings"
	"testing"

	"github.com/stiffis/lazycider/internal/backend/fake"
	"github.com/stiffis/lazycider/internal/i18n"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/tui/comp"
	"github.com/stiffis/lazycider/internal/tui/comp/tracklist/pane"
	"github.com/stiffis/lazycider/internal/ui/keymap"
	"github.com/stiffis/lazycider/internal/ui/layout"
	"github.com/stiffis/lazycider/internal/ui/listview"
)

type selActor struct {
	actor
	view listview.View
	refs []music.ItemRef
}

func (s *selActor) Act(env *comp.Env, inv keymap.Invocation) comp.Outcome {
	if pane.Motion(&s.view, inv) {
		s.rev++
		return comp.Outcome{Handled: true}
	}
	return s.actor.Act(env, inv)
}

func (s *selActor) Selection() *listview.View { return &s.view }

func (s *selActor) Touch() { s.rev++ }

func (s *selActor) Refs(lo, hi int) []music.ItemRef { return slices.Clone(s.refs[lo : hi+1]) }

func (s *selActor) Labels(lo, hi int) []string {
	out := make([]string, 0, hi-lo+1)
	for i := lo; i <= hi; i++ {
		out = append(out, s.refs[i].ID)
	}
	return out
}

func selRig(t *testing.T, ctx keymap.Context) (*rig, *selActor) {
	t.Helper()
	r := newRig(t, 120, 40, fake.Options{})
	lists, err := r.be.Playlists(t.Context())
	if err != nil || len(lists) == 0 {
		t.Fatalf("fake playlists: %v", err)
	}
	page, err := r.be.Tracks(t.Context(), lists[0].Ref, "")
	if err != nil || len(page.Tracks) < 4 {
		t.Fatalf("fake tracks %d: %v", len(page.Tracks), err)
	}
	s := &selActor{actor: actor{rev: 1, ctx: ctx}}
	for _, it := range page.Tracks {
		s.refs = append(s.refs, it.Ref)
	}
	s.view = listview.View{Len: len(s.refs), Height: 20}
	r.a.setRegion(int(layout.RegRight), s)
	r.a.setFocus(layout.RegRight)
	return r, s
}

func TestVisualYankRegistersPutAndDot(t *testing.T) {
	r, s := selRig(t, keymap.CtxList)
	regs := &r.a.ist().regs
	r.keys("V2j")
	if r.a.mode != keymap.ModeVisual || !s.view.Visual || s.view.Cursor != 2 {
		t.Fatalf("V2j: mode %d view %+v", r.a.mode, s.view)
	}
	r.keys("y")
	if r.a.mode != keymap.ModeNormal || s.view.Visual || s.view.Cursor != 0 {
		t.Fatalf("y left mode %d view %+v", r.a.mode, s.view)
	}
	if !slices.Equal(regs.get(0), s.refs[:3]) || !slices.Equal(regs.get('0'), s.refs[:3]) {
		t.Fatalf("unnamed %v, yank %v", regs.get(0), regs.get('0'))
	}
	r.expectNotice(i18n.InputMsgYanked)
	r.keys(`"ayy`)
	r.keys(`"Ayj`)
	if want := []music.ItemRef{s.refs[0], s.refs[0], s.refs[1]}; !slices.Equal(regs.get('a'), want) || !slices.Equal(regs.get('A'), want) {
		t.Fatalf(`"a holds %v`, regs.get('a'))
	}
	if !slices.Equal(regs.get('0'), s.refs[:3]) {
		t.Fatal("a named yank replaced register 0")
	}
	r.keys(`"_yy`)
	if !slices.Equal(regs.get(0), regs.get('a')) {
		t.Fatal("the black hole register changed the unnamed register")
	}
	calls := r.be.Control().Calls
	before := calls()["control"]
	r.keys("p")
	r.keys(".")
	if got := calls()["control"] - before; got != 2 {
		t.Fatalf("p then . sent %d play-next requests", got)
	}
	r.keys(`"zp`)
	r.expectNotice(i18n.InputMsgNothingInRegister)
	r.keys("gv")
	if r.a.mode != keymap.ModeVisual || s.view.Anchor != 0 || s.view.Cursor != 2 {
		t.Fatalf("gv: mode %d view %+v", r.a.mode, s.view)
	}
	r.keys("o")
	if s.view.Anchor != 2 || s.view.Cursor != 0 {
		t.Fatalf("o: %+v", s.view)
	}
	r.keys("<Esc>")
	if r.a.mode != keymap.ModeNormal || s.view.Visual {
		t.Fatalf("Esc: mode %d view %+v", r.a.mode, s.view)
	}
}

func TestVisualRemoveAndExchangeInUpNext(t *testing.T) {
	r, s := selRig(t, keymap.CtxQueue)
	r.keys("jVjd")
	if len(s.got) != 1 || s.got[0].Action != keymap.ActRemove || s.got[0].Count != 2 || s.view.Cursor != 1 {
		t.Fatalf("Vjd: %+v cursor %d", s.got, s.view.Cursor)
	}
	if !slices.Equal(r.a.ist().regs.get(0), s.refs[1:3]) {
		t.Fatalf("removed items not in the register: %v", r.a.ist().regs.get(0))
	}
	r.keys(".")
	if len(s.got) != 2 || s.got[1].Action != keymap.ActRemove || s.got[1].Count != 2 {
		t.Fatalf(". after Vjd: %+v", s.got)
	}
	r.keys("gg2dj")
	if len(s.got) != 3 || s.got[2].Count != 3 || s.view.Cursor != 0 {
		t.Fatalf("2dj: %+v", s.got)
	}
	r.keys(`"_dd`)
	if len(s.got) != 4 || !slices.Equal(r.a.ist().regs.get(0), s.refs[0:3]) {
		t.Fatalf(`"_dd touched the register: %v`, r.a.ist().regs.get(0))
	}
	r.keys("2]e.")
	if len(s.got) != 6 || s.got[4].Action != keymap.ActExchangeDown || s.got[5].Action != keymap.ActExchangeDown || s.got[5].Count != 2 {
		t.Fatalf("2]e then .: %+v", s.got[4:])
	}
}

func TestDotWithoutAChangeAndVisualOutsideLists(t *testing.T) {
	r := newRig(t, 120, 40, fake.Options{})
	r.keys(".")
	r.expectNotice(i18n.InputMsgNothingToRepeat)
	g := &actor{rev: 1, ctx: keymap.CtxList}
	r.a.setRegion(int(layout.RegRight), g)
	r.a.setFocus(layout.RegRight)
	r.keys("V")
	if r.a.mode != keymap.ModeNormal {
		t.Fatalf("V entered mode %d in a pane without rows", r.a.mode)
	}
}

func TestRegistersCommandListsWhatWasYanked(t *testing.T) {
	r, s := selRig(t, keymap.CtxList)
	r.keys("V2jy")
	r.keys(`j"byy`)
	c, ok := r.a.registersContent("")
	if !ok || len(c.Groups) != 1 {
		t.Fatalf("registers %+v", c)
	}
	var keys []string
	for _, it := range c.Groups[0].Items {
		keys = append(keys, it.Keys)
	}
	if strings.Join(keys, " ") != `"" "0 "b` {
		t.Fatalf("listed %q", keys)
	}
	if got := c.Groups[0].Items[1].Text; got != "3 items: "+s.refs[0].ID+" · "+s.refs[1].ID+" · "+s.refs[2].ID {
		t.Fatalf("register 0 shows %q", got)
	}
	if got := c.Groups[0].Items[2].Text; got != "1 item: "+s.refs[1].ID {
		t.Fatalf("register b shows %q", got)
	}
	r.keys(":")
	r.typeText("reg B")
	r.keys("<CR>")
	if !r.a.ist().overlay {
		t.Fatal(":reg B did not open the list")
	}
	if c, _ := r.a.registersContent("B"); len(c.Groups[0].Items) != 1 || c.Groups[0].Items[0].Keys != `"b` {
		t.Fatalf(":reg B lists %+v", c.Groups[0].Items)
	}
	r.keys("q:")
	r.typeText("di z")
	r.keys("<CR>")
	r.expectNotice(i18n.InputMsgNothingInRegister)
}
