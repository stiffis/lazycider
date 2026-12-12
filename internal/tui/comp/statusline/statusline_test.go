package statusline

import (
	"errors"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"

	"github.com/stiffis/lazycider/internal/clock"
	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/i18n"
	"github.com/stiffis/lazycider/internal/tui/comp"
	"github.com/stiffis/lazycider/internal/tui/comp/comptest"
	"github.com/stiffis/lazycider/internal/ui/keymap"
	"github.com/stiffis/lazycider/internal/ui/lineinput"
)

func notice(sev event.Severity, args ...string) event.Notice {
	return event.Notice{Source: "test", Severity: sev, Key: i18n.ChromeControlFailed, Args: args}
}

func TestStatuslineComptest(t *testing.T) {
	comptest.Run(t, comptest.Spec{
		New: func(env *comp.Env) comp.Component { return New(env) },
		Events: []event.Event{
			notice(event.SevError, "play"),
			notice(event.SevInfo, "next"),
			event.Notice{Severity: event.SevBug},
			event.ConnectionChanged{Health: event.Health{Connected: true, EverConnected: true}, Backend: "Cider"},
			event.ConnectionChanged{Health: event.Health{Failures: 3, EverConnected: true, RetryAt: time.Unix(1_700_000_008, 0)}, Backend: "Cider"},
			event.ConnectionChanged{Backend: "Cider"},
			event.ModeChanged{Mode: uint8(keymap.ModeInsert)},
			event.ModeChanged{Mode: uint8(keymap.ModeNormal)},
			event.KeysPending{Text: "3\"ad"},
			event.KeysPending{},
			event.StateSaved{Err: errors.New("disk full")},
			event.ControlFailed{Action: "seek"},
		},
		Hostile: func(s string) []event.Event {
			return []event.Event{notice(event.SevError, s), event.ConnectionChanged{Backend: s, Health: event.Health{Connected: true}}, event.KeysPending{Text: s}}
		},
		Steps: 300,
		Seed:  11,
	})
}

func TestRES05_HugeErrorViewIsCheap(t *testing.T) {
	env := comptest.Env()
	m := New(env)
	huge := strings.Repeat("\x1b[31mé", 1<<20) + strings.Repeat("x", 4<<20)
	m.Handle(env, event.Notice{Source: huge, Severity: event.SevError, Key: i18n.ChromeControlFailed, Args: []string{huge, huge, huge, huge, huge, huge}})
	msgs := m.Messages()
	if len(msgs) != 1 {
		t.Fatalf("%d messages stored", len(msgs))
	}
	msg := msgs[0]
	if n := utf8.RuneCountInString(msg.Text); n > MaxRunes {
		t.Fatalf("stored text is %d runes", n)
	}
	if len(msg.Args) > maxArgs || utf8.RuneCountInString(msg.Source) > MaxRunes {
		t.Fatalf("stored args or source not capped: %d args", len(msg.Args))
	}
	for _, a := range msg.Args {
		if utf8.RuneCountInString(a) > MaxRunes || strings.ContainsRune(a, 0x1b) {
			t.Fatalf("stored arg not capped or not clean: %d runes", utf8.RuneCountInString(a))
		}
	}
	box := comp.Box{W: 200, H: 1}
	start := time.Now()
	for i := 0; i < 100; i++ {
		m.rev++
		m.View(env, box)
	}
	if d := time.Since(start) / 100; d > time.Millisecond {
		t.Fatalf("View with a huge notice takes %v", d)
	}
	if err := comptest.Check(env, m, box); err != nil {
		t.Fatal(err)
	}
}

