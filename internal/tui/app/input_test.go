package app

import (
	"io"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/stiffis/lazycider/internal/backend/fake"
	"github.com/stiffis/lazycider/internal/caps"
	"github.com/stiffis/lazycider/internal/clock"
	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/i18n"
	"github.com/stiffis/lazycider/internal/intent"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/tui/comp"
	"github.com/stiffis/lazycider/internal/ui/keymap"
	"github.com/stiffis/lazycider/internal/ui/layout"
	"github.com/stiffis/lazycider/internal/ui/lineinput"
)

type rig struct {
	t    *testing.T
	m    Model
	a    *App
	be   *fake.Backend
	clk  *clock.Fake
	rec  *recorder
	msgs []tea.Msg
}

type recorder struct {
	rev    uint64
	events []event.Event
}

func (r *recorder) Rev() uint64 { return r.rev }

func (r *recorder) View(env *comp.Env, box comp.Box) []string { return blank(box) }

func (r *recorder) Handle(env *comp.Env, ev event.Event) comp.Effect {
	r.events = append(r.events, ev)
	return comp.Effect{}
}

func (r *recorder) Kinds() []event.Kind {
	return []event.Kind{event.KindNotice, event.KindKeysPending, event.KindModeChanged, event.KindPromptChanged, event.KindFocusChanged, event.KindRouteChanged, event.KindListSearch}
}

func (r *recorder) notices() []event.Notice {
	var out []event.Notice
	for _, e := range r.events {
		if n, ok := e.(event.Notice); ok {
			out = append(out, n)
		}
	}
	return out
}

func (r *recorder) lastNotice() (event.Notice, bool) {
	ns := r.notices()
	if len(ns) == 0 {
		return event.Notice{}, false
	}
	return ns[len(ns)-1], true
}

type actor struct {
	rev  uint64
	ctx  keymap.Context
	got  []keymap.Invocation
	want map[keymap.Action]bool
}

func (c *actor) Rev() uint64 { return c.rev }

func (c *actor) View(env *comp.Env, box comp.Box) []string { return blank(box) }

func (c *actor) Context() keymap.Context { return c.ctx }

func (c *actor) Act(env *comp.Env, inv keymap.Invocation) comp.Outcome {
	if c.want != nil && !c.want[inv.Action] {
		return comp.Outcome{}
	}
	c.got = append(c.got, inv)
	return comp.Outcome{Handled: true}
}

func newRig(t *testing.T, w, h int, o fake.Options) *rig {
	t.Helper()
	clk := clock.NewFake(time.Unix(1_800_000_000, 0))
	o.Clock = clk
	o.Without |= caps.Watch
	be := fake.New(o)
	m := New(Deps{Backend: be, Clock: clk, Strict: true})
	t.Cleanup(m.Close)
	r := &rig{t: t, m: m, a: m.a, be: be, clk: clk, rec: &recorder{rev: 1}}
	r.send(tea.WindowSizeMsg{Width: w, Height: h})
	r.run(m.Init())
	if !r.a.loaded {
		t.Fatal("the app did not load")
	}
	r.a.setRegion(int(layout.RegStatusline), r.rec)
	return r
}

func timer(c tea.Cmd) bool {
	fn := runtime.FuncForPC(reflect.ValueOf(c).Pointer())
	return fn != nil && (strings.Contains(fn.Name(), ".Tick.func") || strings.Contains(fn.Name(), ".Every.func"))
}

var cmdSlice = reflect.TypeOf([]tea.Cmd(nil))

