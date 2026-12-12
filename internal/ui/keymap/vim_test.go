package keymap

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/stiffis/lazycider/internal/caps"
	"github.com/stiffis/lazycider/internal/i18n"
)

type vimCase struct {
	seq   string
	ctx   Context
	mode  Mode
	act   Action
	count int
}

func appendixA() []vimCase {
	L, T, Q, G, S, Y, NP, HP := CtxList, CtxTree, CtxQueue, CtxGrid, CtxSettings, CtxLyrics, CtxNowPlaying, CtxHelp
	nm, ov, cf, vi := ModeNormal, ModeOverlay, ModeConfirm, ModeVisual
	return []vimCase{
		{"<C-c>", L, nm, ActQuit, 0},
		{"<C-c>", HP, ov, ActQuit, 0},
		{"<C-c>", L, cf, ActQuit, 0},
		{"<C-z>", L, nm, ActSuspend, 0},
		{"j", L, nm, ActDown, 0},
		{"5j", L, nm, ActDown, 5},
		{"<C-n>", T, nm, ActDown, 0},
		{"k", Q, nm, ActUp, 0},
		{"3<C-p>", L, nm, ActUp, 3},
		{"j", Y, nm, ActDown, 0},
		{"h", L, nm, ActLeft, 0},
		{"2h", G, nm, ActLeft, 2},
		{"l", T, nm, ActRight, 0},
		{"l", NP, nm, ActRight, 0},
		{"gg", L, nm, ActFirst, 0},
		{"12gg", L, nm, ActFirst, 12},
		{"G", L, nm, ActLast, 0},
		{"12G", G, nm, ActLast, 12},
		{"50%", L, nm, ActPercent, 50},
		{"H", L, nm, ActScreenTop, 0},
		{"3H", L, nm, ActScreenTop, 3},
		{"M", L, nm, ActScreenMiddle, 0},
		{"L", L, nm, ActScreenBottom, 0},
		{"w", G, nm, ActWordNext, 0},
		{"b", L, nm, ActWordPrev, 0},
		{"0", G, nm, ActRowStart, 0},
		{"^", G, nm, ActRowStart, 0},
		{"$", G, nm, ActRowEnd, 0},
		{"}", Y, nm, ActParagraphNext, 0},
		{"2{", L, nm, ActParagraphPrev, 2},
		{"]]", T, nm, ActSectionNext, 0},
		{"[[", S, nm, ActSectionPrev, 0},
		{"<C-d>", L, nm, ActHalfDown, 0},
		{"4<C-u>", L, nm, ActHalfUp, 4},
		{"<C-f>", L, nm, ActPageDown, 0},
		{"<C-b>", Q, nm, ActPageUp, 0},
		{"<C-e>", L, nm, ActScrollDown, 0},
		{"<C-y>", L, nm, ActScrollUp, 0},
		{"zz", L, nm, ActCenter, 0},
		{"7zz", L, nm, ActCenter, 7},
		{"z.", L, nm, ActCenter, 0},
		{"zt", L, nm, ActToTop, 0},
		{"z<CR>", L, nm, ActToTop, 0},
		{"zb", L, nm, ActToBottom, 0},
		{"z-", L, nm, ActToBottom, 0},
		{"za", T, nm, ActFoldToggle, 0},
		{"zo", T, nm, ActFoldOpen, 0},
		{"zO", S, nm, ActFoldOpen, 0},
		{"zc", T, nm, ActFoldClose, 0},
		{"zC", T, nm, ActFoldClose, 0},
		{"zR", T, nm, ActFoldOpenAll, 0},
		{"zM", S, nm, ActFoldCloseAll, 0},
		{"zj", T, nm, ActFoldNext, 0},
		{"2zk", T, nm, ActFoldPrev, 2},
		{"<C-w>h", L, nm, ActPaneLeft, 0},
		{"<C-h>", Q, nm, ActPaneLeft, 0},
		{"<C-w>j", L, nm, ActPaneDown, 0},
		{"<C-j>", L, nm, ActPaneDown, 0},
		{"<C-w>k", L, nm, ActPaneUp, 0},
		{"<C-k>", L, nm, ActPaneUp, 0},
		{"<C-w>l", T, nm, ActPaneRight, 0},
		{"2<C-l>", T, nm, ActPaneRight, 2},
		{"<C-w>w", L, nm, ActPaneNext, 0},
		{"3<C-w>w", L, nm, ActPaneNext, 3},
		{"<C-w><C-w>", L, nm, ActPaneNext, 0},
		{"<C-w>W", L, nm, ActPanePrev, 0},
		{"<C-w>p", L, nm, ActPaneLast, 0},
		{"<C-w>t", L, nm, ActPaneTop, 0},
		{"<C-w>b", L, nm, ActPaneBottom, 0},
		{"<C-w>c", Q, nm, ActPaneClose, 0},
		{"<C-w>q", T, nm, ActPaneClose, 0},
		{"<C-w>o", L, nm, ActPaneOnly, 0},
		{"<C-w><lt>", T, nm, ActPaneNarrower, 0},
		{"5<C-w>>", T, nm, ActPaneWider, 5},
		{"<C-w>=", L, nm, ActPaneEqual, 0},
		{"<C-o>", L, nm, ActBack, 0},
		{"2<C-o>", L, nm, ActBack, 2},
		{"<BS>", T, nm, ActBack, 0},
		{"<C-i>", L, nm, ActForward, 0},
		{"<Tab>", L, nm, ActForward, 0},
		{"<C-^>", L, nm, ActAlternate, 0},
		{"<C-6>", L, nm, ActAlternate, 0},
		{"go", T, nm, ActPreview, 0},
		{"gh", Q, nm, ActHome, 0},
		{"gc", Y, nm, ActCurrent, 0},
		{"gs", L, nm, ActSettings, 0},
		{"gl", L, nm, ActLyrics, 0},
		{"gq", T, nm, ActUpNext, 0},
		{"gt", Q, nm, ActTabNext, 0},
		{"2gt", Q, nm, ActTabNext, 2},
		{"gT", CtxHistory, nm, ActTabPrev, 0},
		{"/", L, nm, ActSearchForward, 0},
		{"?", Y, nm, ActSearchBackward, 0},
		{"n", L, nm, ActMatchNext, 0},
		{"3N", L, nm, ActMatchPrev, 3},
		{"*", L, nm, ActStarForward, 0},
		{"#", Q, nm, ActStarBackward, 0},
		{"g/", L, nm, ActCatalogSearch, 0},
		{"i", T, nm, ActInsert, 0},
		{"<Space>", L, nm, ActPlayPause, 0},
		{">", L, nm, ActNextTrack, 0},
		{"3>", L, nm, ActNextTrack, 3},
		{"<lt>", T, nm, ActPrevTrack, 0},
		{"]s", L, nm, ActSeekForward, 0},
		{"2[s", L, nm, ActSeekBack, 2},
		{"]S", L, nm, ActSeekForwardLong, 0},
		{"[S", L, nm, ActSeekBackLong, 0},
		{"+", L, nm, ActVolumeUp, 0},
		{"=", L, nm, ActVolumeUp, 0},
		{"4-", L, nm, ActVolumeDown, 4},
		{"_", L, nm, ActVolumeDown, 0},
		{"<CR>", L, nm, ActOpen, 0},
		{"<CR>", Y, nm, ActOpen, 0},
		{"<CR>", NP, nm, ActOpen, 0},
		{"yos", L, nm, ActToggleShuffle, 0},
		{"[os", L, nm, ActShuffleOn, 0},
		{"]os", L, nm, ActShuffleOff, 0},
		{"yor", L, nm, ActCycleRepeat, 0},
		{"[or", L, nm, ActRepeatAll, 0},
		{"]or", L, nm, ActRepeatOff, 0},
		{"yoa", L, nm, ActToggleAutoplay, 0},
		{"[oa", L, nm, ActAutoplayOn, 0},
		{"]oa", L, nm, ActAutoplayOff, 0},
		{"yom", L, nm, ActToggleMute, 0},
		{"[om", L, nm, ActMuteOn, 0},
		{"]om", L, nm, ActMuteOff, 0},
		{"yof", Y, nm, ActToggleFollow, 0},
		{"[of", Y, nm, ActFollowOn, 0},
		{"]of", Y, nm, ActFollowOff, 0},
		{"a", L, nm, ActPlayNext, 0},
		{"3A", G, nm, ActPlayLater, 3},
		{"a", Q, nm, ActPlayNext, 0},
		{"dd", Q, nm, ActRemove, 0},
		{"3dd", Q, nm, ActRemove, 3},
		{"x", Q, nm, ActRemove, 0},
		{"dd", T, nm, ActRemove, 0},
		{"K", L, nm, ActInfo, 0},
		{"K", NP, nm, ActInfo, 0},
		{"R", L, nm, ActRefresh, 0},
		{"<C-g>", L, nm, ActFileInfo, 0},
		{"g?", L, nm, ActHelp, 0},
		{"<F1>", Q, nm, ActHelp, 0},
		{"q", L, nm, ActClose, 0},
		{"q", S, nm, ActClose, 0},
		{"<Esc>", L, nm, ActEscape, 0},
		{"ZZ", L, nm, ActSaveQuit, 0},
		{"ZQ", L, nm, ActQuitNoSave, 0},
		{"@:", L, nm, ActRepeatCmdline, 0},
		{"@@", L, nm, ActRepeatLast, 0},
		{":", L, nm, ActCmdline, 0},
		{":", CtxNone, nm, ActCmdline, 0},
		{"h", S, nm, ActValuePrev, 0},
		{"3l", S, nm, ActValueNext, 3},
		{"<CR>", S, nm, ActApply, 0},
		{"cc", S, nm, ActEdit, 0},
		{"i", S, nm, ActInsert, 0},
		{"<C-a>", S, nm, ActIncrement, 0},
		{"5<C-x>", S, nm, ActDecrement, 5},
		{"dd", S, nm, ActReset, 0},
		{"j", HP, ov, ActDown, 0},
		{"k", HP, ov, ActUp, 0},
		{"<C-d>", HP, ov, ActHalfDown, 0},
		{"<C-u>", HP, ov, ActHalfUp, 0},
		{"<C-f>", HP, ov, ActPageDown, 0},
		{"<C-b>", HP, ov, ActPageUp, 0},
		{"gg", HP, ov, ActFirst, 0},
		{"G", HP, ov, ActLast, 0},
		{"/", HP, ov, ActSearchForward, 0},
		{"?", HP, ov, ActSearchBackward, 0},
		{"n", HP, ov, ActMatchNext, 0},
		{"N", HP, ov, ActMatchPrev, 0},
		{"q", HP, ov, ActClose, 0},
		{"<Esc>", HP, ov, ActEscape, 0},
		{"g?", HP, ov, ActClose, 0},
		{"<F1>", HP, ov, ActClose, 0},
		{"y", L, cf, ActConfirmYes, 0},
		{"yy", L, nm, ActYank, 0},
		{"2Y", Q, nm, ActYank, 2},
		{"p", G, nm, ActPut, 0},
		{"P", Q, nm, ActPutBefore, 0},
		{"]e", Q, nm, ActExchangeDown, 0},
		{"[e", Q, nm, ActExchangeUp, 0},
		{".", L, nm, ActDot, 0},
		{"u", Q, nm, ActUndo, 0},
		{"ma", L, nm, ActMark, 0},
		{"mB", T, nm, ActMark, 0},
		{"'a", L, nm, ActJumpMark, 0},
		{"`a", Q, nm, ActJumpMark, 0},
		{"<C-r>", T, nm, ActRedo, 0},
		{"V", L, nm, ActVisual, 0},
		{"v", Q, nm, ActVisual, 0},
		{"gv", Q, nm, ActVisualReselect, 0},
		{"o", Q, vi, ActVisualSwap, 0},
		{"y", L, vi, ActYank, 0},
		{"Y", Q, vi, ActYank, 0},
		{"d", Q, vi, ActRemove, 0},
		{"zt", Q, vi, ActToTop, 0},
		{"yj", L, nm, ActYank, 0},
		{"yk", L, nm, ActYank, 0},
		{"ygg", L, nm, ActYank, 0},
		{"yG", L, nm, ActYank, 0},
		{"y{", L, nm, ActYank, 0},
		{"y}", L, nm, ActYank, 0},
		{"yH", L, nm, ActYank, 0},
		{"yL", L, nm, ActYank, 0},
		{"y<C-d>", L, nm, ActYank, 0},
		{"y<C-u>", L, nm, ActYank, 0},
		{"dj", Q, nm, ActRemove, 0},
		{"dk", Q, nm, ActRemove, 0},
		{"dgg", Q, nm, ActRemove, 0},
		{"dG", Q, nm, ActRemove, 0},
		{"d{", Q, nm, ActRemove, 0},
		{"d}", Q, nm, ActRemove, 0},
		{"dH", Q, nm, ActRemove, 0},
		{"dL", Q, nm, ActRemove, 0},
		{"d<C-d>", Q, nm, ActRemove, 0},
		{"d<C-u>", Q, nm, ActRemove, 0},
	}
}

