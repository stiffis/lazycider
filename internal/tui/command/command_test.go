package command

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stiffis/lazycider/internal/config"
	"github.com/stiffis/lazycider/internal/i18n"
	"github.com/stiffis/lazycider/internal/intent"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/ui/keymap"
)

func exec(t *testing.T, line string, env Env) Result {
	t.Helper()
	return New().Exec(line, env)
}

func TestQuitFormsSaveUnlessBanged(t *testing.T) {
	for _, line := range []string{"q", "quit", "qa", "qall", "wq", "wqa", "x", "xit", "xa", "exi", "exit", ":q"} {
		r := exec(t, line, Env{})
		if len(r.Intents) != 1 || r.Intents[0] != (intent.Quit{Save: true}) {
			t.Errorf(":%s -> %+v, want a saving quit", line, r)
		}
	}
	for _, line := range []string{"q!", "qa!", "quit!"} {
		r := exec(t, line, Env{})
		if len(r.Intents) != 1 || r.Intents[0] != (intent.Quit{Force: true}) {
			t.Errorf(":%s -> %+v, want a quit without saving", line, r)
		}
	}
}

func TestUnknownCommandsReportE492(t *testing.T) {
	for _, line := range []string{"foo", "s", "nosuch arg", "qq"} {
		r := exec(t, line, Env{})
		if !r.Failed() || r.Msg != i18n.CoreUnknownCommand {
			t.Errorf(":%s -> %+v, want E492", line, r)
		}
	}
	if r := exec(t, "nosuch arg", Env{}); len(r.Args) != 1 || r.Args[0] != "nosuch" {
		t.Errorf("E492 names the command only: %+v", r.Args)
	}
}

func TestShellAndFileCommandsAreRefused(t *testing.T) {
	for _, line := range []string{"!ls", "! rm x", "so x", "source ~/.vimrc", "r /etc/passwd", "read", "w /tmp/x", "write file", "set !x"} {
		r := exec(t, line, Env{})
		if !r.Failed() {
			t.Errorf(":%s was accepted: %+v", line, r)
			continue
		}
		if r.Msg != i18n.InputMsgRefused && r.Msg != i18n.InputMsgUnknownOption {
			t.Errorf(":%s -> %v, want the refusal", line, r.Msg)
		}
	}
	for _, line := range []string{"e /etc/passwd", "e ../x", "edit ~/music"} {
		if r := exec(t, line, Env{}); !r.Failed() || r.Msg != i18n.InputMsgNoSuchPage {
			t.Errorf(":%s must never name a path: %+v", line, r)
		}
	}
}

func TestEditRefreshesOrOpensAPage(t *testing.T) {
	if r := exec(t, "e", Env{}); !slices.Equal(r.Actions, []keymap.Action{keymap.ActRefresh}) {
		t.Fatalf(":e -> %+v", r)
	}
	if r := exec(t, "e!", Env{}); len(r.Intents) != 2 {
		t.Fatalf(":e! -> %+v", r)
	}
	r := exec(t, "e albums", Env{})
	if len(r.Intents) != 1 || r.Intents[0] != (intent.Open{Route: intent.Route{Page: intent.PageAlbums}}) {
		t.Fatalf(":e albums -> %+v", r)
	}
}

func TestNumberGoesToItemAndIsClamped(t *testing.T) {
	if r := exec(t, "12", Env{}); r.Kind != KindGoto || r.N != 12 {
		t.Fatalf(":12 -> %+v", r)
	}
	if r := exec(t, "99999999", Env{}); r.Kind != KindGoto || r.N != keymap.MaxCount {
		t.Fatalf("count not clamped: %+v", r)
	}
}

