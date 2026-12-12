package app

import (
	"slices"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/stiffis/lazycider/internal/config"
	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/i18n"
	"github.com/stiffis/lazycider/internal/intent"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/svc"
	"github.com/stiffis/lazycider/internal/tui/command"
	"github.com/stiffis/lazycider/internal/tui/comp"
	"github.com/stiffis/lazycider/internal/tui/comp/help"
	"github.com/stiffis/lazycider/internal/ui/keymap"
	"github.com/stiffis/lazycider/internal/ui/layout"
	"github.com/stiffis/lazycider/internal/ui/lineinput"
)

type promptKind uint8

const (
	promptNone promptKind = iota
	promptCommand
	promptSearch
	promptFind
	promptFindBack
	promptKinds
)

const (
	confirmOver  = 50
	noticeTTL    = 4 * time.Second
	errorTTL     = 8 * time.Second
	seekShort    = 5 * time.Second
	seekLong     = 30 * time.Second
	volumeStep   = 5
	noticeSource = "input"
)

type inputState struct {
	cmds       *command.Set
	filter     keymap.ReplyFilter
	hist       [promptKinds]*lineinput.History
	keys       config.KeySettings
	keysOK     bool
	timeout    bool
	shown      string
	lastCmd    string
	pattern    string
	backward   bool
	findPane   layout.Region
	confirm    keymap.Invocation
	confirmIn  intent.Intent
	answer     func(bool) svc.Out
	confirmTo  layout.Region
	confirming bool
	muted      bool
	volume     int
	follow     bool
	overlay    bool
	help       *help.Model
	helpCtx    keymap.Context
	sideHidden bool
	only       bool
	onlySide   bool
	onlyRight  intent.RightMode
	regs       registers
	last       keymap.Invocation
	visual     selector
	marks      markBook
	markFilter string
}

func (a *App) ist() *inputState {
	if st := a.focus.in; st != nil {
		return st
	}
	st := &inputState{cmds: command.New(), timeout: true, follow: true}
	cmdHist := lineinput.NewFilteredHistory(lineinput.HistorySize, func(s string) bool { return !st.cmds.Keep(s) })
	findHist := lineinput.NewHistory(lineinput.HistorySize)
	st.hist = [promptKinds]*lineinput.History{promptCommand: cmdHist, promptSearch: lineinput.NewHistory(lineinput.HistorySize), promptFind: findHist, promptFindBack: findHist}
	a.focus.in = st
	if !a.keys.Table().Full() {
		t := keymap.DefaultVim()
		a.keys = keymap.NewResolver(t, keymap.Options{Timeout: keymap.DefaultTimeout, WhichKey: true})
		a.env.Hints = keymap.NewHints(t)
		a.env.Rev++
	}
	return st
}

func (a *App) syncKeyOptions(st *inputState) {
	eff := a.set.Effective()
	if eff == nil {
		return
	}
	if st.keysOK && st.keys == eff.Keys {
		return
	}
	st.keys, st.keysOK = eff.Keys, true
	a.applyKeyOptions(st)
}

func (a *App) applyKeyOptions(st *inputState) {
	ms := st.keys.TimeoutLen
	if ms <= 0 {
		ms = int(keymap.DefaultTimeout / time.Millisecond)
	}
	a.keys.SetOptions(keymap.Options{Timeout: time.Duration(ms) * time.Millisecond, NoTimeout: !st.timeout, WhichKey: st.keys.WhichKey})
}

func (a *App) onKey(msg tea.KeyMsg) tea.Cmd {
	st := a.ist()
	if st.filter.Drop(msg, a.deps.Clock.Now()) {
		return nil
	}
	a.play.NoteInput()
	a.syncKeyOptions(st)
	a.applyInputLayout()
	a.followVisibility()
	if a.prompt != promptNone {
		a.onPromptKey(msg)
		return nil
	}
	if st.confirming {
		a.onConfirmKey(msg)
		return nil
	}
	var buf [16]keymap.Key
	n, paste := keymap.Normalize(msg, &buf)
	if paste {
		a.notice(event.SevInfo, i18n.CorePasteIgnored)
		return nil
	}
	for i := 0; i < n; i++ {
		a.feed(buf[i])
		if a.prompt != promptNone || a.quitting || st.confirming {
			break
		}
	}
	return nil
}

