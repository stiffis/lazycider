package command

import (
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/stiffis/lazycider/internal/config"
	"github.com/stiffis/lazycider/internal/i18n"
	"github.com/stiffis/lazycider/internal/intent"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/ui/keymap"
)

type optKind uint8

const (
	optBool optKind = iota
	optEnum
	optInt
	optWidth
	optList
	optString
	optSecret
)

type place uint8

const (
	inConfig place = iota
	inPlayback
	inLocal
)

type option struct {
	name    string
	short   string
	kind    optKind
	where   place
	path    config.Path
	values  []string
	aliases map[string]string
	lo, hi  int
}

func optionTable() []option {
	return []option{
		{name: "background", short: "bg", kind: optEnum, path: config.PathThemeMode, values: []string{"system", "dark", "light"}},
		{name: "colorscheme", short: "colo", kind: optEnum, path: config.PathThemeFamily, values: []string{"terminal", "gruvbox", "everforest", "cider"}, aliases: map[string]string{"term": "terminal", "ansi": "terminal"}},
		{name: "language", short: "lang", kind: optEnum, path: config.PathLanguage, values: []string{"auto", "en", "es"}},
		{name: "artwork", kind: optEnum, path: config.PathArtworkMode, values: []string{"auto", "kitty", "blocks", "off"}},
		{name: "backend", kind: optEnum, path: config.PathBackendKind, values: []string{"cider", "mpd", "mpris"}},
		{name: "lyricsproviders", short: "lp", kind: optList, path: config.PathLyricsProviders},
		{name: "polling", kind: optEnum, path: config.PathPollingProfile, values: []string{"normal", "saver"}},
		{name: "sidebarwidth", short: "sbw", kind: optWidth, path: config.PathLayoutSidebarWidth, lo: 18, hi: 48},
		{name: "rightwidth", short: "rw", kind: optWidth, path: config.PathLayoutRightWidth, lo: 24, hi: 64},
		{name: "sections", kind: optList, path: config.PathLayoutSections},
		{name: "cover", kind: optBool, path: config.PathLayoutCover},
		{name: "api", kind: optString, path: config.PathCiderAPIBase},
		{name: "storefront", short: "sf", kind: optString, path: config.PathCiderStorefront},
		{name: "token", kind: optSecret},
		{name: "timeout", short: "to", kind: optBool, where: inLocal},
		{name: "timeoutlen", short: "tm", kind: optInt, path: config.PathKeysTimeoutLen, lo: 200, hi: 5000},
		{name: "whichkey", kind: optBool, path: config.PathKeysWhichKey},
		{name: "legacyhints", kind: optBool, path: config.PathKeysLegacyHints},
		{name: "clipboard", kind: optEnum, path: config.PathKeysClipboard, values: []string{"osc52", "off"}},
		{name: "ignorecase", short: "ic", kind: optBool, path: config.PathKeysIgnoreCase},
		{name: "smartcase", short: "scs", kind: optBool, path: config.PathKeysSmartCase},
		{name: "wrapscan", short: "ws", kind: optBool, path: config.PathKeysWrapScan},
		{name: "hlsearch", short: "hls", kind: optBool, path: config.PathKeysHLSearch},
		{name: "incsearch", short: "is", kind: optBool, path: config.PathKeysIncSearch},
		{name: "shuffle", kind: optBool, where: inPlayback},
		{name: "repeat", kind: optEnum, where: inPlayback, values: []string{"off", "all", "one"}},
		{name: "autoplay", kind: optBool, where: inPlayback},
		{name: "mute", kind: optBool, where: inLocal},
		{name: "follow", kind: optBool, where: inLocal},
		{name: "volume", kind: optInt, where: inPlayback, lo: 0, hi: 100},
	}
}

type OptionInfo struct {
	Name   string
	Short  string
	Values []string
}

func (set *Set) Options() []OptionInfo {
	out := make([]OptionInfo, len(set.opts))
	for i, o := range set.opts {
		out[i] = OptionInfo{Name: o.name, Short: o.short, Values: o.values}
	}
	return out
}