func dropCount(s string) string {
	if s == "" || s[0] < '1' || s[0] > '9' {
		return s
	}
	return strings.TrimLeft(s, "0123456789")
}

func feedMode(r *Resolver, ctx Context, mode Mode, seq string) Result {
	var res Result
	for _, k := range MustSeq(seq) {
		res = r.Feed(k, ctx, mode, ^caps.Set(0), time.Unix(10, 0))
	}
	return res
}

func TestAppendixARowsResolve(t *testing.T) {
	r := NewResolver(DefaultVim(), Options{})
	for _, c := range appendixA() {
		r.Reset()
		res := feedMode(r, c.ctx, c.mode, c.seq)
		if !res.Fired() || res.Inv.Action != c.act || res.Inv.Count != c.count {
			t.Errorf("%s in ctx %d mode %d: got %+v, want action %d count %d", c.seq, c.ctx, c.mode, res, c.act, c.count)
		}
	}
}

func TestDefaultVimCoversEveryRowWithATableTest(t *testing.T) {
	covered := map[string]bool{}
	for _, c := range appendixA() {
		covered[SeqString(MustSeq(dropCount(c.seq)))+"/"+string(rune('A'+c.act.Area()))] = true
	}
	for _, b := range DefaultVim().binds {
		seq := SeqString(b.Seq)
		if b.Arg != ArgNone {
			seq += "a"
		}
		if !covered[seq+"/"+string(rune('A'+b.Action.Area()))] {
			t.Errorf("%s (action %d) has no Appendix A table case", SeqString(b.Seq), b.Action)
		}
	}
}

