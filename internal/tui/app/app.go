package app

import (
	"context"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/stiffis/lazycider/internal/caps"
	"github.com/stiffis/lazycider/internal/clock"
	"github.com/stiffis/lazycider/internal/config"
	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/i18n"
	"github.com/stiffis/lazycider/internal/intent"
	"github.com/stiffis/lazycider/internal/svc"
	"github.com/stiffis/lazycider/internal/svc/artsvc"
	"github.com/stiffis/lazycider/internal/svc/catalog"
	"github.com/stiffis/lazycider/internal/svc/library"
	"github.com/stiffis/lazycider/internal/svc/lyricsvc"
	"github.com/stiffis/lazycider/internal/svc/persistsvc"
	"github.com/stiffis/lazycider/internal/svc/playback"
	"github.com/stiffis/lazycider/internal/svc/settingsvc"
	"github.com/stiffis/lazycider/internal/term/probe"
	"github.com/stiffis/lazycider/internal/tui/comp"
	"github.com/stiffis/lazycider/internal/tui/comp/bottombar"
	"github.com/stiffis/lazycider/internal/tui/comp/cover"
	"github.com/stiffis/lazycider/internal/tui/comp/lyrics"
	"github.com/stiffis/lazycider/internal/tui/comp/navbar"
	"github.com/stiffis/lazycider/internal/tui/comp/sidebar"
	"github.com/stiffis/lazycider/internal/tui/comp/statusline"
	"github.com/stiffis/lazycider/internal/tui/comp/transport"
	"github.com/stiffis/lazycider/internal/tui/comp/upnext"
	"github.com/stiffis/lazycider/internal/tui/pages"
	"github.com/stiffis/lazycider/internal/ui/keymap"
	"github.com/stiffis/lazycider/internal/ui/layout"
	"github.com/stiffis/lazycider/internal/ui/lineinput"
	"github.com/stiffis/lazycider/internal/ui/memo"
	"github.com/stiffis/lazycider/internal/ui/theme"
)

const (
	regHidden   = int(layout.RegionCount)
	regionSlots = regHidden + 1
	laneCap     = 16
	undoSteps   = 50
)

type App struct {
	deps     Deps
	env      comp.Env
	size     layout.Size
	lay      layout.Layout
	lopts    layout.Options
	mode     keymap.Mode
	prompt   promptKind
	focus    focusState
	keys     *keymap.Resolver
	input    *lineinput.Model
	router   *Router
	undo     *Undo
	comps    [regionSlots]comp.Component
	memo     [layout.RegionCount]memo.Lines
	right    intent.RightMode
	rightIn  intent.RightMode
	subs     [event.KindCount]uint16
	svcSubs  [event.KindCount][]svc.ID
	svcs     [svc.Count]svc.Service
	queue    []event.Event
	pumping  bool
	cmds     []tea.Cmd
	frame    *memo.Frame
	clock    frameClock
	ctx      context.Context
	cancel   context.CancelFunc
	play     *playback.Service
	lib      *library.Engine
	cat      *catalog.Engine
	lyr      *lyricsvc.Engine
	art      *artsvc.Engine
	set      *settingsvc.Engine
	per      *persistsvc.Engine
	unfocus  bool
	loaded   bool
	quitting bool
	closed   bool
}

type Model struct{ a *App }

func New(d Deps) Model {
	if d.Clock == nil {
		d.Clock = clock.Real{}
	}
	if d.Config == nil {
		d.Config = config.Defaults()
	}
	a := &App{deps: d}
	var have caps.Set
	if d.Backend != nil {
		have = d.Backend.Caps()
	}
	a.ctx, a.cancel = context.WithCancel(context.Background())
	table := keymap.DefaultVim()
	a.env = comp.Env{
		Theme: theme.Compile(themeSpec(d.Config, d.Probe), d.Profile),
		Text:  i18n.Load(language(d.Config)),
		Caps:  have,
		Hints: keymap.NewHints(table),
		Img:   d.Image,
		Clock: d.Clock,
		Rev:   1,
	}
	a.keys = keymap.NewResolver(table, keyOptions(d.Config))
	a.input = lineinput.New()

	a.play = playback.New(d.Backend, playback.Options{Profile: playback.Normal(), Clock: d.Clock, Rand: d.Rand, LaneCap: laneCap})
	a.lib = library.NewEngine(library.Deps{Ctx: a.ctx, Backend: d.Backend, Clock: d.Clock})
	a.cat = catalog.NewEngine(catalog.Deps{Ctx: a.ctx, Backend: d.Backend, Clock: d.Clock})
	a.lyr = lyricsvc.NewEngine(lyricsvc.Deps{Ctx: a.ctx, Chain: d.Lyrics, Clock: d.Clock})
	a.art = artsvc.NewEngine(artsvc.Deps{Ctx: a.ctx, Store: d.Artwork, Backend: d.Backend})
	a.set = settingsvc.NewEngine(settingsvc.Deps{Ctx: a.ctx, Eff: d.Config, Store: d.Store, Secrets: d.Secrets, Backends: d.Backends, Clock: d.Clock})
	a.set.SetInitialBackend(d.Backend)
	a.per = persistsvc.NewEngine(persistsvc.Deps{Ctx: a.ctx, Store: d.State})
	a.per.OnQuitFlush(a.set.Flush)
	for _, s := range []svc.Service{a.play, a.lib, a.cat, a.lyr, a.art, a.set, a.per} {
		a.svcs[s.ID()] = s
	}
	a.wireServices()

	a.comps[layout.RegTransport] = transport.New(&a.env)
	a.comps[layout.RegNavbar] = navbar.New(&a.env)
	a.comps[layout.RegSidebar] = sidebar.New(&a.env)
	a.comps[layout.RegCover] = cover.New(&a.env)
	a.comps[layout.RegBottombar] = bottombar.New(&a.env)
	a.comps[layout.RegStatusline] = statusline.New(&a.env)
	a.right, a.rightIn = intent.RightUpNext, intent.RightUpNext
	a.comps[layout.RegRight] = upnext.New(&a.env)
	a.comps[regHidden] = lyrics.New(&a.env)
	a.router = newRouter(pages.Registry(), pages.Deps{Env: &a.env, Clock: d.Clock})
	_, a.comps[layout.RegPage] = a.router.Current()
	a.comps[layout.RegOverlay] = nil
	a.focus = focusState{pane: layout.RegPage}
	a.rebuildSubs()

	a.undo = newUndo(undoSteps)
	a.frame = memo.NewFrame()
	a.lopts = a.layoutOptions()
	return Model{a}
}