func TestSeekParsesSecondsAndMinutes(t *testing.T) {
	cases := map[string]intent.Transport{
		"seek 90":    {Op: intent.OpSeek, Pos: 90 * time.Second},
		"seek 1:30":  {Op: intent.OpSeek, Pos: 90 * time.Second},
		"seek +10":   {Op: intent.OpSeekBy, Pos: 10 * time.Second},
		"seek -0:05": {Op: intent.OpSeekBy, Pos: -5 * time.Second},
	}
	for line, want := range cases {
		r := exec(t, line, Env{})
		if len(r.Intents) != 1 || r.Intents[0] != want {
			t.Errorf(":%s -> %+v, want %+v", line, r.Intents, want)
		}
	}
	for _, line := range []string{"seek 1:5", "seek x", "seek -", "seek 1:60"} {
		if r := exec(t, line, Env{}); !r.Failed() || r.Msg != i18n.InputMsgInvalidArgument {
			t.Errorf(":%s -> %+v", line, r)
		}
	}
	if r := exec(t, "seek", Env{}); r.Msg != i18n.InputMsgArgumentRequired {
		t.Errorf(":seek -> %+v", r)
	}
}

func patch(r Result) (config.Patch, bool) {
	if len(r.Intents) != 1 {
		return config.Patch{}, false
	}
	sc, ok := r.Intents[0].(intent.SetConfig)
	return sc.Patch, ok
}

func TestSetChangesConfigOptions(t *testing.T) {
	cases := map[string]config.Patch{
		"set bg=dark":                    {Path: config.PathThemeMode, Value: "dark"},
		"se background=light":            {Path: config.PathThemeMode, Value: "light"},
		"set colorscheme=term":           {Path: config.PathThemeFamily, Value: "terminal"},
		"colo gruvbox":                   {Path: config.PathThemeFamily, Value: "gruvbox"},
		"set tm=300":                     {Path: config.PathKeysTimeoutLen, Value: "300"},
		"set timeoutlen+=100":            {Path: config.PathKeysTimeoutLen, Value: "1100"},
		"set nowhichkey":                 {Path: config.PathKeysWhichKey, Value: "false"},
		"set invws":                      {Path: config.PathKeysWrapScan, Value: "false"},
		"set hls!":                       {Path: config.PathKeysHLSearch, Value: "false"},
		"set sbw=auto":                   {Path: config.PathLayoutSidebarWidth, Value: "auto"},
		"set sbw&":                       {Path: config.PathLayoutSidebarWidth, Reset: true},
		"set lp-=lyricsovh":              {Path: config.PathLyricsProviders, Value: "backend,lrclib"},
		"lan es":                         {Path: config.PathLanguage, Value: "es"},
		"set api=http://127.0.0.1:10767": {Path: config.PathCiderAPIBase, Value: "http://127.0.0.1:10767"},
	}
	for line, want := range cases {
		got, ok := patch(exec(t, line, Env{Config: config.Defaults()}))
		if !ok || got != want {
			t.Errorf(":%s -> %+v, want %+v", line, got, want)
		}
	}
	for _, line := range []string{"set tm=10", "set bg=blue", "set sbw=5", "set api=file:///etc", "set api=http://u:p@h", "set sf=xyz", "lan fr", "set lp=a,b,c,d,e,f,g,h,i"} {
		if r := exec(t, line, Env{Config: config.Defaults()}); !r.Failed() {
			t.Errorf(":%s was accepted: %+v", line, r)
		}
	}
	if r := exec(t, "set nosuch", Env{}); r.Msg != i18n.InputMsgUnknownOption {
		t.Errorf("unknown option: %+v", r)
	}
}

func TestSetQueryShowsTheCurrentValue(t *testing.T) {
	r := exec(t, "set tm?", Env{Config: config.Defaults()})
	if r.Failed() || r.Msg != i18n.InputMsgOptionValue || len(r.Args) != 2 || r.Args[0] != "timeoutlen" {
		t.Fatalf(":set tm? -> %+v", r)
	}
	if r := exec(t, "set bg", Env{Config: config.Defaults()}); r.Msg != i18n.InputMsgOptionValue || len(r.Intents) != 0 {
		t.Fatalf(":set bg must show, not change: %+v", r)
	}
}