func TestDeferredKeysStayUnbound(t *testing.T) {
	r := NewResolver(DefaultVim(), Options{})
	for _, seq := range []string{"<C-w>+", "<C-w>-"} {
		r.Reset()
		keys := MustSeq(seq)
		first := r.Feed(keys[0], CtxQueue, ModeNormal, ^caps.Set(0), time.Time{})
		if first.Fired() {
			t.Errorf("%s fired %+v on its first key but is deferred", seq, first.Inv)
			continue
		}
		if !first.Pending {
			continue
		}
		res := first
		for _, k := range keys[1:] {
			res = r.Feed(k, CtxQueue, ModeNormal, ^caps.Set(0), time.Time{})
		}
		if res.Fired() {
			t.Errorf("%s fired %+v but is deferred", seq, res.Inv)
		}
	}
	if res := feedMode(r, CtxList, ModeNormal, "y"); !res.Pending {
		t.Fatalf("y must wait for a second key so yo{x} works: %+v", res)
	}
	r.Reset()
	if res := feedMode(r, CtxList, ModeNormal, "%"); res.Fired() {
		t.Fatalf("%% without a count fired: %+v", res)
	}
}

func TestKeymapConflictFreeDefaultVim(t *testing.T) {
	tb := DefaultVim()
	if err := tb.Validate(); err != nil {
		t.Fatal(err)
	}
	if !tb.Full() || Bootstrap().Full() {
		t.Fatal("Full must tell the vim table from the bootstrap one")
	}
	for _, lang := range []string{"en", "es"} {
		cat := i18n.Load(lang)
		for _, b := range tb.binds {
			if s := cat.T(b.Help); s == "" || strings.HasPrefix(s, "[") {
				t.Errorf("%s: %s has no help text (%q)", lang, SeqString(b.Seq), s)
			}
		}
	}
}

