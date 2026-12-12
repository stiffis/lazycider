package command

import (
	"strconv"
	"strings"
	"time"

	"github.com/stiffis/lazycider/internal/config"
	"github.com/stiffis/lazycider/internal/i18n"
	"github.com/stiffis/lazycider/internal/intent"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/text"
	"github.com/stiffis/lazycider/internal/ui/keymap"
)

const MaxLine = 256

type Kind uint8

const (
	KindNone Kind = iota
	KindRun
	KindSettings
	KindHelp
	KindNoHighlight
	KindRedraw
	KindGoto
	KindJumps
	KindCatalogPrompt
	KindPin
	KindUnpin
	KindWrite
	KindMarks
	KindDelMarks
	KindRegisters
	KindError
)

type Local struct {
	Timeout    bool
	TimeoutSet bool
	Mute       bool
	MuteSet    bool
	Follow     bool
	FollowSet  bool
	Repeat     music.RepeatMode
	RepeatSet  bool
}

type Result struct {
	Kind    Kind
	Intents []intent.Intent
	Actions []keymap.Action
	Local   Local
	N       int
	Topic   string
	Msg     i18n.Key
	Args    []string
}

func (r Result) Failed() bool { return r.Kind == KindError }

type Env struct {
	Config  *config.Effective
	Status  music.Status
	Muted   bool
	Follow  bool
	Timeout bool
}

type call struct {
	set  *Set
	name string
	bang bool
	arg  string
	env  Env
}

type spec struct {
	name string
	min  int
	help i18n.Key
	run  func(c call) Result
}

func fail(k i18n.Key, args ...string) Result { return Result{Kind: KindError, Msg: k, Args: args} }

func run(in ...intent.Intent) Result { return Result{Kind: KindRun, Intents: in} }

func act(a ...keymap.Action) Result { return Result{Kind: KindRun, Actions: a} }

func quitSave(c call) Result { return run(intent.Quit{Save: true}) }

func quit(c call) Result {
	if c.bang {
		return run(intent.Quit{Force: true})
	}
	return run(intent.Quit{Save: true})
}

func refused(c call) Result { return fail(i18n.InputMsgRefused) }

func write(c call) Result {
	if c.arg != "" {
		return fail(i18n.InputMsgRefused)
	}
	return Result{Kind: KindWrite}
}

func edit(c call) Result {
	if c.arg == "" {
		if c.bang {
			return run(intent.RefreshLyrics{}, intent.Refresh{})
		}
		return act(keymap.ActRefresh)
	}
	id, ok := pageByName(c.arg)
	if !ok {
		return fail(i18n.InputMsgNoSuchPage, c.arg)
	}
	return run(intent.Open{Route: intent.Route{Page: id}})
}

func search(c call) Result {
	if c.arg == "" {
		return Result{Kind: KindCatalogPrompt}
	}
	return run(intent.Search{Text: c.arg})
}

func set(c call) Result {
	if c.arg == "" || c.arg == "all" || c.arg == "all?" {
		return Result{Kind: KindSettings}
	}
	return c.set.setArgs(c.arg, c.env)
}

func options(c call) Result { return Result{Kind: KindSettings} }

func colorscheme(c call) Result {
	if c.arg == "" {
		return c.set.setArgs("colorscheme?", c.env)
	}
	return c.set.setArgs("colorscheme="+c.arg, c.env)
}

func language(c call) Result {
	if c.arg == "" {
		return c.set.setArgs("language?", c.env)
	}
	if c.arg != "en" && c.arg != "es" {
		return fail(i18n.InputMsgInvalidArgument, c.arg)
	}
	return c.set.setArgs("language="+c.arg, c.env)
}

func help(c call) Result {
	topic := c.arg
	if topic == "" {
		topic = TopicKeys
	}
	if !knownTopic(topic) {
		return fail(i18n.InputMsgNoHelp, topic)
	}
	return Result{Kind: KindHelp, Topic: topic}
}

func noh(c call) Result { return Result{Kind: KindNoHighlight} }

func lyrics(c call) Result { return act(keymap.ActLyrics) }

func queue(c call) Result {
	switch c.arg {
	case "":
		return act(keymap.ActUpNext)
	case "clear":
		return run(intent.QueueEdit{Op: intent.OpQueueClear})
	}
	return fail(i18n.InputMsgInvalidArgument, c.arg)
}

func seek(c call) Result {
	if c.arg == "" {
		return fail(i18n.InputMsgArgumentRequired)
	}
	t, ok := parseSeek(c.arg)
	if !ok {
		return fail(i18n.InputMsgInvalidArgument, c.arg)
	}
	return run(t)
}

func pin(c call) Result   { return Result{Kind: KindPin} }
func unpin(c call) Result { return Result{Kind: KindUnpin} }
func jumps(c call) Result { return Result{Kind: KindJumps} }

func marks(c call) Result { return Result{Kind: KindMarks, Topic: c.arg} }

func registers(c call) Result { return Result{Kind: KindRegisters, Topic: c.arg} }

func delmarks(c call) Result {
	if c.bang == (c.arg != "") {
		return fail(i18n.InputMsgInvalidArgument, c.arg)
	}
	if c.bang {
		return Result{Kind: KindDelMarks}
	}
	for _, r := range c.arg {
		if r != ' ' && r != '\'' && (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') {
			return fail(i18n.InputMsgInvalidArgument, c.arg)
		}
	}
	return Result{Kind: KindDelMarks, Topic: c.arg}
}

func redraw(c call) Result { return Result{Kind: KindRedraw} }