func TestEnvironmentOverridesAreReadOnly(t *testing.T) {
	eff := config.Defaults()
	eff.Origin = map[config.Path]config.Source{config.PathThemeMode: config.SourceEnv}
	eff.EnvName = map[config.Path]string{config.PathThemeMode: "LAZYCIDER_THEME"}
	r := exec(t, "set bg=dark", Env{Config: eff})
	if !r.Failed() || r.Msg != i18n.InputMsgOptionEnv || len(r.Args) != 1 || r.Args[0] != "LAZYCIDER_THEME" {
		t.Fatalf("env override was writable: %+v", r)
	}
	if r := exec(t, "set bg?", Env{Config: eff}); r.Failed() {
		t.Fatalf("an env override can still be shown: %+v", r)
	}
}

func TestTokenNeverTravelsThroughTheCommandLine(t *testing.T) {
	if r := exec(t, "set token=SENTINEL-abc", Env{}); !r.Failed() || r.Msg != i18n.InputMsgTokenRefused || len(r.Intents) != 0 {
		t.Fatalf("token set accepted: %+v", r)
	}
	r := exec(t, "set token?", Env{})
	if r.Msg != i18n.InputMsgTokenHidden || len(r.Args) != 0 {
		t.Fatalf("token query: %+v", r)
	}
	s := New()
	for _, line := range []string{"set token=SENTINEL-x", "se token=y", "set notoken", "set bg=dark token=z", "set api=http://u:SENTINEL@h", "set backend.cider.apiBase=http://u:p@h"} {
		if s.Keep(line) {
			t.Errorf("history keeps %q", line)
		}
	}
	for _, line := range []string{"q", "set bg=dark", "set api=http://127.0.0.1:10767", "seek 1:00"} {
		if !s.Keep(line) {
			t.Errorf("history drops %q", line)
		}
	}
}

func TestPlaybackOptionsMapToToggles(t *testing.T) {
	env := Env{Status: music.Status{Shuffle: false, Autoplay: true, Volume: 40}}
	if r := exec(t, "set shuffle", env); !slices.Equal(r.Actions, []keymap.Action{keymap.ActToggleShuffle}) {
		t.Fatalf(":set shuffle -> %+v", r)
	}
	if r := exec(t, "set noshuffle", env); len(r.Actions) != 0 || r.Failed() {
		t.Fatalf(":set noshuffle when off must do nothing: %+v", r)
	}
	if r := exec(t, "set autoplay!", env); !slices.Equal(r.Actions, []keymap.Action{keymap.ActToggleAutoplay}) {
		t.Fatalf(":set autoplay! -> %+v", r)
	}
	if r := exec(t, "set repeat=one", env); !r.Local.RepeatSet || r.Local.Repeat != music.RepeatOne {
		t.Fatalf(":set repeat=one -> %+v", r)
	}
	if r := exec(t, "set volume=70", env); len(r.Intents) != 1 || r.Intents[0] != (intent.Transport{Op: intent.OpSetVolume, Value: 70}) {
		t.Fatalf(":set volume=70 -> %+v", r)
	}
	if r := exec(t, "set volume=101", env); !r.Failed() {
		t.Fatalf("volume above 100 accepted: %+v", r)
	}
	if r := exec(t, "set nomute notimeout follow", env); !r.Local.MuteSet || r.Local.Mute || !r.Local.TimeoutSet || r.Local.Timeout || !r.Local.FollowSet || !r.Local.Follow {
		t.Fatalf("local options: %+v", r.Local)
	}
}