func (r *rig) run(cmd tea.Cmd) {
	queue := []tea.Cmd{cmd}
	for steps := 0; len(queue) > 0; steps++ {
		if steps > 10000 {
			r.t.Fatal("command loop did not settle")
		}
		c := queue[0]
		queue = queue[1:]
		if c == nil || timer(c) {
			continue
		}
		msg := c()
		switch v := msg.(type) {
		case nil:
			continue
		case tea.BatchMsg:
			queue = append(queue, v...)
			continue
		case tea.QuitMsg:
			r.msgs = append(r.msgs, msg)
			continue
		}
		if rv := reflect.ValueOf(msg); rv.Kind() == reflect.Slice && rv.Type().ConvertibleTo(cmdSlice) {
			queue = append(queue, rv.Convert(cmdSlice).Interface().([]tea.Cmd)...)
			continue
		}
		if _, ok := msg.(tea.SuspendMsg); ok {
			r.msgs = append(r.msgs, msg)
			continue
		}
		_, out := r.m.Update(msg)
		queue = append(queue, out)
	}
}

func (r *rig) send(msg tea.Msg) {
	_, cmd := r.m.Update(msg)
	r.run(cmd)
}

func keyMsgs(seq string) []tea.KeyMsg {
	var out []tea.KeyMsg
	for _, k := range keymap.MustSeq(seq) {
		if k.Type == tea.KeyRunes {
			out = append(out, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{k.Rune}, Alt: k.Alt})
			continue
		}
		out = append(out, tea.KeyMsg{Type: k.Type, Alt: k.Alt})
	}
	return out
}

func (r *rig) keys(seq string) {
	for _, k := range keyMsgs(seq) {
		r.send(k)
	}
}

func (r *rig) typeText(s string) {
	for _, c := range s {
		if c == ' ' {
			r.send(tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}})
			continue
		}
		r.send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{c}})
	}
}

func (r *rig) controls() int { return r.be.Control().Calls()[fake.EndpointControl] }

func (r *rig) quitSeen() bool {
	for _, m := range r.msgs {
		if _, ok := m.(tea.QuitMsg); ok {
			return true
		}
	}
	return false
}

func (r *rig) expectNotice(k i18n.Key) event.Notice {
	r.t.Helper()
	n, ok := r.rec.lastNotice()
	if !ok || n.Key != k {
		r.t.Fatalf("last notice %+v, want key %d", n, k)
	}
	return n
}

func TestK4_QuitCommandsEmitQuitMsg(t *testing.T) {
	for _, seq := range []string{":q<CR>", ":q!<CR>", ":wq<CR>", ":x<CR>", ":qa<CR>", "ZZ", "ZQ"} {
		t.Run(seq, func(t *testing.T) {
			r := newRig(t, 120, 40, fake.Options{})
			r.keys(seq)
			if !r.quitSeen() || !r.a.quitting {
				t.Fatalf("%s did not produce tea.QuitMsg", seq)
			}
		})
	}
}

func TestQuittingDropsEveryLaterKey(t *testing.T) {
	r := newRig(t, 120, 40, fake.Options{})
	r.keys("ZQ")
	before := r.controls()
	r.keys("<Space>:")
	if r.a.prompt != promptNone || r.controls() != before {
		t.Fatal("keys after quit were handled")
	}
}

func TestFocusGraphIsGeometricAndNeverWraps(t *testing.T) {
	r := newRig(t, 120, 40, fake.Options{})
	r.a.setFocus(layout.RegSidebar)
	steps := []struct {
		seq  string
		want layout.Region
	}{
		{"<C-l>", layout.RegPage},
		{"<C-l>", layout.RegRight},
		{"<C-l>", layout.RegRight},
		{"<C-w>h", layout.RegPage},
		{"<C-h>", layout.RegSidebar},
		{"<C-h>", layout.RegSidebar},
		{"2<C-l>", layout.RegRight},
		{"<C-j>", layout.RegRight},
		{"<C-w>w", layout.RegSidebar},
		{"<C-w>W", layout.RegRight},
		{"2<C-w>w", layout.RegPage},
		{"<C-w>p", layout.RegRight},
		{"<C-w>t", layout.RegSidebar},
		{"<C-w>b", layout.RegRight},
	}
	for _, s := range steps {
		r.keys(s.seq)
		if r.a.focus.pane != s.want {
			t.Fatalf("after %s focus is %d, want %d", s.seq, r.a.focus.pane, s.want)
		}
	}
}