func TestDefaultVimKeepsTheBootstrapHints(t *testing.T) {
	boot, vim := NewHints(Bootstrap()), NewHints(DefaultVim())
	for _, b := range Bootstrap().binds {
		for c := Context(0); c < ContextCount; c++ {
			if !b.Ctx.Has(c) || c == CtxSettings || c == CtxHelp {
				continue
			}
			if got, want := vim.For(c, b.Action), boot.For(c, b.Action); got != want {
				t.Errorf("ctx %d action %d: vim hint %q, bootstrap %q", c, b.Action, got, want)
			}
		}
	}
}

func TestWhichKeyTextListsContinuations(t *testing.T) {
	r := NewResolver(DefaultVim(), Options{WhichKey: true})
	feedMode(r, CtxList, ModeNormal, "g")
	got := r.WhichKeyText(CtxList, i18n.Load("en"))
	for _, want := range []string{"g:", "g top", "h home", "q ", "/ catalog", "? help"} {
		if !strings.Contains(got, want) {
			t.Fatalf("which-key %q lacks %q", got, want)
		}
	}
	r.Reset()
	if r.WhichKeyText(CtxList, i18n.Load("en")) != "" {
		t.Fatal("which-key shown with nothing pending")
	}
	r.SetOptions(Options{})
	feedMode(r, CtxList, ModeNormal, "g")
	if r.WhichKeyText(CtxList, i18n.Load("en")) != "" {
		t.Fatal("nowhichkey still shows the line")
	}
}