func (set *Set) findOption(name string) (option, bool) {
	for _, o := range set.opts {
		if o.name == name || o.short != "" && o.short == name {
			return o, true
		}
	}
	if p, ok := config.PathByName(name); ok {
		for _, o := range set.opts {
			if o.where == inConfig && o.path == p && o.kind != optSecret {
				return o, true
			}
		}
	}
	return option{}, false
}

type assign struct {
	name  string
	op    string
	value string
}

func parseArg(a string) assign {
	for _, op := range []string{"+=", "-=", "^=", "=", ":"} {
		if i := strings.Index(a, op); i > 0 {
			o := op
			if o == ":" {
				o = "="
			}
			return assign{a[:i], o, a[i+len(op):]}
		}
	}
	if n := len(a); n > 1 && (a[n-1] == '?' || a[n-1] == '!' || a[n-1] == '&') {
		return assign{a[:n-1], a[n-1:], ""}
	}
	return assign{a, "", ""}
}

func (set *Set) setArgs(args string, env Env) Result {
	out := Result{Kind: KindRun}
	for _, a := range strings.Fields(args) {
		r := set.setOne(parseArg(a), env)
		if r.Failed() {
			return r
		}
		out.Intents = append(out.Intents, r.Intents...)
		out.Actions = append(out.Actions, r.Actions...)
		out.Local = mergeLocal(out.Local, r.Local)
		if r.Msg != 0 {
			out.Msg, out.Args = r.Msg, r.Args
		}
	}
	return out
}

func mergeLocal(a, b Local) Local {
	if b.TimeoutSet {
		a.Timeout, a.TimeoutSet = b.Timeout, true
	}
	if b.MuteSet {
		a.Mute, a.MuteSet = b.Mute, true
	}
	if b.FollowSet {
		a.Follow, a.FollowSet = b.Follow, true
	}
	if b.RepeatSet {
		a.Repeat, a.RepeatSet = b.Repeat, true
	}
	return a
}

func (set *Set) setOne(a assign, env Env) Result {
	o, ok := set.findOption(a.name)
	if !ok && a.op == "" {
		for _, p := range []struct{ prefix, op string }{{"no", "off"}, {"inv", "!"}} {
			if rest, cut := strings.CutPrefix(a.name, p.prefix); cut {
				if b, found := set.findOption(rest); found && b.kind == optBool {
					o, ok, a.op = b, true, p.op
					break
				}
			}
		}
	}
	if !ok {
		return fail(i18n.InputMsgUnknownOption, a.name)
	}
	if o.kind == optSecret {
		if a.op == "?" {
			return Result{Kind: KindRun, Msg: i18n.InputMsgTokenHidden}
		}
		return fail(i18n.InputMsgTokenRefused)
	}
	if o.where == inConfig && env.Config != nil && env.Config.SourceOf(o.path) == config.SourceEnv && a.op != "?" {
		return fail(i18n.InputMsgOptionEnv, env.Config.EnvName[o.path])
	}
	cur := current(o, env)
	switch a.op {
	case "?":
		return Result{Kind: KindRun, Msg: i18n.InputMsgOptionValue, Args: []string{o.name, cur}}
	case "":
		if o.kind != optBool {
			return Result{Kind: KindRun, Msg: i18n.InputMsgOptionValue, Args: []string{o.name, cur}}
		}
		return assignValue(o, "true", env)
	case "off":
		return assignValue(o, "false", env)
	case "!":
		if o.kind != optBool {
			return fail(i18n.InputMsgInvalidArgument, a.name+"!")
		}
		return assignValue(o, strconv.FormatBool(cur != "true"), env)
	case "&":
		if o.where != inConfig {
			return fail(i18n.InputMsgInvalidArgument, a.name+"&")
		}
		return run(intent.SetConfig{Patch: config.Patch{Path: o.path, Reset: true}})
	case "+=", "-=", "^=":
		v, ok := adjust(o, cur, a.op, a.value)
		if !ok {
			return fail(i18n.InputMsgInvalidArgument, a.name+a.op+a.value)
		}
		return assignValue(o, v, env)
	}
	return assignValue(o, a.value, env)
}