func TestEnteringAColumnLandsOnItsLastUsedPane(t *testing.T) {
	r := newRig(t, 120, 40, fake.Options{})
	r.a.setFocus(layout.RegPage)
	r.keys("<C-l>")
	r.keys("<C-h>")
	r.keys("<C-h>")
	r.keys("<C-l><C-l>")
	if r.a.focus.pane != layout.RegRight {
		t.Fatalf("focus %d", r.a.focus.pane)
	}
}

func TestFocusFollowsVisibilityAndRevisionGuardsAsyncMoves(t *testing.T) {
	r := newRig(t, 120, 40, fake.Options{})
	r.a.setFocus(layout.RegRight)
	rev := r.a.focus.rev
	r.keys("gq")
	if r.a.right != intent.RightClosed || r.a.focus.pane != layout.RegPage {
		t.Fatalf("closing the panel left focus on %d (right %d)", r.a.focus.pane, r.a.right)
	}
	if r.a.FocusIfUnmoved(rev, layout.RegSidebar) {
		t.Fatal("a stale revision moved focus")
	}
	if !r.a.FocusIfUnmoved(r.a.focus.rev, layout.RegSidebar) || r.a.focus.pane != layout.RegSidebar {
		t.Fatal("a current revision could not move focus")
	}
}

func TestPaneCloseAndOnly(t *testing.T) {
	r := newRig(t, 120, 40, fake.Options{})
	r.a.setFocus(layout.RegPage)
	r.keys("<C-w>c")
	r.expectNotice(i18n.InputMsgCannotCloseLast)
	r.keys("<C-w>o")
	if r.a.lay.Visible(layout.RegSidebar) || r.a.lay.Visible(layout.RegRight) {
		t.Fatal("<C-w>o left a side pane visible")
	}
	r.keys("<C-w>o")
	if !r.a.lay.Visible(layout.RegSidebar) || !r.a.lay.Visible(layout.RegRight) || r.a.right != intent.RightUpNext {
		t.Fatal("a second <C-w>o did not restore the panes")
	}
	r.a.setFocus(layout.RegSidebar)
	r.keys("<C-w>c")
	if r.a.lay.Visible(layout.RegSidebar) || r.a.focus.pane != layout.RegPage {
		t.Fatalf("<C-w>c on the sidebar: visible %v focus %d", r.a.lay.Visible(layout.RegSidebar), r.a.focus.pane)
	}
}

func TestRouterHistoryIsBoundedAndAlternates(t *testing.T) {
	r := newRig(t, 120, 40, fake.Options{})
	r.keys("gs")
	if rt, _ := r.a.router.Current(); rt.Page != intent.PageSettings {
		t.Fatalf("gs opened %v", rt.Page)
	}
	r.keys("<C-o>")
	if rt, _ := r.a.router.Current(); rt.Page != intent.PageHome {
		t.Fatalf("<C-o> went to %v", rt.Page)
	}
	r.keys("<C-i>")
	r.keys("<C-^>")
	if rt, _ := r.a.router.Current(); rt.Page != intent.PageHome {
		t.Fatalf("<C-^> went to %v", rt.Page)
	}
	r.keys("<C-^>")
	if rt, _ := r.a.router.Current(); rt.Page != intent.PageSettings {
		t.Fatalf("second <C-^> went to %v", rt.Page)
	}
	r.keys("<C-i>")
	r.expectNotice(i18n.InputMsgNoNewerPage)
	for i := 0; i < 2*historyCap; i++ {
		r.a.dispatch(intent.Search{Text: "q" + string(rune('a'+i%26)) + string(rune('a'+i/26))})
	}
	hist, pos := r.a.router.Jumps()
	if len(hist) != historyCap || pos != historyCap-1 || len(r.a.router.live) > liveCap {
		t.Fatalf("history %d pos %d live %d", len(hist), pos, len(r.a.router.live))
	}
}