func (a *App) actor() (comp.Actor, keymap.Context) {
	if st := a.focus.in; st != nil && st.overlay {
		return st.help, keymap.CtxHelp
	}
	actor, _ := a.comps[a.focus.pane].(comp.Actor)
	if actor == nil {
		return nil, keymap.CtxNone
	}
	return actor, actor.Context()
}

func (a *App) feed(k keymap.Key) {
	st := a.ist()
	actor, ctx := a.actor()
	a.syncVisual(actor)
	mode := a.mode
	before := a.keys.Pending()
	res := a.keys.Feed(k, ctx, mode, a.env.Caps, a.deps.Clock.Now())
	a.showPending(st, ctx)
	switch {
	case res.Unsupported:
		a.notice(event.SevWarn, i18n.CoreNotSupported, a.backendName())
		return
	case res.Dropped && !before && st.keys.LegacyHints:
		a.legacyHint(k)
		return
	case !res.Fired():
		return
	}
	if a.lay.TooSmall() && !smallAllowed(res.Inv.Action) {
		return
	}
	a.act(actor, ctx, res.Inv)
}

func smallAllowed(act keymap.Action) bool {
	return act == keymap.ActCmdline || act == keymap.ActSaveQuit || act == keymap.ActQuitNoSave || act == keymap.ActQuit
}

func (a *App) showPending(st *inputState, ctx keymap.Context) {
	text := a.keys.WhichKeyText(ctx, a.env.Text)
	if text == "" {
		text = a.keys.Showcmd()
	}
	if text == st.shown {
		return
	}
	st.shown = text
	a.pump(svc.Out{Events: []event.Event{event.KeysPending{Text: text}}})
}

func (a *App) legacyHint(k keymap.Key) {
	moved := map[keymap.Key]string{
		keymap.R('r'):          "R",
		keymap.R('s'):          "yos",
		keymap.R('e'):          "yor",
		keymap.R('f'):          "gc",
		keymap.T(tea.KeyCtrlS): "g/",
	}
	if to, ok := moved[k]; ok {
		a.notice(event.SevInfo, i18n.InputMsgLegacyHint, k.String(), to)
	}
}

func (a *App) backendName() string {
	if a.deps.Backend == nil {
		return ""
	}
	return a.deps.Backend.Info().Name
}

func (a *App) notice(sev event.Severity, k i18n.Key, args ...string) {
	ttl := noticeTTL
	if sev >= event.SevError {
		ttl = errorTTL
	}
	a.pump(svc.Out{Events: []event.Event{event.Notice{Source: noticeSource, Severity: sev, Key: k, Args: args, TTL: ttl}}})
}

func (a *App) act(actor comp.Actor, ctx keymap.Context, inv keymap.Invocation) {
	a.noteJump(actor, inv)
	if a.editAction(actor, ctx, inv) {
		return
	}
	if a.global(inv) {
		return
	}
	if inv.Action == keymap.ActRemove && ctx == keymap.CtxQueue && inv.N() > confirmOver {
		a.askConfirm(inv, nil, i18n.InputMsgConfirmRemove, inv.N())
		return
	}
	if actor != nil {
		if out := actor.Act(&a.env, inv); out.Handled {
			a.effect(out.Effect)
			return
		}
	}
	a.fallback(ctx, inv)
}