func TestDefaultVimFeedDoesNotAllocate(t *testing.T) {
	r := NewResolver(DefaultVim(), Options{})
	seq := MustSeq("5jggyos<C-w>lzz")
	now := time.Unix(1, 0)
	allocs := testing.AllocsPerRun(200, func() {
		for _, k := range seq {
			r.Feed(k, CtxList, ModeNormal, ^caps.Set(0), now)
		}
	})
	if allocs != 0 {
		t.Fatalf("Feed allocates %v per run", allocs)
	}
}

func TestPendingResetsOnModeChange(t *testing.T) {
	r := NewResolver(DefaultVim(), Options{})
	feedMode(r, CtxList, ModeNormal, "3g")
	if res := feedMode(r, CtxHelp, ModeOverlay, "j"); res.Inv.Action != ActDown || res.Inv.Count != 0 {
		t.Fatalf("pending leaked into the overlay: %+v", res)
	}
}

func TestTERM08_ReplyWindowSwallowsOSCReplies(t *testing.T) {
	var f ReplyFilter
	now := time.Unix(100, 0)
	alt := func(r rune) tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}, Alt: true} }
	osc := []tea.KeyMsg{alt(']'), {Type: tea.KeyRunes, Runes: []rune("11;rgb:0000/0000/0000")}, {Type: tea.KeyCtrlG}}
	for i, m := range osc {
		if !f.Drop(m, now) {
			t.Fatalf("OSC part %d reached the keymap", i)
		}
	}
	if f.Open() || f.Drop(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("j")}, now) {
		t.Fatal("BEL did not close the reply window")
	}
	apc := []tea.KeyMsg{alt('_'), {Type: tea.KeyRunes, Runes: []rune("Gi=1;OK")}, alt('\\')}
	for i, m := range apc {
		if !f.Drop(m, now) {
			t.Fatalf("APC part %d reached the keymap", i)
		}
	}
	for _, intro := range []rune{'P', '^', 'X', '['} {
		if !f.Drop(alt(intro), now) {
			t.Fatalf("alt+%c did not open a reply window", intro)
		}
		if !f.Drop(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("q")}, now.Add(49*time.Millisecond)) {
			t.Fatal("a key inside the window was kept")
		}
		if f.Drop(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("j")}, now.Add(ReplyWindow)) {
			t.Fatal("the window outlived 50 ms")
		}
	}
	if f.Drop(alt('j'), now) {
		t.Fatal("alt+j is a vim Esc-j, not a reply")
	}
}