func TestBackKeysWalkHistoryAndEscNeverNavigates(t *testing.T) {
	r := newRig(t, 120, 40, fake.Options{})
	r.keys("gs")
	r.keys("<Esc><Esc>")
	if rt, _ := r.a.router.Current(); rt.Page != intent.PageSettings {
		t.Fatal("<Esc> navigated")
	}
	r.keys("<BS>")
	if rt, _ := r.a.router.Current(); rt.Page != intent.PageHome {
		t.Fatal("<BS> did not go back")
	}
	r.keys("<BS>")
	r.expectNotice(i18n.InputMsgNoOlderPage)
}

func TestCommandLineEditsCompletesAndRuns(t *testing.T) {
	r := newRig(t, 120, 40, fake.Options{})
	r.keys(":")
	if r.a.prompt != promptCommand || r.a.mode != keymap.ModeCmdline {
		t.Fatal(": did not open the command line")
	}
	r.typeText("set backg")
	r.keys("<Tab>")
	if r.a.input.Value() != "set background" {
		t.Fatalf("completion: %q", r.a.input.Value())
	}
	r.typeText("=")
	r.keys("<Tab>")
	items, sel := r.a.input.Candidates()
	if len(items) != 3 || sel != 0 || r.a.input.Value() != "set background=dark" {
		t.Fatalf("value completion: %q %d %q", items, sel, r.a.input.Value())
	}
	var prompt event.PromptChanged
	for _, e := range r.rec.events {
		if p, ok := e.(event.PromptChanged); ok {
			prompt = p
		}
	}
	if !prompt.Open || prompt.Prefix != ':' || prompt.Value != "set background=dark" || len(prompt.Items) != 3 {
		t.Fatalf("status line was not told about the prompt: %+v", prompt)
	}
	r.keys("<CR>")
	if r.a.prompt != promptNone || r.a.mode != keymap.ModeNormal {
		t.Fatal("submit did not close the prompt")
	}
	r.keys(":")
	r.typeText("nosuch")
	r.keys("<CR>")
	n := r.expectNotice(i18n.CoreUnknownCommand)
	if len(n.Args) != 1 || n.Args[0] != "nosuch" {
		t.Fatalf("E492 args %q", n.Args)
	}
	r.keys(":<BS>")
	if r.a.prompt != promptNone {
		t.Fatal("<BS> on an empty line did not leave the prompt")
	}
	r.keys(":")
	r.typeText("abc")
	r.keys("<Esc>")
	if r.a.prompt != promptNone {
		t.Fatal("<Esc> did not cancel")
	}
}

func TestCommandHistoryNeverKeepsTheToken(t *testing.T) {
	r := newRig(t, 120, 40, fake.Options{})
	r.keys(":")
	r.typeText("set token=SENTINEL-x")
	r.keys("<CR>")
	r.expectNotice(i18n.InputMsgTokenRefused)
	r.keys(":")
	r.typeText("set bg=dark")
	r.keys("<CR>")
	r.keys(":<Up>")
	if r.a.input.Value() != "set bg=dark" {
		t.Fatalf("history head %q", r.a.input.Value())
	}
	r.keys("<Up>")
	if strings.Contains(r.a.input.Value(), "SENTINEL") {
		t.Fatal("the token line reached the history")
	}
	r.keys("<Esc>@:")
	if r.a.ist().lastCmd != "set bg=dark" {
		t.Fatalf("@: repeats %q", r.a.ist().lastCmd)
	}
}

func TestPasteIsIgnoredOutsidePrompts(t *testing.T) {
	r := newRig(t, 120, 40, fake.Options{})
	before := r.controls()
	r.send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("ggdG :q\r"), Paste: true})
	r.expectNotice(i18n.CorePasteIgnored)
	r.send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(strings.Repeat("j", 17))})
	if r.a.prompt != promptNone || r.a.quitting || r.controls() != before {
		t.Fatal("a paste acted in Normal mode")
	}
	r.keys(":")
	r.send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("se\x1b]0;x\x07t bg\n"), Paste: true})
	if v := r.a.input.Value(); v != "se]0;xt bg " && strings.ContainsAny(v, "\x1b\x07\n") {
		t.Fatalf("paste in a prompt was not sanitized: %q", v)
	}
}