func (a *App) global(inv keymap.Invocation) bool {
	n := inv.N()
	switch inv.Action {
	case keymap.ActQuit, keymap.ActSaveQuit:
		a.dispatch(intent.Quit{Save: true})
	case keymap.ActQuitNoSave:
		a.dispatch(intent.Quit{Force: true})
	case keymap.ActSuspend:
		a.cmds = append(a.cmds, tea.Suspend)
	case keymap.ActCmdline:
		a.openPrompt(promptCommand)
	case keymap.ActCatalogSearch:
		a.openPrompt(promptSearch)
	case keymap.ActSearchForward, keymap.ActSearchBackward:
		kind := promptFind
		if inv.Action == keymap.ActSearchBackward {
			kind = promptFindBack
		}
		a.openPrompt(kind)
	case keymap.ActEscape:
		a.escape()
	case keymap.ActHelp:
		a.openHelp(command.TopicKeys)
	case keymap.ActLyrics:
		a.dispatch(intent.ShowRight{Mode: a.toggled(intent.RightLyrics)})
	case keymap.ActUpNext:
		a.dispatch(intent.ShowRight{Mode: a.toggled(intent.RightUpNext)})
	case keymap.ActBack:
		if !a.router.CanBack() {
			a.notice(event.SevInfo, i18n.InputMsgNoOlderPage)
			return true
		}
		a.dispatch(intent.Back{N: n})
	case keymap.ActForward:
		if !a.router.CanForward() {
			a.notice(event.SevInfo, i18n.InputMsgNoNewerPage, a.env.Hints.For(keymap.CtxNone, keymap.ActPaneNext))
			return true
		}
		a.dispatch(intent.Forward{N: n})
	case keymap.ActAlternate:
		if c, ok := a.router.Alternate(); ok {
			a.navigate(c)
		}
	case keymap.ActHome:
		a.dispatch(intent.Open{Route: intent.Route{Page: intent.PageHome}})
	case keymap.ActSettings:
		a.dispatch(intent.Open{Route: intent.Route{Page: intent.PageSettings}})
	case keymap.ActRefresh:
		a.dispatch(intent.Refresh{})
	case keymap.ActFileInfo:
		a.fileInfo()
	case keymap.ActRepeatCmdline, keymap.ActRepeatLast:
		st := a.ist()
		if st.lastCmd == "" {
			a.notice(event.SevError, i18n.InputMsgNoPreviousCommand)
			return true
		}
		a.runCommand(st.lastCmd)
	default:
		return a.globalPlayback(inv) || a.globalPane(inv)
	}
	return true
}

func (a *App) globalPane(inv keymap.Invocation) bool {
	if inv.Action.Area() != keymap.ActPaneLeft.Area() {
		return false
	}
	a.paneAction(inv)
	return true
}

func (a *App) transport(op intent.Op) {
	a.dispatch(intent.Transport{Op: op})
}

func (a *App) globalPlayback(inv keymap.Invocation) bool {
	n := inv.N()
	st := a.play.Status()
	switch inv.Action {
	case keymap.ActPlayPause:
		a.transport(intent.OpPlayPause)
	case keymap.ActNextTrack, keymap.ActPrevTrack:
		op := intent.OpNext
		if inv.Action == keymap.ActPrevTrack {
			op = intent.OpPrevious
		}
		for i := 0; i < min(n, laneCap); i++ {
			a.transport(op)
		}
	case keymap.ActSeekForward:
		a.dispatch(intent.Transport{Op: intent.OpSeekBy, Pos: time.Duration(n) * seekShort})
	case keymap.ActSeekBack:
		a.dispatch(intent.Transport{Op: intent.OpSeekBy, Pos: -time.Duration(n) * seekShort})
	case keymap.ActSeekForwardLong:
		a.dispatch(intent.Transport{Op: intent.OpSeekBy, Pos: time.Duration(n) * seekLong})
	case keymap.ActSeekBackLong:
		a.dispatch(intent.Transport{Op: intent.OpSeekBy, Pos: -time.Duration(n) * seekLong})
	case keymap.ActVolumeUp:
		a.dispatch(intent.Transport{Op: intent.OpVolume, Delta: min(n*volumeStep, 100)})
	case keymap.ActVolumeDown:
		a.dispatch(intent.Transport{Op: intent.OpVolume, Delta: -min(n*volumeStep, 100)})
	case keymap.ActToggleShuffle:
		a.transport(intent.OpToggleShuffle)
	case keymap.ActShuffleOn, keymap.ActShuffleOff:
		if st.Shuffle != (inv.Action == keymap.ActShuffleOn) {
			a.transport(intent.OpToggleShuffle)
		}
	case keymap.ActCycleRepeat:
		a.transport(intent.OpCycleRepeat)
	case keymap.ActRepeatAll:
		a.repeatTo(music.RepeatAll)
	case keymap.ActRepeatOff:
		a.repeatTo(music.RepeatOff)
	case keymap.ActToggleAutoplay:
		a.transport(intent.OpToggleAutoplay)
	case keymap.ActAutoplayOn, keymap.ActAutoplayOff:
		if st.Autoplay != (inv.Action == keymap.ActAutoplayOn) {
			a.transport(intent.OpToggleAutoplay)
		}
	case keymap.ActToggleMute:
		a.setMute(!a.ist().muted)
	case keymap.ActMuteOn, keymap.ActMuteOff:
		a.setMute(inv.Action == keymap.ActMuteOn)
	case keymap.ActToggleFollow:
		a.setFollow(!a.ist().follow)
	case keymap.ActFollowOn, keymap.ActFollowOff:
		a.setFollow(inv.Action == keymap.ActFollowOn)
	default:
		return false
	}
	return true
}