func registry() []spec {
	return []spec{
		{"quit", 1, i18n.InputCmdQuit, quit},
		{"qall", 2, i18n.InputCmdQuit, quit},
		{"wq", 2, i18n.InputCmdQuit, quitSave},
		{"wqall", 3, i18n.InputCmdQuit, quitSave},
		{"xit", 1, i18n.InputCmdQuit, quitSave},
		{"xall", 2, i18n.InputCmdQuit, quitSave},
		{"exit", 3, i18n.InputCmdQuit, quitSave},
		{"write", 1, i18n.InputCmdWrite, write},
		{"edit", 1, i18n.InputCmdEdit, edit},
		{"search", 3, i18n.InputCmdSearch, search},
		{"set", 2, i18n.InputCmdSet, set},
		{"options", 3, i18n.InputCmdOptions, options},
		{"colorscheme", 4, i18n.InputCmdColorscheme, colorscheme},
		{"language", 3, i18n.InputCmdLanguage, language},
		{"help", 1, i18n.InputCmdHelp, help},
		{"nohlsearch", 3, i18n.InputCmdNohlsearch, noh},
		{"lyrics", 2, i18n.InputCmdLyrics, lyrics},
		{"queue", 3, i18n.InputCmdQueue, queue},
		{"seek", 3, i18n.InputCmdSeek, seek},
		{"pin", 3, i18n.InputCmdPin, pin},
		{"unpin", 3, i18n.InputCmdPin, unpin},
		{"jumps", 2, i18n.InputCmdJumps, jumps},
		{"marks", 4, i18n.InputCmdMarks, marks},
		{"delmarks", 4, i18n.InputCmdDelMarks, delmarks},
		{"registers", 3, i18n.InputCmdRegisters, registers},
		{"display", 2, i18n.InputCmdRegisters, registers},
		{"redraw", 4, i18n.InputCmdRedraw, redraw},
		{"source", 2, 0, refused},
		{"read", 1, 0, refused},
	}
}

type Set struct {
	specs []spec
	opts  []option
}

func New() *Set { return &Set{specs: registry(), opts: optionTable()} }

type Info struct {
	Name  string
	Short string
	Help  i18n.Key
}

func (set *Set) Commands() []Info {
	out := make([]Info, 0, len(set.specs))
	for _, s := range set.specs {
		if s.help == 0 && s.name != "quit" {
			continue
		}
		out = append(out, Info{Name: s.name, Short: s.name[:s.min], Help: s.help})
	}
	return append(out, Info{Name: "N", Short: "N", Help: i18n.InputCmdGoto})
}

func (set *Set) lookup(name string) (spec, bool) {
	for _, s := range set.specs {
		if len(name) >= s.min && strings.HasPrefix(s.name, name) {
			return s, true
		}
	}
	return spec{}, false
}

func split(line string) (name string, bang bool, arg string) {
	i := 0
	for i < len(line) && (line[i] >= 'a' && line[i] <= 'z' || line[i] >= 'A' && line[i] <= 'Z') {
		i++
	}
	name, rest := line[:i], line[i:]
	if strings.HasPrefix(rest, "!") {
		bang, rest = true, rest[1:]
	}
	return name, bang, strings.TrimSpace(rest)
}

func Clean(line string) string {
	line = strings.TrimSpace(text.Clean(line, MaxLine))
	return strings.TrimLeft(line, ": ")
}

func (set *Set) Exec(line string, env Env) Result {
	line = Clean(line)
	if line == "" {
		return Result{}
	}
	if line[0] == '!' {
		return fail(i18n.InputMsgRefused)
	}
	if n, err := strconv.Atoi(line); err == nil {
		if n < 0 {
			return fail(i18n.InputMsgInvalidArgument, line)
		}
		return Result{Kind: KindGoto, N: min(n, keymap.MaxCount)}
	}
	name, bang, arg := split(line)
	s, ok := set.lookup(name)
	if name == "" || !ok {
		return fail(i18n.CoreUnknownCommand, firstWord(line))
	}
	if strings.HasPrefix(arg, "!") {
		return fail(i18n.InputMsgRefused)
	}
	return s.run(call{set: set, name: s.name, bang: bang, arg: arg, env: env})
}

func firstWord(line string) string {
	if i := strings.IndexByte(line, ' '); i >= 0 {
		return line[:i]
	}
	return line
}

func (set *Set) Keep(line string) bool {
	line = Clean(line)
	name, _, arg := split(line)
	s, ok := set.lookup(name)
	if !ok || s.name != "set" {
		return true
	}
	for _, a := range strings.Fields(arg) {
		opt := strings.TrimPrefix(strings.TrimPrefix(a, "no"), "inv")
		if strings.HasPrefix(opt, "token") {
			return false
		}
		if (strings.HasPrefix(a, "api") || strings.HasPrefix(a, "backend.cider.apiBase")) && strings.Contains(a, "@") {
			return false
		}
	}
	return true
}

func parseSeek(s string) (intent.Transport, bool) {
	rel := s[0] == '+' || s[0] == '-'
	neg := s[0] == '-'
	if rel {
		s = s[1:]
	}
	var secs int
	if m, sec, ok := strings.Cut(s, ":"); ok {
		mi, err1 := strconv.Atoi(m)
		si, err2 := strconv.Atoi(sec)
		if err1 != nil || err2 != nil || mi < 0 || si < 0 || si > 59 || len(sec) != 2 {
			return intent.Transport{}, false
		}
		secs = mi*60 + si
	} else {
		n, err := strconv.Atoi(s)
		if err != nil || n < 0 {
			return intent.Transport{}, false
		}
		secs = n
	}
	d := time.Duration(min(secs, 24*3600)) * time.Second
	if neg {
		d = -d
	}
	if rel {
		return intent.Transport{Op: intent.OpSeekBy, Pos: d}, true
	}
	return intent.Transport{Op: intent.OpSeek, Pos: d}, true
}