func TestPlaybackKeysReachTheControlLane(t *testing.T) {
	r := newRig(t, 120, 40, fake.Options{})
	r.be.Control().SetQueue([]music.Track{{Ref: music.ItemRef{Kind: music.KindSong, ID: "1"}, Title: "a"}, {Ref: music.ItemRef{Kind: music.KindSong, ID: "2"}, Title: "b"}, {Ref: music.ItemRef{Kind: music.KindSong, ID: "3"}, Title: "c"}}, 0)
	for _, seq := range []string{"<Space>", ">", "<lt>", "]s", "+", "yos", "yor", "yoa"} {
		before := r.controls()
		r.keys(seq)
		if r.controls() <= before {
			t.Errorf("%s made no control call", seq)
		}
	}
	before := r.controls()
	r.keys("3>")
	if got := r.controls() - before; got != 3 {
		t.Errorf("3> made %d control calls, want 3", got)
	}
}

func TestMissingCapabilityIsReported(t *testing.T) {
	r := newRig(t, 120, 40, fake.Options{Without: caps.Seek})
	before := r.controls()
	r.keys("]s")
	r.expectNotice(i18n.CoreNotSupported)
	if r.controls() != before {
		t.Fatal("an unsupported key reached the backend")
	}
}

func TestTooSmallAcceptsOnlyTheCommandLineAndZKeys(t *testing.T) {
	r := newRig(t, 50, 10, fake.Options{})
	r.keys("gl")
	if r.a.right != intent.RightUpNext {
		t.Fatal("gl acted on the too-small screen")
	}
	r.keys(":")
	if r.a.prompt != promptCommand {
		t.Fatal(": was refused on the too-small screen")
	}
	r.keys("<Esc>ZQ")
	if !r.quitSeen() {
		t.Fatal("ZQ was refused on the too-small screen")
	}
}

func TestLargeQueueRemovalAsksFirst(t *testing.T) {
	r := newRig(t, 120, 40, fake.Options{})
	q := &actor{rev: 1, ctx: keymap.CtxQueue}
	r.a.setRegion(int(layout.RegRight), q)
	r.a.setFocus(layout.RegRight)
	r.keys("3dd")
	if len(q.got) != 1 || q.got[0].Action != keymap.ActRemove || q.got[0].Count != 3 {
		t.Fatalf("3dd: %+v", q.got)
	}
	r.keys("60dd")
	if len(q.got) != 1 || r.a.mode != keymap.ModeConfirm {
		t.Fatalf("60dd did not ask: %+v mode %d", q.got, r.a.mode)
	}
	r.expectNotice(i18n.InputMsgConfirmRemove)
	r.keys("n")
	if len(q.got) != 1 || r.a.mode != keymap.ModeNormal {
		t.Fatal("anything but y must mean no")
	}
	r.keys("60x")
	r.keys("y")
	if len(q.got) != 2 || q.got[1].Count != 60 {
		t.Fatalf("y did not confirm: %+v", q.got)
	}
}