func repeatSteps(from, to music.RepeatMode) int {
	order := func(m music.RepeatMode) int {
		switch m {
		case music.RepeatAll:
			return 1
		case music.RepeatOne:
			return 2
		}
		return 0
	}
	return (order(to) - order(from) + 3) % 3
}

func (a *App) repeatTo(m music.RepeatMode) {
	for i := repeatSteps(a.play.Status().Repeat, m); i > 0; i-- {
		a.transport(intent.OpCycleRepeat)
	}
}

func (a *App) setMute(on bool) {
	st := a.ist()
	if on == st.muted {
		return
	}
	if on {
		st.volume = a.play.Status().Volume
		st.muted = true
		a.dispatch(intent.Transport{Op: intent.OpSetVolume, Value: 0})
		return
	}
	st.muted = false
	a.dispatch(intent.Transport{Op: intent.OpSetVolume, Value: max(st.volume, volumeStep)})
}

func (a *App) setFollow(on bool) {
	st := a.ist()
	st.follow = on
	act := keymap.ActFollowOff
	if on {
		act = keymap.ActFollowOn
	}
	for _, r := range []int{int(layout.RegRight), regHidden} {
		if c, ok := a.comps[r].(comp.Actor); ok && c.Context() == keymap.CtxLyrics {
			if out := c.Act(&a.env, keymap.Invocation{Action: act}); out.Handled {
				a.effect(out.Effect)
			}
		}
	}
}

func (a *App) fallback(ctx keymap.Context, inv keymap.Invocation) {
	switch inv.Action {
	case keymap.ActLeft:
		if a.focus.pane == layout.RegPage && a.router.CanBack() {
			a.dispatch(intent.Back{N: inv.N()})
		}
	case keymap.ActClose:
		if st := a.ist(); st.overlay {
			a.closeHelp()
			return
		}
		if rt, _ := a.router.Current(); rt.Page == intent.PageSettings && a.router.CanBack() {
			a.dispatch(intent.Back{N: 1})
			return
		}
		a.notice(event.SevInfo, i18n.InputMsgTypeQuit)
	case keymap.ActMatchNext, keymap.ActMatchPrev, keymap.ActStarForward, keymap.ActStarBackward:
		if a.ist().pattern == "" {
			a.notice(event.SevError, i18n.InputMsgNoPrevSearch, a.env.Hints.For(keymap.CtxNone, keymap.ActNextTrack))
		}
	case keymap.ActInsert:
		if ctx == keymap.CtxTree {
			a.openPrompt(promptSearch)
		}
	case keymap.ActCurrent:
		if !a.play.Status().HasTrack {
			a.notice(event.SevInfo, i18n.InputMsgNothingPlaying)
		}
	}
}

func (a *App) escape() {
	st := a.ist()
	if st.overlay {
		a.closeHelp()
		return
	}
	if st.pattern != "" {
		a.pump(svc.Out{Events: []event.Event{event.ListSearch{Pane: uint8(st.findPane)}}})
		return
	}
	if rt, _ := a.router.Current(); detailPage(rt.Page) && a.router.CanBack() {
		a.notice(event.SevInfo, i18n.InputMsgGoBack, "h", "⌫")
	}
}

func detailPage(p intent.PageID) bool {
	return p == intent.PagePlaylist || p == intent.PageAlbum || p == intent.PageArtist
}

func (a *App) fileInfo() {
	st := a.play.Status()
	if !st.HasTrack {
		a.notice(event.SevInfo, i18n.InputMsgNothingPlaying)
		return
	}
	a.notice(event.SevInfo, i18n.InputMsgFileInfo, st.Track.Title, st.Track.Artist, clockText(st.PositionAt(a.deps.Clock.Now())), clockText(st.Duration))
}

func clockText(d time.Duration) string {
	s := int(max(d, 0) / time.Second)
	sec := strconv.Itoa(s % 60)
	if len(sec) < 2 {
		sec = "0" + sec
	}
	return strconv.Itoa(s/60) + ":" + sec
}

func (a *App) toggled(m intent.RightMode) intent.RightMode {
	if a.right == m {
		return intent.RightClosed
	}
	return m
}

func promptPrefix(p promptKind) rune {
	switch p {
	case promptCommand:
		return ':'
	case promptFind:
		return '/'
	case promptFindBack:
		return '?'
	case promptSearch:
		return '⌕'
	}
	return 0
}