func TestStatuslineMessagesExpire(t *testing.T) {
	env := comptest.Env()
	fc := env.Clock.(*clock.Fake)
	m := New(env)
	m.Handle(env, notice(event.SevInfo, "next"))
	m.Handle(env, notice(event.SevError, "play"))
	at, ok := m.Deadline()
	if !ok || at != fc.Now().Add(infoTTL) {
		t.Fatalf("deadline %v, want the info expiry", at)
	}
	if got := ansi.Strip(m.View(env, comp.Box{W: 60, H: 1})[0]); !strings.HasPrefix(got, " play failed") {
		t.Fatalf("newest message first: %q", got)
	}
	m.Tick(env, fc.Now().Add(infoTTL))
	if len(m.Messages()) != 1 {
		t.Fatal("the info message did not expire")
	}
	m.Tick(env, fc.Now().Add(errorTTL))
	if len(m.Messages()) != 0 || m.Active() {
		t.Fatal("the error message did not expire")
	}
	if _, ok := m.Deadline(); ok {
		t.Fatal("an empty status line keeps a deadline")
	}
}

func TestStatuslineConnectionChip(t *testing.T) {
	env := comptest.Env()
	fc := env.Clock.(*clock.Fake)
	m := New(env)
	w := comp.Box{W: 80, H: 1}
	m.Handle(env, event.ConnectionChanged{Backend: "Cider"})
	if got := ansi.Strip(m.View(env, w)[0]); !strings.HasSuffix(got, "◌ connecting  ") {
		t.Fatalf("connecting chip: %q", got)
	}
	m.Handle(env, event.ConnectionChanged{Backend: "Cider", Health: event.Health{EverConnected: true, RetryAt: fc.Now().Add(8 * time.Second)}})
	if got := ansi.Strip(m.View(env, w)[0]); !strings.HasSuffix(got, "○ offline · retry 8 s  ") {
		t.Fatalf("offline chip: %q", got)
	}
	at, _ := m.Deadline()
	m.Tick(env, at)
	if got := ansi.Strip(m.View(env, w)[0]); !strings.Contains(got, "retry 7 s") {
		t.Fatalf("retry countdown: %q", got)
	}
	m.Handle(env, event.ConnectionChanged{Backend: "Cider", Health: event.Health{Connected: true}})
	if got := ansi.Strip(m.View(env, w)[0]); !strings.HasSuffix(got, "● Cider  ") {
		t.Fatalf("connected chip: %q", got)
	}
}

func TestStatuslinePromptAndModes(t *testing.T) {
	env := comptest.Env()
	m := New(env)
	in := lineinput.New()
	in.Reset("set background=", lineinput.Options{})
	m.SetInput(Input{Prompt: Prompt{Active: true, Prefix: ":", Line: in, Rev: in.Rev()}, Showcmd: "2g"})
	got := ansi.Strip(m.View(env, comp.Box{W: 60, H: 1})[0])
	if !strings.HasPrefix(got, " :set background=  ") || !strings.Contains(got, "2g") {
		t.Fatalf("prompt row: %q", got)
	}
	m.SetInput(Input{Mode: keymap.ModeInsert})
	if got := ansi.Strip(m.View(env, comp.Box{W: 60, H: 1})[0]); !strings.HasPrefix(got, " -- INSERT --") {
		t.Fatalf("insert mode: %q", got)
	}
	rev := m.Rev()
	m.SetInput(Input{Mode: keymap.ModeInsert})
	if m.Rev() != rev {
		t.Fatal("an unchanged input bumped the rev")
	}
}

func TestCountedNoticesUsePluralForms(t *testing.T) {
	cat := i18n.Load("en")
	now := time.Unix(0, 0)
	for _, tc := range []struct {
		key  i18n.Key
		n    string
		want string
	}{
		{i18n.InputMsgConfirmRemove, "60", "Remove 60 items from Up Next? (y/N)"},
		{i18n.InputMsgConfirmRemove, "1", "Remove 1 item from Up Next? (y/N)"},
		{i18n.InputMsgYanked, "2", "2 items yanked"},
		{i18n.InputMsgLegacyHint, "r", "r moved · use {2}"},
	} {
		if got := Store(cat, event.Notice{Key: tc.key, Args: []string{tc.n}}, now).Text; got != tc.want {
			t.Errorf("%q, want %q", got, tc.want)
		}
	}
}