func TestHelpOverlayListsOnlyBoundKeys(t *testing.T) {
	r := newRig(t, 120, 40, fake.Options{})
	r.keys("g?")
	st := r.a.ist()
	if !st.overlay || r.a.mode != keymap.ModeOverlay || !r.a.lay.Visible(layout.RegOverlay) {
		t.Fatal("g? did not open the overlay")
	}
	bound := map[string]bool{}
	for _, b := range keymap.Bindings(r.a.keys.Table(), st.helpCtx, r.a.env.Caps) {
		bound[keymap.Display(keymap.SeqString(b.Seq))] = true
	}
	n := 0
	for _, g := range st.help.Content().Groups {
		for _, it := range g.Items {
			for _, k := range strings.Fields(it.Keys) {
				n++
				if !bound[keymap.Display(k)] {
					t.Errorf("help lists %q, which is not bound", k)
				}
			}
		}
	}
	if n < 40 {
		t.Fatalf("help lists only %d keys", n)
	}
	for _, deferred := range []string{"yy", "u", "<C-r>", "p", "V", "."} {
		if bound[deferred] {
			t.Errorf("deferred key %s is bound", deferred)
		}
	}
	view := strings.Join(r.a.lines(layout.RegOverlay), "\n")
	if !strings.Contains(view, "Help · Grid") || !strings.Contains(view, "PLAYBACK") {
		t.Fatalf("overlay view:\n%s", view)
	}
	r.keys("j")
	if st.help.Top() != 1 {
		t.Fatalf("j in help: top %d", st.help.Top())
	}
	r.keys("q")
	if st.overlay || r.a.mode != keymap.ModeNormal || r.a.lay.Visible(layout.RegOverlay) {
		t.Fatal("q did not close the overlay")
	}
	r.keys(":")
	r.typeText("h options")
	r.keys("<CR>")
	if !st.overlay || !strings.Contains(strings.Join(r.a.lines(layout.RegOverlay), "\n"), "timeoutlen") {
		t.Fatal(":h options did not show the options")
	}
	r.keys("<Esc>")
	if st.overlay {
		t.Fatal("<Esc> did not close the overlay")
	}
}

func TestLegacyKeysHintTheirNewHome(t *testing.T) {
	r := newRig(t, 120, 40, fake.Options{})
	r.keys("r")
	n := r.expectNotice(i18n.InputMsgLegacyHint)
	if len(n.Args) != 2 || n.Args[1] != "R" {
		t.Fatalf("hint args %q", n.Args)
	}
	r.keys("<C-s>")
	if n := r.expectNotice(i18n.InputMsgLegacyHint); n.Args[1] != "g/" {
		t.Fatalf("hint args %q", n.Args)
	}
}

func TestPendingKeysAreAnnouncedOnlyOnChange(t *testing.T) {
	r := newRig(t, 120, 40, fake.Options{})
	count := func() int {
		n := 0
		for _, e := range r.rec.events {
			if _, ok := e.(event.KeysPending); ok {
				n++
			}
		}
		return n
	}
	r.keys("jjj")
	if count() != 0 {
		t.Fatal("plain motions announced pending keys")
	}
	r.keys("g")
	if count() != 1 {
		t.Fatal("g was not announced")
	}
	r.keys("<Esc>")
	if count() != 2 {
		t.Fatal("clearing the pending keys was not announced")
	}
}

func TestListSearchGoesToTheFocusedPane(t *testing.T) {
	r := newRig(t, 120, 40, fake.Options{})
	r.a.setRegion(int(layout.RegPage), &actor{rev: 1, ctx: keymap.CtxList, want: map[keymap.Action]bool{}})
	r.a.setFocus(layout.RegSidebar)
	r.a.setFocus(layout.RegPage)
	r.keys("n")
	r.expectNotice(i18n.InputMsgNoPrevSearch)
	r.keys("/")
	r.typeText("tokyo")
	r.keys("<CR>")
	var got event.ListSearch
	for _, e := range r.rec.events {
		if s, ok := e.(event.ListSearch); ok {
			got = s
		}
	}
	if got.Pattern != "tokyo" || got.Backward || got.Pane != uint8(r.a.focus.pane) {
		t.Fatalf("search event %+v", got)
	}
	r.keys("g/")
	r.typeText("night")
	r.keys("<CR>")
	if rt, _ := r.a.router.Current(); rt.Page != intent.PageSearch || rt.Query != "night" || r.a.focus.pane != layout.RegPage {
		t.Fatalf("catalog search route %+v focus %d", rt, r.a.focus.pane)
	}
}

func TestAltKeyInAPromptLeavesItFirst(t *testing.T) {
	r := newRig(t, 120, 40, fake.Options{})
	r.keys(":")
	r.send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("g"), Alt: true})
	r.keys("s")
	if rt, _ := r.a.router.Current(); r.a.prompt != promptNone || rt.Page != intent.PageSettings {
		t.Fatalf("alt+g s: prompt %d page %v", r.a.prompt, rt.Page)
	}
}