func (a *App) setMode(m keymap.Mode) {
	if a.mode == m {
		return
	}
	a.mode = m
	a.pump(svc.Out{Events: []event.Event{event.ModeChanged{Mode: uint8(m)}}})
}

func (a *App) openPrompt(p promptKind) {
	st := a.ist()
	a.prompt = p
	a.keys.Reset()
	a.showPending(st, keymap.CtxNone)
	a.setMode(keymap.ModeCmdline)
	o := lineinput.Options{History: st.hist[p], CancelOnEmptyBS: p != promptSearch}
	if p == promptCommand {
		o.Source = st.cmds
	}
	a.input.Reset("", o)
	a.promptChanged()
}

func (a *App) promptChanged() {
	ev := event.PromptChanged{Open: a.prompt != promptNone, Prefix: promptPrefix(a.prompt)}
	if ev.Open {
		ev.Value, ev.Cursor, ev.Masked = a.input.Value(), a.input.Cursor(), a.input.Masked()
		ev.Items, ev.Sel = a.input.Candidates()
		if ev.Items != nil {
			ev.Items = append([]string(nil), ev.Items...)
		}
	}
	a.pump(svc.Out{Events: []event.Event{ev}})
}

func (a *App) closePrompt() {
	a.prompt = promptNone
	a.setMode(a.baseMode())
	a.promptChanged()
}

func (a *App) baseMode() keymap.Mode {
	if st := a.focus.in; st != nil && st.overlay {
		return keymap.ModeOverlay
	}
	return keymap.ModeNormal
}

func (a *App) onPromptKey(msg tea.KeyMsg) {
	if msg.Alt && msg.Type == tea.KeyRunes && !msg.Paste {
		a.closePrompt()
		a.onKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: msg.Runes})
		return
	}
	rev := a.input.Rev()
	res := a.input.Update(msg)
	switch res.Event {
	case lineinput.EventSubmit:
		p := a.prompt
		a.closePrompt()
		a.submit(p, res.Value)
	case lineinput.EventEscape, lineinput.EventCancel:
		a.closePrompt()
	case lineinput.EventNextMatch, lineinput.EventPrevMatch:
		if a.prompt == promptFind || a.prompt == promptFindBack {
			a.find(res.Value, (res.Event == lineinput.EventPrevMatch) != (a.prompt == promptFindBack))
		}
		a.promptChanged()
	default:
		if a.input.Rev() != rev {
			a.promptChanged()
		}
	}
}

func (a *App) submit(p promptKind, v string) {
	switch p {
	case promptSearch:
		if v != "" {
			a.dispatch(intent.Search{Text: v})
			a.setFocus(layout.RegPage)
		}
	case promptFind, promptFindBack:
		if v != "" {
			a.find(v, p == promptFindBack)
		}
	case promptCommand:
		a.runCommand(v)
	}
}

func (a *App) find(pattern string, backward bool) {
	st := a.ist()
	st.pattern, st.backward = pattern, backward
	if st.overlay {
		st.help.Find(pattern, backward)
		return
	}
	st.findPane = a.focus.pane
	a.pump(svc.Out{Events: []event.Event{event.ListSearch{Pattern: pattern, Backward: backward, Pane: uint8(a.focus.pane)}}})
}

func (a *App) commandEnv(st *inputState) command.Env {
	return command.Env{Config: a.set.Effective(), Status: a.play.Status(), Muted: st.muted, Follow: st.follow, Timeout: st.timeout}
}