func TestTERM08_ReplyShapedBurstsAreNeverFed(t *testing.T) {
	var buf [16]Key
	for _, s := range []string{"?62;22c", "?2031;1$y", "11;rgb", "1;2R", "2~", "5j", "0;0;0t"} {
		if n, paste := Normalize(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}, &buf); n != 0 || paste {
			t.Errorf("%q fed %d keys (paste %v)", s, n, paste)
		}
	}
	for _, s := range []string{"jjj", "gg", "kk", "j"} {
		if n, _ := Normalize(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}, &buf); n != len(s) {
			t.Errorf("%q was dropped", s)
		}
	}
}

func FuzzResolverFeed(f *testing.F) {
	for _, s := range []string{"5jgg", "yos<C-w>l", "3<Esc>g?", "ZZ", "]]zz@:", "\x00\x7f"} {
		f.Add(s, uint8(CtxList), uint8(ModeNormal))
	}
	tb := DefaultVim()
	f.Fuzz(func(t *testing.T, s string, ctx, mode uint8) {
		r := NewResolver(tb, Options{Timeout: time.Millisecond})
		now := time.Unix(0, 0)
		for i, ch := range s {
			k := R(ch)
			if ch < 0x20 {
				k = T(tea.KeyType(ch))
			}
			res := r.Feed(k, Context(ctx), Mode(mode), caps.Set(i*2654435761), now)
			if res.Fired() && res.Inv.Count > MaxCount {
				t.Fatalf("count %d over the cap", res.Inv.Count)
			}
			if res.Fired() && (res.Pending || res.Dropped) {
				t.Fatalf("fired and pending at once: %+v", res)
			}
			if len(r.Showcmd()) > 64 {
				t.Fatalf("showcmd grew to %q", r.Showcmd())
			}
			now = now.Add(time.Duration(ch%3) * time.Millisecond)
			r.Expire(now)
		}
	})
}

func feedSeq(r *Resolver, ctx Context, mode Mode, seq string) Result {
	var res Result
	for _, k := range MustSeq(seq) {
		res = r.Feed(k, ctx, mode, ^caps.Set(0), time.Time{})
	}
	return res
}

func TestRoundTwoRegistersCountsAndMotions(t *testing.T) {
	r := NewResolver(DefaultVim(), Options{})
	for _, tc := range []struct {
		seq    string
		ctx    Context
		act    Action
		count  int
		reg    rune
		motion Action
	}{
		{"yy", CtxList, ActYank, 0, 0, ActNone},
		{`"a3yy`, CtxList, ActYank, 3, 'a', ActNone},
		{`"Ayj`, CtxQueue, ActYank, 0, 'A', ActDown},
		{"4yj", CtxHistory, ActYank, 4, 0, ActDown},
		{"yG", CtxList, ActYank, 0, 0, ActLast},
		{`"_dd`, CtxQueue, ActRemove, 0, '_', ActNone},
		{"2dk", CtxQueue, ActRemove, 2, 0, ActUp},
		{"dgg", CtxQueue, ActRemove, 0, 0, ActFirst},
		{`"+p`, CtxGrid, ActPut, 0, '+', ActNone},
		{"3P", CtxQueue, ActPutBefore, 3, 0, ActNone},
		{"2]e", CtxQueue, ActExchangeDown, 2, 0, ActNone},
		{"[e", CtxQueue, ActExchangeUp, 0, 0, ActNone},
		{"5.", CtxLyrics, ActDot, 5, 0, ActNone},
		{"V", CtxQueue, ActVisual, 0, 0, ActNone},
		{"gv", CtxList, ActVisualReselect, 0, 0, ActNone},
	} {
		r.Reset()
		res := feedSeq(r, tc.ctx, ModeNormal, tc.seq)
		inv := res.Inv
		if !res.Fired() || inv.Action != tc.act || inv.Count != tc.count || inv.Reg != tc.reg || inv.Motion.Act != tc.motion {
			t.Errorf("%s in %d: %+v", tc.seq, tc.ctx, res)
		}
		if tc.motion != ActNone && inv.Motion.N != tc.count {
			t.Errorf("%s: motion count %d, want %d", tc.seq, inv.Motion.N, tc.count)
		}
	}
	for _, seq := range []string{`"!yy`, `"\yy`, `"<Esc>yy`} {
		r.Reset()
		if res := feedSeq(r, CtxList, ModeNormal, seq); res.Fired() && res.Inv.Reg != 0 {
			t.Errorf("%s kept an invalid register: %+v", seq, res.Inv)
		}
	}
	r.Reset()
	feedSeq(r, CtxList, ModeNormal, `"a2`)
	if got := r.Showcmd(); got != `"a2` {
		t.Errorf("showcmd %q", got)
	}
	if feedSeq(r, CtxQueue, ModeNormal, "y"); r.Showcmd() != "y" {
		t.Errorf("a context change kept the pending register: %q", r.Showcmd())
	}
	r.Reset()
	if res := feedSeq(r, CtxList, ModeNormal, "dd"); res.Fired() {
		t.Errorf("dd removed outside Up Next: %+v", res.Inv)
	}
}