func TestPanelAndPageCommands(t *testing.T) {
	cases := map[string]Kind{"set": KindSettings, "options": KindSettings, "opt": KindSettings, "h": KindHelp, "help options": KindHelp, "noh": KindNoHighlight, "redr": KindRedraw, "ju": KindJumps, "sea": KindCatalogPrompt, "pin": KindPin, "unpin": KindUnpin, "w": KindWrite}
	for line, want := range cases {
		if r := exec(t, line, Env{}); r.Kind != want {
			t.Errorf(":%s -> kind %d, want %d", line, r.Kind, want)
		}
	}
	if r := exec(t, "h nosuch", Env{}); r.Msg != i18n.InputMsgNoHelp {
		t.Errorf(":h nosuch -> %+v", r)
	}
	if r := exec(t, "lyrics", Env{}); !slices.Equal(r.Actions, []keymap.Action{keymap.ActLyrics}) {
		t.Errorf(":lyrics -> %+v", r)
	}
	if r := exec(t, "queue clear", Env{}); len(r.Intents) != 1 || r.Intents[0] != (intent.QueueEdit{Op: intent.OpQueueClear}) {
		t.Errorf(":queue clear -> %+v", r)
	}
	if r := exec(t, "sea tokyo night", Env{}); len(r.Intents) != 1 || r.Intents[0] != (intent.Search{Text: "tokyo night"}) {
		t.Errorf(":search -> %+v", r)
	}
}

func TestCommandLineIsSanitizedAndCapped(t *testing.T) {
	r := exec(t, "sea \x1b]52;c;eA==\x07tok‮yo "+strings.Repeat("z", 400), Env{})
	s, ok := r.Intents[0].(intent.Search)
	if !ok {
		t.Fatalf("got %+v", r)
	}
	if strings.ContainsAny(s.Text, "\x1b\x07‮") || len([]rune(s.Text)) > MaxLine {
		t.Fatalf("unsafe query %q", s.Text)
	}
}

func TestCompletionCoversCommandsOptionsAndValues(t *testing.T) {
	s := New()
	cases := map[string][]string{
		"co":              {"colorscheme"},
		"set backg":       {"set background"},
		"set background=": {"set background=dark", "set background=light", "set background=system"},
		"se bg=d":         {"se bg=dark"},
		"set ws i":        {"set ws ignorecase", "set ws incsearch"},
		"colo e":          {"colo everforest"},
		"h o":             {"h options"},
		"e al":            {"e albums"},
		"queue c":         {"queue clear"},
	}
	for line, want := range cases {
		if got := s.Complete(line); !slices.Equal(got, want) {
			t.Errorf("Complete(%q) = %q, want %q", line, got, want)
		}
	}
	for _, c := range s.Complete("set ") {
		if strings.Contains(c, "token") {
			t.Fatalf("completion offers the token: %q", c)
		}
	}
	if got := s.Complete("so"); slices.Contains(got, "source") {
		t.Fatalf("refused commands are completed: %q", got)
	}
}

func TestEveryListedCommandHasHelpInBothCatalogs(t *testing.T) {
	en, es := i18n.Load("en"), i18n.Load("es")
	for _, c := range New().Commands() {
		for _, cat := range []*i18n.Catalog{en, es} {
			if txt := cat.T(c.Help); txt == "" || strings.HasPrefix(txt, "[") {
				t.Errorf(":%s has no %s help text", c.Name, cat.Lang())
			}
		}
	}
}

func FuzzExec(f *testing.F) {
	for _, s := range []string{"q", "set bg=dark", "seek -1:00", "e home", "set lp^=x", "12", "!x", "set token=x", "sea \x1b[31m"} {
		f.Add(s)
	}
	s := New()
	f.Fuzz(func(t *testing.T, line string) {
		r := s.Exec(line, Env{Config: config.Defaults()})
		for _, a := range r.Args {
			if len([]rune(a)) > MaxLine {
				t.Fatalf("argument longer than the line cap: %d", len([]rune(a)))
			}
		}
		if r.N < 0 || r.N > keymap.MaxCount {
			t.Fatalf("goto out of range: %d", r.N)
		}
		_ = s.Complete(line)
		_ = s.Keep(line)
	})
}
