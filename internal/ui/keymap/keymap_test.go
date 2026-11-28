package keymap

import (
	"errors"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/stiffis/lazycider/internal/caps"
	"github.com/stiffis/lazycider/internal/i18n"
)

func feed(r *Resolver, ctx Context, seq string, now time.Time) Result {
	var res Result
	for _, k := range MustSeq(seq) {
		res = r.Feed(k, ctx, ModeNormal, ^caps.Set(0), now)
	}
	return res
}

func TestKeymapConflictFree(t *testing.T) {
	tb := Bootstrap()
	if err := tb.Validate(); err != nil {
		t.Fatal(err)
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

func TestConflictsAreRefused(t *testing.T) {
	cases := [][]Binding{
		{{Seq: MustSeq("g"), Action: ActHome, Ctx: CtxAll, Modes: ModesNormal}, {Seq: MustSeq("gg"), Action: ActFirst, Ctx: CtxAll, Modes: ModesNormal}},
		{{Seq: MustSeq("gg"), Action: ActFirst, Ctx: CtxAll, Modes: ModesNormal}, {Seq: MustSeq("g"), Action: ActHome, Ctx: CtxAll, Modes: ModesNormal}},
		{{Seq: MustSeq("j"), Action: ActDown, Ctx: CtxList.Bit(), Modes: ModesNormal}, {Seq: MustSeq("j"), Action: ActUp, Ctx: CtxList.Bit(), Modes: ModesNormal}},
		{{Seq: MustSeq("g/"), Action: ActCatalogSearch, Ctx: CtxAll, Modes: ModesNormal}, {Seq: MustSeq("g"), Action: ActHome, Ctx: CtxList.Bit(), Modes: ModesNormal}},
	}
	for i, c := range cases {
		if err := NewTable(c).Validate(); !errors.Is(err, ErrConflict) {
			t.Errorf("case %d: got %v", i, err)
		}
	}
	shadow := []Binding{
		{Seq: MustSeq("x"), Action: ActRemove, Ctx: CtxAll, Modes: ModesNormal},
		{Seq: MustSeq("x"), Action: ActReset, Ctx: CtxSettings.Bit(), Modes: ModesNormal},
	}
	tb := NewTable(shadow)
	if err := tb.Validate(); err != nil {
		t.Fatalf("a context may shadow a whole global sequence: %v", err)
	}
	r := NewResolver(tb, Options{})
	if got := feed(r, CtxSettings, "x", time.Time{}).Inv.Action; got != ActReset {
		t.Fatalf("settings x = %d", got)
	}
	if got := feed(r, CtxList, "x", time.Time{}).Inv.Action; got != ActRemove {
		t.Fatalf("list x = %d", got)
	}
}

func TestResolverCountsSequencesAndDrops(t *testing.T) {
	r := NewResolver(Bootstrap(), Options{WhichKey: true})
	now := time.Unix(100, 0)
	if res := feed(r, CtxList, "j", now); res.Inv.Action != ActDown || res.Inv.Count != 0 || res.Inv.N() != 1 {
		t.Fatalf("j = %+v", res)
	}
	if res := feed(r, CtxList, "12j", now); res.Inv.Action != ActDown || res.Inv.Count != 12 {
		t.Fatalf("12j = %+v", res)
	}
	if res := feed(r, CtxList, "99999k", now); res.Inv.Count != MaxCount {
		t.Fatalf("count not clamped: %+v", res)
	}
	if res := feed(r, CtxList, "g", now); !res.Pending || r.Showcmd() != "g" || !strings.HasPrefix(r.WhichKey(CtxList), "g: ") {
		t.Fatalf("g pending = %+v showcmd %q which %q", res, r.Showcmd(), r.WhichKey(CtxList))
	}
	if res := feed(r, CtxList, "g", now); res.Inv.Action != ActFirst {
		t.Fatalf("gg = %+v", res)
	}
	if res := feed(r, CtxList, "gxg", now); !res.Pending || res.Inv.Action != ActNone || r.Showcmd() != "g" {
		t.Fatalf("g x g must not be gg: %+v", res)
	}
	r.Reset()
	if res := feed(r, CtxList, "3<Esc>", now); !res.Dropped || r.Pending() {
		t.Fatalf("Esc must cancel the count: %+v", res)
	}
	if res := feed(r, CtxList, "<Esc>", now); res.Inv.Action != ActEscape {
		t.Fatalf("Esc = %+v", res)
	}
	if res := feed(r, CtxList, "<C-w>l", now); res.Inv.Action != ActPaneRight {
		t.Fatalf("<C-w>l = %+v", res)
	}
	if res := feed(r, CtxNone, "j", now); !res.Dropped {
		t.Fatalf("j outside a list = %+v", res)
	}
}

func TestResolverTimeoutDropsAndNeverFires(t *testing.T) {
	r := NewResolver(Bootstrap(), Options{Timeout: 500 * time.Millisecond})
	now := time.Unix(100, 0)
	feed(r, CtxList, "g", now)
	if d, ok := r.Deadline(); !ok || !d.Equal(now.Add(500*time.Millisecond)) {
		t.Fatalf("deadline %v %v", d, ok)
	}
	if r.Expire(now.Add(499 * time.Millisecond)) {
		t.Fatal("expired early")
	}
	if !r.Expire(now.Add(500*time.Millisecond)) || r.Pending() {
		t.Fatal("did not expire")
	}
	feed(r, CtxList, "5", now)
	if _, ok := r.Deadline(); ok {
		t.Fatal("a count alone must not time out")
	}
	r.SetOptions(Options{NoTimeout: true})
	r.Reset()
	feed(r, CtxList, "g", now)
	if _, ok := r.Deadline(); ok {
		t.Fatal("notimeout armed a deadline")
	}
}

func TestResolverResetsOnContextChange(t *testing.T) {
	r := NewResolver(Bootstrap(), Options{})
	feed(r, CtxList, "4g", time.Time{})
	if res := feed(r, CtxGrid, "j", time.Time{}); res.Inv.Count != 0 || res.Inv.Action != ActDown {
		t.Fatalf("pending state leaked across contexts: %+v", res)
	}
}

func TestResolverReportsMissingCapabilities(t *testing.T) {
	tb := NewTable([]Binding{{Seq: MustSeq("]s"), Action: ActSeekForward, Ctx: CtxAll, Modes: ModesNormal, Cap: caps.Seek}})
	r := NewResolver(tb, Options{})
	r.Feed(R(']'), CtxList, ModeNormal, caps.Volume, time.Time{})
	if res := r.Feed(R('s'), CtxList, ModeNormal, caps.Volume, time.Time{}); !res.Unsupported || res.Fired() {
		t.Fatalf("got %+v", res)
	}
	if got := Bindings(tb, CtxList, caps.Volume); len(got) != 0 {
		t.Fatalf("unsupported binding listed: %v", got)
	}
}

func TestResolverFeedDoesNotAllocate(t *testing.T) {
	r := NewResolver(Bootstrap(), Options{})
	j, g := R('j'), R('g')
	now := time.Unix(1, 0)
	allocs := testing.AllocsPerRun(200, func() {
		r.Feed(j, CtxList, ModeNormal, 0, now)
		r.Feed(g, CtxList, ModeNormal, 0, now)
		r.Feed(g, CtxList, ModeNormal, 0, now)
	})
	if allocs != 0 {
		t.Fatalf("Feed allocates %v per run", allocs)
	}
}

func TestNotationRoundTrips(t *testing.T) {
	for _, s := range []string{"gg", "<C-w>l", "<CR>", "<Esc>", "<Space>", "<lt>", "]s", "<C-^>", "<BS>", "<Tab>", "<F1>", "g/", "@:"} {
		seq, err := ParseSeq(s)
		if err != nil || SeqString(seq) != s {
			t.Errorf("%q: %q %v", s, SeqString(seq), err)
		}
	}
	for _, s := range []string{"", "<Nope>", "a\x01"} {
		if _, err := ParseSeq(s); err == nil {
			t.Errorf("%q parsed", s)
		}
	}
}

func TestNormalizeBurstsArrowsAndPaste(t *testing.T) {
	var buf [16]Key
	if n, p := Normalize(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("jjj")}, &buf); n != 3 || p || buf[2] != R('j') {
		t.Fatalf("burst: %d %v", n, p)
	}
	if n, p := Normalize(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(strings.Repeat("j", 17))}, &buf); n != 0 || !p {
		t.Fatalf("long burst must count as a paste: %d %v", n, p)
	}
	if n, p := Normalize(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("ggdG"), Paste: true}, &buf); n != 0 || !p {
		t.Fatalf("paste: %d %v", n, p)
	}
	if n, _ := Normalize(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("j"), Alt: true}, &buf); n != 2 || buf[0] != T(tea.KeyEsc) || buf[1] != R('j') {
		t.Fatalf("alt+j: %d %v", n, buf[:2])
	}
	if n, _ := Normalize(tea.KeyMsg{Type: tea.KeyHome}, &buf); n != 2 || buf[0] != R('g') || buf[1] != R('g') {
		t.Fatalf("home: %d", n)
	}
	if n, _ := Normalize(tea.KeyMsg{Type: tea.KeyDown}, &buf); n != 1 || buf[0] != R('j') {
		t.Fatalf("down: %d", n)
	}
}

func TestHintsComeFromTheTable(t *testing.T) {
	h := NewHints(Bootstrap())
	if got := h.For(CtxList, ActFirst); got != "gg" {
		t.Fatalf("hint %q", got)
	}
	if got := h.For(CtxList, ActPaneRight); got != "<C-w>l" {
		t.Fatalf("hint %q", got)
	}
	if got := h.For(CtxNone, ActDown); got != "" {
		t.Fatalf("hint outside the context %q", got)
	}
}