func (m Model) Init() tea.Cmd { return m.a.boot() }

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	a := m.a
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch {
		case msg.Type == tea.KeyCtrlC:
			if !a.quitting {
				a.dispatch(intent.Quit{Save: true})
			}
		case a.quitting, !a.loaded:
		default:
			a.cmds = append(a.cmds, a.onKey(msg))
		}
	case tea.WindowSizeMsg:
		a.size = layout.Size{W: max(msg.Width, 0), H: max(msg.Height, 0)}
		a.relayout()
	case tea.FocusMsg:
		a.setTermFocus(true)
	case tea.BlurMsg:
		a.setTermFocus(false)
	case probe.SchemeChanged:
		if msg.Dark != a.deps.Probe.Dark {
			a.deps.Probe.Dark = msg.Dark
			a.deps.Probe.HasBG, a.deps.Probe.HasFG, a.deps.Probe.PaletteMask = false, false, 0
			a.applyAreas(config.AreaSet(config.AreaTheme), a.deps.Config)
		}
	case frameMsg:
		a.onFrame(time.Time(msg))
	case bootMsg:
		a.pump(svc.Out{Events: []event.Event{event.StateLoaded{}}})
	case svc.Addressed:
		a.onService(msg)
	}
	return m, a.flush()
}

func (m Model) View() string { return m.a.compose() }

func (m Model) Close() {
	a := m.a
	if a.closed {
		return
	}
	a.closed = true
	a.cancel()
	for _, service := range a.svcs {
		if service != nil {
			service.Stop()
		}
	}
}

func (a *App) flush() tea.Cmd {
	timer := a.rearmClock()
	if len(a.cmds) == 0 {
		return timer
	}
	if timer != nil {
		a.cmds = append(a.cmds, timer)
	}
	var cmd tea.Cmd
	if len(a.cmds) == 1 {
		cmd = a.cmds[0]
	} else {
		cmd = tea.Batch(a.cmds...)
	}
	clear(a.cmds)
	a.cmds = a.cmds[:0]
	return cmd
}

func (a *App) root(ev event.Event) {
	switch e := ev.(type) {
	case event.StateLoaded:
		a.onLoaded(e)
	case event.StateSaved:
		if e.Quit && e.Err == nil {
			a.quitting = true
			a.cmds = append(a.cmds, a.quitCmd())
		}
	case event.ConfigChanged:
		a.onConfig(e)
	case event.ConfirmRequested:
		a.requestConfirmation(e)
	case event.BackendSwapped:
		a.deps.Backend = e.B
	case event.CapsChanged:
		a.setCaps(e.Caps)
	case event.ControlDone:
		a.settleUndo(e.Action, false)
	case event.ControlFailed:
		a.settleUndo(e.Action, true)
	}
}

func (a *App) setCaps(have caps.Set) {
	if a.env.Caps == have {
		return
	}
	a.env.Caps = have
	a.env.Rev++
	a.relayout()
}

func (a *App) rebuildSubs() {
	a.subs = [event.KindCount]uint16{}
	for r := range a.comps {
		a.subscribe(r, a.comps[r])
	}
}

func (a *App) subscribe(r int, c comp.Component) {
	s, ok := c.(comp.Subscriber)
	if !ok {
		return
	}
	for _, k := range s.Kinds() {
		if k < event.KindCount {
			a.subs[k] |= 1 << r
		}
	}
}

func (a *App) setRegion(r int, c comp.Component) {
	bit := uint16(1) << r
	for k := range a.subs {
		a.subs[k] &^= bit
	}
	a.comps[r] = c
	a.subscribe(r, c)
	if r < int(layout.RegionCount) {
		a.memo[r].Reset()
	}
}

func (a *App) setTermFocus(on bool) {
	a.unfocus = !on
	a.pump(a.play.SetVisibility(a.visibility()))
}

func (a *App) visibility() playback.Visibility {
	return playback.Visibility{Queue: a.right == intent.RightUpNext, Lyrics: a.right == intent.RightLyrics, TermFocus: !a.unfocus}
}