func TestRoundTwoVisualMode(t *testing.T) {
	r := NewResolver(DefaultVim(), Options{})
	for _, tc := range []struct {
		seq   string
		ctx   Context
		act   Action
		count int
	}{
		{"3j", CtxQueue, ActDown, 3},
		{"G", CtxList, ActLast, 0},
		{"o", CtxHistory, ActVisualSwap, 0},
		{"y", CtxList, ActYank, 0},
		{"d", CtxQueue, ActRemove, 0},
		{"x", CtxQueue, ActRemove, 0},
		{"a", CtxList, ActPlayNext, 0},
		{"A", CtxHistory, ActPlayLater, 0},
		{"<CR>", CtxQueue, ActOpen, 0},
		{"<Esc>", CtxList, ActEscape, 0},
		{"v", CtxList, ActEscape, 0},
		{"<C-c>", CtxList, ActQuit, 0},
	} {
		r.Reset()
		res := feedSeq(r, tc.ctx, ModeVisual, tc.seq)
		if !res.Fired() || res.Inv.Action != tc.act || res.Inv.Count != tc.count {
			t.Errorf("visual %s: %+v", tc.seq, res)
		}
	}
	for _, seq := range []string{"d", "<Space>", "gl", ":", "p"} {
		r.Reset()
		if res := feedSeq(r, CtxList, ModeVisual, seq); res.Fired() {
			t.Errorf("visual %s in the track list fired %+v", seq, res.Inv)
		}
	}
	r.Reset()
	if res := feedSeq(r, CtxGrid, ModeNormal, "V"); res.Fired() {
		t.Errorf("V fired in the grid: %+v", res.Inv)
	}
}

func TestMarkKeysTakeOneArgument(t *testing.T) {
	r := NewResolver(DefaultVim(), Options{WhichKey: true})
	for _, tc := range []struct {
		seq  string
		act  Action
		arg  rune
		fire bool
	}{
		{"ma", ActMark, 'a', true},
		{"mZ", ActMark, 'Z', true},
		{"m'", ActMark, 0, false},
		{"m1", ActMark, 0, false},
		{"m<Esc>", ActMark, 0, false},
		{"'b", ActJumpMark, 'b', true},
		{"''", ActJumpMark, '\'', true},
		{"``", ActJumpMark, '`', true},
		{"`Q", ActJumpMark, 'Q', true},
		{"'<CR>", ActJumpMark, 0, false},
		{"3ma", ActMark, 'a', true},
		{`"ama`, ActMark, 'a', true},
	} {
		r.Reset()
		keys := MustSeq(tc.seq)
		var res Result
		for i, k := range keys {
			res = r.Feed(k, CtxList, ModeNormal, ^caps.Set(0), time.Time{})
			if i == len(keys)-2 && tc.seq[0] != '3' && tc.seq[0] != '"' && (!res.Pending || r.Showcmd() != SeqString(keys[:1]) || r.WhichKey(CtxList) != "") {
				t.Errorf("%s: after the command key pending %v showcmd %q which-key %q", tc.seq, res.Pending, r.Showcmd(), r.WhichKey(CtxList))
			}
		}
		if res.Fired() != tc.fire || (tc.fire && (res.Inv.Action != tc.act || res.Inv.Arg != tc.arg || res.Inv.Count != 0 || res.Inv.Reg != 0)) {
			t.Errorf("%s: %+v", tc.seq, res)
		}
		if r.Pending() {
			t.Errorf("%s left the resolver pending", tc.seq)
		}
	}
}