func (a *App) runCommand(line string) {
	st := a.ist()
	line = command.Clean(line)
	if line == "" {
		return
	}
	if st.cmds.Keep(line) {
		st.lastCmd = line
	}
	r := st.cmds.Exec(line, a.commandEnv(st))
	switch r.Kind {
	case command.KindError:
		a.notice(event.SevError, r.Msg, r.Args...)
		return
	case command.KindSettings:
		a.dispatch(intent.Open{Route: intent.Route{Page: intent.PageSettings}})
	case command.KindHelp:
		a.openHelp(r.Topic)
	case command.KindJumps:
		a.openHelp(topicJumps)
	case command.KindMarks:
		if _, any := a.marksContent(r.Topic); !any {
			a.notice(event.SevError, i18n.InputMsgNoMarks, r.Topic)
			return
		}
		st.markFilter = r.Topic
		a.openHelp(topicMarks)
	case command.KindDelMarks:
		a.delMarks(r.Topic)
	case command.KindRegisters:
		if _, any := a.registersContent(r.Topic); !any {
			a.notice(event.SevError, i18n.InputMsgNothingInRegister, registerName(firstRune(r.Topic)))
			return
		}
		st.markFilter = r.Topic
		a.openHelp(topicRegisters)
	case command.KindNoHighlight:
		st.pattern = ""
		a.pump(svc.Out{Events: []event.Event{event.ListSearch{Pane: uint8(st.findPane)}}})
	case command.KindRedraw:
		a.frame.Reset()
		a.cmds = append(a.cmds, tea.ClearScreen)
	case command.KindGoto:
		if actor, ctx := a.actor(); actor != nil {
			a.act(actor, ctx, keymap.Invocation{Action: keymap.ActFirst, Count: max(r.N, 1)})
		}
	case command.KindCatalogPrompt:
		a.openPrompt(promptSearch)
	case command.KindPin, command.KindUnpin:
		a.pinCurrent(r.Kind == command.KindPin)
	case command.KindWrite:
		a.pump(a.set.Flush())
		a.rememberCursor()
		a.per.SetUI(a.snapshotUI())
		a.pump(a.per.Save())
	case command.KindRun:
		a.runResult(st, r)
	}
}

func (a *App) runResult(st *inputState, r command.Result) {
	for _, in := range r.Intents {
		if q, ok := in.(intent.QueueEdit); ok && q.Op == intent.OpQueueClear {
			if n := len(a.play.Queue().Items); n > confirmOver {
				a.askConfirm(keymap.Invocation{}, q, i18n.InputMsgConfirmClear, n)
				continue
			}
		}
		a.dispatch(in)
	}
	for _, act := range r.Actions {
		inv := keymap.Invocation{Action: act}
		if !a.global(inv) {
			actor, ctx := a.actor()
			a.act(actor, ctx, inv)
		}
	}
	if l := r.Local; l.TimeoutSet || l.MuteSet || l.FollowSet || l.RepeatSet {
		if l.TimeoutSet {
			st.timeout = l.Timeout
			a.applyKeyOptions(st)
		}
		if l.MuteSet {
			a.setMute(l.Mute)
		}
		if l.FollowSet {
			a.setFollow(l.Follow)
		}
		if l.RepeatSet {
			a.repeatTo(l.Repeat)
		}
	}
	if r.Msg != 0 {
		a.notice(event.SevInfo, r.Msg, r.Args...)
	}
}

func (a *App) pinCurrent(on bool) {
	rt, _ := a.router.Current()
	if rt.Ref.IsZero() {
		a.notice(event.SevError, i18n.InputMsgPinUnavailable)
		return
	}
	a.dispatch(intent.Pin{Ref: rt.Ref, On: on})
}

func (a *App) askConfirm(inv keymap.Invocation, in intent.Intent, k i18n.Key, n int) {
	st := a.ist()
	st.confirming, st.confirm, st.confirmIn, st.confirmTo = true, inv, in, a.focus.pane
	a.keys.Reset()
	a.setMode(keymap.ModeConfirm)
	a.pump(svc.Out{Events: []event.Event{event.Notice{Source: noticeSource, Severity: event.SevWarn, Key: k, Args: []string{strconv.Itoa(n)}, TTL: errorTTL}}})
}

func (a *App) requestConfirmation(e event.ConfirmRequested) {
	var answer func(uint64, bool) svc.Out
	switch e.Source {
	case "settings":
		answer = a.set.Confirm
	case "persist":
		answer = a.per.Confirm
	default:
		return
	}
	st := a.ist()
	st.answer = func(yes bool) svc.Out { return answer(e.Token, yes) }
	st.confirming, st.confirmTo = true, a.focus.pane
	a.keys.Reset()
	a.setMode(keymap.ModeConfirm)
	a.pump(svc.Out{Events: []event.Event{event.Notice{Source: e.Source, Severity: event.SevWarn, Key: e.Key, Args: e.Args}}})
}