func adjust(o option, cur, op, v string) (string, bool) {
	switch o.kind {
	case optInt, optWidth:
		base, err1 := strconv.Atoi(cur)
		n, err2 := strconv.Atoi(v)
		if err1 != nil || err2 != nil || op == "^=" {
			return "", false
		}
		if op == "-=" {
			n = -n
		}
		return strconv.Itoa(base + n), true
	case optList:
		items := splitList(cur)
		add := splitList(v)
		switch op {
		case "+=":
			for _, x := range add {
				if !slices.Contains(items, x) {
					items = append(items, x)
				}
			}
		case "^=":
			items = append(add, slices.DeleteFunc(items, func(x string) bool { return slices.Contains(add, x) })...)
		case "-=":
			items = slices.DeleteFunc(items, func(x string) bool { return slices.Contains(add, x) })
		}
		return strings.Join(items, ","), true
	}
	return "", false
}

func splitList(s string) []string {
	var out []string
	for _, x := range strings.Split(s, ",") {
		if x = strings.TrimSpace(x); x != "" {
			out = append(out, x)
		}
	}
	return out
}

func assignValue(o option, v string, env Env) Result {
	switch o.kind {
	case optBool:
		if v != "true" && v != "false" {
			return fail(i18n.InputMsgInvalidArgument, o.name+"="+v)
		}
	case optEnum:
		if canon, ok := o.aliases[v]; ok {
			v = canon
		}
		if !slices.Contains(o.values, v) {
			return fail(i18n.InputMsgInvalidArgument, o.name+"="+v)
		}
	case optInt:
		n, err := strconv.Atoi(v)
		if err != nil || n < o.lo || n > o.hi {
			return fail(i18n.InputMsgInvalidArgument, o.name+"="+v)
		}
	case optWidth:
		if v != "auto" {
			n, err := strconv.Atoi(v)
			if err != nil || n < o.lo || n > o.hi {
				return fail(i18n.InputMsgInvalidArgument, o.name+"="+v)
			}
		}
	case optList:
		if len(splitList(v)) > 8 {
			return fail(i18n.InputMsgInvalidArgument, o.name+"="+v)
		}
	case optString:
		if !validString(o, v) {
			return fail(i18n.InputMsgInvalidArgument, o.name)
		}
	}
	switch o.where {
	case inPlayback:
		return playback(o, v, env)
	case inLocal:
		on := v == "true"
		switch o.name {
		case "timeout":
			return Result{Kind: KindRun, Local: Local{Timeout: on, TimeoutSet: true}}
		case "mute":
			return Result{Kind: KindRun, Local: Local{Mute: on, MuteSet: true}}
		}
		return Result{Kind: KindRun, Local: Local{Follow: on, FollowSet: true}}
	}
	return run(intent.SetConfig{Patch: config.Patch{Path: o.path, Value: v}})
}

func validString(o option, v string) bool {
	switch o.path {
	case config.PathCiderAPIBase:
		u, err := url.Parse(v)
		return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" && u.User == nil && len(v) <= 256
	case config.PathCiderStorefront:
		if v == "auto" {
			return true
		}
		return len(v) == 2 && v[0] >= 'a' && v[0] <= 'z' && v[1] >= 'a' && v[1] <= 'z'
	}
	return len(v) <= 256
}

func playback(o option, v string, env Env) Result {
	st := env.Status
	switch o.name {
	case "shuffle":
		if (v == "true") == st.Shuffle {
			return Result{Kind: KindRun}
		}
		return act(keymap.ActToggleShuffle)
	case "autoplay":
		if (v == "true") == st.Autoplay {
			return Result{Kind: KindRun}
		}
		return act(keymap.ActToggleAutoplay)
	case "repeat":
		m := map[string]music.RepeatMode{"off": music.RepeatOff, "all": music.RepeatAll, "one": music.RepeatOne}[v]
		return Result{Kind: KindRun, Local: Local{Repeat: m, RepeatSet: true}}
	}
	n, _ := strconv.Atoi(v)
	return run(intent.Transport{Op: intent.OpSetVolume, Value: n})
}