func TestTERM08_RepliesNeverAct(t *testing.T) {
	replies := []string{
		"\x1b]11;rgb:0000/0000/0000\x07",
		"\x1b]11;rgb:ffff/ffff/ffff\x1b\\",
		"\x1b[?62;22c",
		"\x1b[?2031;1$y",
		"\x1b_Gi=1;OK\x1b\\",
	}
	for _, reply := range replies {
		t.Run(strings.ToValidUTF8(reply[1:], "?"), func(t *testing.T) {
			r := newRig(t, 120, 40, fake.Options{})
			a := r.a
			focus, rev, right, mode, input := a.focus.pane, a.focus.rev, a.right, a.mode, a.input.Rev()
			_, pos := a.router.Jumps()
			controls := r.controls()
			for _, line := range []bool{false, true} {
				if line {
					a.openPrompt(promptCommand)
					input = a.input.Rev()
				}
				p := tea.NewProgram(r.m, tea.WithInput(strings.NewReader(reply+"\x03")), tea.WithOutput(io.Discard), tea.WithoutRenderer(), tea.WithoutSignalHandler())
				if _, err := p.Run(); err != nil {
					t.Fatal(err)
				}
				if a.input.Rev() != input || a.input.Value() != "" {
					t.Fatalf("the reply edited the line: %q", a.input.Value())
				}
				a.quitting = false
			}
			a.closePrompt()
			_, now := a.router.Jumps()
			if a.focus.pane != focus || a.focus.rev != rev || a.right != right || a.mode != mode || now != pos {
				t.Fatalf("the reply changed state: focus %d/%d right %d mode %d page %d", a.focus.pane, a.focus.rev, a.right, a.mode, now)
			}
			if a.keys.Pending() || r.controls() != controls || input == 0 {
				t.Fatalf("the reply left keys pending or reached the backend (%d controls)", r.controls()-controls)
			}
			for _, n := range r.rec.notices() {
				if n.Key != i18n.CorePasteIgnored {
					t.Fatalf("the reply raised a notice: %+v", n)
				}
			}
		})
	}
}

func TestTERM08_RealKeysStillActThroughTheProgram(t *testing.T) {
	r := newRig(t, 120, 40, fake.Options{})
	p := tea.NewProgram(r.m, tea.WithInput(strings.NewReader("\x1b]11;rgb:0000/0000/0000\x07:\x03")), tea.WithOutput(io.Discard), tea.WithoutRenderer(), tea.WithoutSignalHandler())
	if _, err := p.Run(); err != nil {
		t.Fatal(err)
	}
	if r.a.prompt != promptCommand {
		t.Fatal("a key after a reply was lost")
	}
}

func TestPromptHistoriesAreSeparate(t *testing.T) {
	r := newRig(t, 120, 40, fake.Options{})
	st := r.a.ist()
	if st.hist[promptCommand] == st.hist[promptSearch] || st.hist[promptFind] != st.hist[promptFindBack] {
		t.Fatal("history rings are shared the wrong way")
	}
	if st.hist[promptCommand].Len() != 0 || lineinput.HistorySize != 100 {
		t.Fatal("unexpected history state")
	}
}

func BenchmarkOnKeyDown(b *testing.B) {
	clk := clock.NewFake(time.Unix(1_800_000_000, 0))
	m := New(Deps{Backend: fake.New(fake.Options{Clock: clk}), Clock: clk})
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	m.Update(bootMsg{})
	j := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}}
	m.Update(j)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		m.a.onKey(j)
	}
}

func TestOnKeyMotionAllocatesNothing(t *testing.T) {
	clk := clock.NewFake(time.Unix(1_800_000_000, 0))
	m := New(Deps{Backend: fake.New(fake.Options{Clock: clk}), Clock: clk})
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	m.Update(bootMsg{})
	j := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}}
	m.a.onKey(j)
	if n := testing.AllocsPerRun(200, func() { m.a.onKey(j) }); n > 0 {
		t.Fatalf("j allocates %.1f times in the input pipeline", n)
	}
}