func (a *App) onConfirmKey(msg tea.KeyMsg) {
	st := a.ist()
	st.confirming = false
	a.setMode(a.baseMode())
	yes := !msg.Paste && !msg.Alt && msg.Type == tea.KeyRunes && len(msg.Runes) == 1 && msg.Runes[0] == 'y'
	inv, in := st.confirm, st.confirmIn
	st.confirm, st.confirmIn = keymap.Invocation{}, nil
	if answer := st.answer; answer != nil {
		st.answer = nil
		a.pump(answer(yes && a.focus.pane == st.confirmTo))
		return
	}
	if !yes || a.focus.pane != st.confirmTo {
		return
	}
	if in != nil {
		a.dispatch(in)
		return
	}
	if actor, _ := a.comps[a.focus.pane].(comp.Actor); actor != nil {
		if out := actor.Act(&a.env, inv); out.Handled {
			a.effect(out.Effect)
		}
	}
}

const (
	topicJumps     = "jumps"
	topicMarks     = "marks"
	topicRegisters = "registers"
)

func (a *App) openHelp(topic string) {
	st := a.ist()
	_, ctx := a.actor()
	if st.overlay {
		ctx = st.helpCtx
	}
	st.helpCtx = ctx
	if st.help == nil {
		st.help = help.New(&a.env)
	}
	st.help.Set(a.helpContent(topic, ctx))
	if st.overlay {
		return
	}
	st.overlay = true
	a.keys.Reset()
	a.setRegion(int(layout.RegOverlay), st.help)
	a.setMode(keymap.ModeOverlay)
	a.relayoutInput()
}

func (a *App) closeHelp() {
	st := a.ist()
	if !st.overlay {
		return
	}
	st.overlay = false
	a.keys.Reset()
	a.setRegion(int(layout.RegOverlay), nil)
	a.setMode(keymap.ModeNormal)
	a.relayoutInput()
}

func ctxName(c keymap.Context) i18n.Key {
	switch c {
	case keymap.CtxTree:
		return i18n.InputCtxTree
	case keymap.CtxList, keymap.CtxHero:
		return i18n.InputCtxList
	case keymap.CtxGrid:
		return i18n.InputCtxGrid
	case keymap.CtxQueue:
		return i18n.InputCtxQueue
	case keymap.CtxHistory:
		return i18n.InputCtxHistory
	case keymap.CtxLyrics:
		return i18n.InputCtxLyrics
	case keymap.CtxNowPlaying:
		return i18n.InputCtxNowPlaying
	case keymap.CtxSettings:
		return i18n.InputCtxSettings
	case keymap.CtxHelp:
		return i18n.InputCtxHelp
	}
	return i18n.InputCtxGeneral
}

func groupTitle(area uint8) i18n.Key {
	switch keymap.Action(area) << 8 {
	case keymap.ActDown &^ 0xff:
		return i18n.InputGroupMotions
	case keymap.ActHalfDown &^ 0xff:
		return i18n.InputGroupScrolling
	case keymap.ActFoldToggle &^ 0xff:
		return i18n.InputGroupFolds
	case keymap.ActPaneLeft &^ 0xff:
		return i18n.InputGroupPanes
	case keymap.ActOpen &^ 0xff:
		return i18n.InputGroupPages
	case keymap.ActSearchForward &^ 0xff:
		return i18n.InputGroupSearch
	case keymap.ActPlayPause &^ 0xff:
		return i18n.InputGroupPlayback
	case keymap.ActToggleShuffle &^ 0xff:
		return i18n.InputGroupToggles
	case keymap.ActPlayNext &^ 0xff:
		return i18n.InputGroupQueue
	case keymap.ActValuePrev &^ 0xff:
		return i18n.InputGroupSettings
	case keymap.ActConfirmYes &^ 0xff:
		return i18n.InputGroupConfirm
	}
	return i18n.InputGroupCommands
}

func (a *App) helpContent(topic string, ctx keymap.Context) help.Content {
	cat := a.env.Text
	st := a.ist()
	switch topic {
	case command.TopicCommands:
		g := help.Group{Title: cat.T(i18n.InputGroupCommands)}
		for _, c := range st.cmds.Commands() {
			g.Items = append(g.Items, help.Item{Keys: ":" + c.Short, Text: cat.T(c.Help)})
		}
		return help.Content{Title: cat.T(i18n.InputHelpCommandsTitle), Groups: []help.Group{g}}
	case command.TopicOptions:
		g := help.Group{Title: cat.T(i18n.InputHelpOptionsTitle)}
		for _, o := range st.cmds.Options() {
			keys := o.Name
			if o.Short != "" {
				keys += " " + o.Short
			}
			text := ""
			for i, v := range o.Values {
				if i > 0 {
					text += " | "
				}
				text += v
			}
			g.Items = append(g.Items, help.Item{Keys: keys, Text: text})
		}
		return help.Content{Title: cat.T(i18n.InputHelpOptionsTitle), Groups: []help.Group{g}}
	case topicJumps:
		return a.jumpsContent()
	case topicMarks:
		c, _ := a.marksContent(st.markFilter)
		return c
	case topicRegisters:
		c, _ := a.registersContent(st.markFilter)
		return c
	}
	return help.Content{Title: cat.F(i18n.InputHelpTitle, cat.T(ctxName(ctx))), Groups: a.keyGroups(ctx)}
}