func boolString(b bool) string { return strconv.FormatBool(b) }

func width(w config.Width) string {
	if w.Auto || w.Cols <= 0 {
		return "auto"
	}
	return strconv.Itoa(w.Cols)
}

func enabled(ts []config.Toggle) string {
	var ids []string
	for _, t := range ts {
		if t.On {
			ids = append(ids, t.ID)
		}
	}
	return strings.Join(ids, ",")
}

func pick(vals []string, i int) string {
	if i >= 0 && i < len(vals) {
		return vals[i]
	}
	return strconv.Itoa(i)
}

func current(o option, env Env) string {
	switch o.where {
	case inPlayback:
		switch o.name {
		case "shuffle":
			return boolString(env.Status.Shuffle)
		case "autoplay":
			return boolString(env.Status.Autoplay)
		case "repeat":
			return map[music.RepeatMode]string{music.RepeatOff: "off", music.RepeatAll: "all", music.RepeatOne: "one"}[env.Status.Repeat]
		}
		return strconv.Itoa(env.Status.Volume)
	case inLocal:
		switch o.name {
		case "timeout":
			return boolString(env.Timeout)
		case "mute":
			return boolString(env.Muted)
		}
		return boolString(env.Follow)
	}
	c := env.Config
	if c == nil {
		c = config.Defaults()
	}
	s := c.Settings
	switch o.path {
	case config.PathThemeMode:
		return pick(o.values, int(s.Theme.Mode))
	case config.PathThemeFamily:
		return pick(o.values, int(s.Theme.Family))
	case config.PathLanguage:
		return s.Language
	case config.PathArtworkMode:
		return pick(o.values, int(s.Artwork.Mode))
	case config.PathBackendKind:
		return s.Backend.Kind
	case config.PathLyricsProviders:
		return enabled(s.Lyrics)
	case config.PathPollingProfile:
		return pick(o.values, int(s.Polling.Profile))
	case config.PathLayoutSidebarWidth:
		return width(s.Layout.SidebarWidth)
	case config.PathLayoutRightWidth:
		return width(s.Layout.RightWidth)
	case config.PathLayoutSections:
		return enabled(s.Layout.Sections)
	case config.PathLayoutCover:
		return boolString(s.Layout.Cover)
	case config.PathCiderAPIBase:
		return s.Backend.Cider.APIBase
	case config.PathCiderStorefront:
		return s.Backend.Cider.Storefront
	case config.PathKeysTimeoutLen:
		return strconv.Itoa(s.Keys.TimeoutLen)
	case config.PathKeysWhichKey:
		return boolString(s.Keys.WhichKey)
	case config.PathKeysLegacyHints:
		return boolString(s.Keys.LegacyHints)
	case config.PathKeysClipboard:
		return pick(o.values, int(s.Keys.Clipboard))
	case config.PathKeysIgnoreCase:
		return boolString(s.Keys.IgnoreCase)
	case config.PathKeysSmartCase:
		return boolString(s.Keys.SmartCase)
	case config.PathKeysWrapScan:
		return boolString(s.Keys.WrapScan)
	case config.PathKeysHLSearch:
		return boolString(s.Keys.HLSearch)
	case config.PathKeysIncSearch:
		return boolString(s.Keys.IncSearch)
	}
	return ""
}

const (
	TopicKeys     = "keys"
	TopicCommands = "commands"
	TopicOptions  = "options"
)

func knownTopic(t string) bool {
	return t == TopicKeys || t == TopicCommands || t == TopicOptions
}

func pageByName(name string) (intent.PageID, bool) {
	switch name {
	case "home":
		return intent.PageHome, true
	case "new":
		return intent.PageNew, true
	case "radio":
		return intent.PageRadio, true
	case "recent":
		return intent.PageRecentlyAdded, true
	case "songs":
		return intent.PageSongs, true
	case "albums":
		return intent.PageAlbums, true
	case "artists":
		return intent.PageArtists, true
	case "settings":
		return intent.PageSettings, true
	}
	return 0, false
}

func PageNames() []string {
	return []string{"albums", "artists", "home", "new", "radio", "recent", "settings", "songs"}
}