type helpKey struct {
	act    keymap.Action
	keys   string
	weight int
}

func keyWeight(seq string) int {
	w := len(seq)
	for _, f := range strings.SplitAfter(seq, ">") {
		if i := strings.IndexByte(f, '<'); i >= 0 && !strings.HasPrefix(f[i:], "<C-") && f[i:] != "<lt>" {
			w += 100
		}
	}
	return w
}

func lightestPerAction(ks []helpKey, k helpKey) []helpKey {
	for i := range ks {
		if ks[i].act == k.act {
			if k.weight < ks[i].weight {
				ks[i] = k
			}
			return ks
		}
	}
	return append(ks, k)
}

func (a *App) keyGroups(ctx keymap.Context) []help.Group {
	cat := a.env.Text
	var groups []help.Group
	at := map[uint8]int{}
	type entry struct{ group, item int }
	seen := map[i18n.Key]entry{}
	keys := map[entry][]helpKey{}
	for _, b := range keymap.Bindings(a.keys.Table(), ctx, a.env.Caps) {
		if !b.Modes.Has(keymap.ModeNormal) {
			continue
		}
		e, ok := seen[b.Help]
		if !ok {
			area := b.Action.Area()
			gi, ok := at[area]
			if !ok {
				gi = len(groups)
				at[area] = gi
				groups = append(groups, help.Group{Title: cat.T(groupTitle(area))})
			}
			e = entry{gi, len(groups[gi].Items)}
			seen[b.Help] = e
			groups[gi].Items = append(groups[gi].Items, help.Item{Text: cat.T(b.Help)})
		}
		seq := keymap.SeqString(b.Seq)
		keys[e] = lightestPerAction(keys[e], helpKey{b.Action, seq, keyWeight(seq)})
	}
	for e, ks := range keys {
		slices.SortStableFunc(ks, func(x, y helpKey) int { return int(x.act) - int(y.act) })
		parts := make([]string, len(ks))
		for i, k := range ks {
			parts[i] = k.keys
		}
		groups[e.group].Items[e.item].Keys = strings.Join(parts, " ")
	}
	if g, ok := a.visualGroup(ctx); ok {
		groups = append(groups, g)
	}
	return groups
}

func (a *App) visualGroup(ctx keymap.Context) (help.Group, bool) {
	cat := a.env.Text
	g := help.Group{Title: cat.T(i18n.InputGroupVisual)}
	at := map[i18n.Key]int{}
	for _, b := range keymap.Bindings(a.keys.Table(), ctx, a.env.Caps) {
		if !b.Modes.Has(keymap.ModeVisual) || b.Action.Area() == keymap.ActDown.Area() || b.Action.Area() == keymap.ActHalfDown.Area() {
			continue
		}
		seq := keymap.SeqString(b.Seq)
		if i, ok := at[b.Help]; ok {
			g.Items[i].Keys += " " + seq
			continue
		}
		at[b.Help] = len(g.Items)
		g.Items = append(g.Items, help.Item{Text: cat.T(b.Help), Keys: seq})
	}
	return g, len(g.Items) > 0
}

func (a *App) jumpsContent() help.Content {
	cat := a.env.Text
	hist, pos := a.router.Jumps()
	g := help.Group{Title: cat.T(i18n.InputHelpJumpsTitle)}
	for i, rt := range hist {
		mark := strconv.Itoa(i - pos)
		if i == pos {
			mark = ">"
		}
		label := cat.T(a.router.title(rt.Page))
		if rt.Query != "" {
			label += " · " + rt.Query
		}
		g.Items = append(g.Items, help.Item{Keys: mark, Text: label})
	}
	return help.Content{Title: cat.T(i18n.InputHelpJumpsTitle), Groups: []help.Group{g}}
}
