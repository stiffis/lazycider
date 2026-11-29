package settingsvc

import (
	"context"
	"errors"
	"net/url"
	"strconv"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/clock"
	"github.com/stiffis/lazycider/internal/config"
	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/secret"
	"github.com/stiffis/lazycider/internal/svc"
	"github.com/stiffis/lazycider/internal/text"
)

const (
	SaveDebounce = 300 * time.Millisecond
	source       = "settings"
	tokenOption  = "token"
)

type saveDue struct{ rev uint64 }

func (saveDue) To() svc.ID { return svc.Settings }

type saveDone struct {
	rev uint64
	err error
}

func (saveDone) To() svc.ID { return svc.Settings }

type backendReady struct {
	gen uint64
	b   backend.Backend
	err error
}

func (backendReady) To() svc.ID { return svc.Settings }

type ConfirmAnswer struct {
	Token uint64
	Yes   bool
}

func (ConfirmAnswer) To() svc.ID { return svc.Settings }

type pending struct {
	token  uint64
	patch  config.Patch
	origin string
	rebind bool
}

type Engine struct {
	deps    Deps
	eff     *config.Effective
	gen     uint64
	cur     backend.Backend
	ask     pending
	tokens  uint64
	saveRev uint64
	saved   uint64
}

func NewEngine(d Deps) *Engine {
	if d.Ctx == nil {
		d.Ctx = context.Background()
	}
	if d.Clock == nil {
		d.Clock = clock.Real{}
	}
	if d.Store == nil {
		d.Store = config.OpenStore("", nil)
	}
	if d.Eff == nil {
		d.Eff = d.Store.Effective()
	}
	return &Engine{deps: d, eff: d.Eff}
}

func (e *Engine) Effective() *config.Effective { return e.eff }

func (e *Engine) ID() svc.ID { return svc.Settings }

func (e *Engine) Backend() backend.Backend { return e.cur }

func (e *Engine) SetInitialBackend(b backend.Backend) { e.cur = b }

func notice(sev event.Severity, key event.Notice, args ...string) event.Notice {
	key.Source, key.Severity, key.Args = source, sev, args
	return key
}

func (e *Engine) Announce() svc.Out {
	return svc.Out{Events: []event.Event{event.ConfigChanged{Eff: e.eff}, e.tokenEvent()}}
}

func (e *Engine) Start() svc.Out {
	evs := e.Announce().Events
	if e.deps.Secrets.Has(secret.ProblemExposed) {
		evs = append(evs, notice(event.SevWarn, event.Notice{Key: event.NoticeTokenExposed}))
	}
	if origin := baseOrigin(e.eff); e.withheld(origin) {
		evs = append(evs, e.request(pending{origin: origin, rebind: true}, hostOf(e.eff.Backend.Cider.APIBase)))
	}
	return svc.Out{Events: evs}
}

func (e *Engine) Stop() {
	e.gen++
	if e.cur != nil {
		_ = e.cur.Close()
		e.cur = nil
	}
}

func (e *Engine) Handle(m svc.Addressed) svc.Out {
	switch m := m.(type) {
	case saveDue:
		return e.onSaveDue(m)
	case saveDone:
		if m.err != nil {
			return svc.Out{Events: []event.Event{saveNotice(m.err)}}
		}
		e.saved = max(e.saved, m.rev)
	case backendReady:
		return e.onBackend(m)
	case ConfirmAnswer:
		return e.Confirm(m.Token, m.Yes)
	}
	return svc.Out{}
}

func (e *Engine) OnEvent(event.Event) svc.Out { return svc.Out{} }

func (e *Engine) tokenEvent() event.TokenChanged {
	ev := event.TokenChanged{Withheld: e.withheld(baseOrigin(e.eff))}
	switch e.deps.Secrets.Source() {
	case secret.SourceEnv:
		ev.Source = event.TokenEnv
	case secret.SourceEnvFile:
		ev.Source = event.TokenEnvFile
	case secret.SourceFile:
		ev.Source = event.TokenSecrets
	}
	return ev
}

func (e *Engine) withheld(origin string) bool {
	c := e.deps.Secrets.Cred()
	return c.Value.IsSet() && origin != "" && c.Origin != origin
}

func baseOrigin(eff *config.Effective) string {
	if eff == nil {
		return ""
	}
	raw := eff.Backend.Cider.APIBase
	if raw == "" {
		raw = secret.DefaultBase
	}
	o, _ := secret.NormalizeOrigin(raw)
	return o
}

func hostOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	h := u.Host
	for i := 0; i < len(h); i++ {
		if h[i] < 0x21 || h[i] >= 0x7f {
			return text.Clean(strconv.QuoteToASCII(h), 128)
		}
	}
	return text.Clean(h, 128)
}

func (e *Engine) request(p pending, host string) event.ConfirmRequested {
	e.tokens++
	p.token = e.tokens
	e.ask = p
	return event.ConfirmRequested{Source: source, Token: p.token, Key: event.NoticeConfirmSendToken, Args: []string{host}}
}

func (e *Engine) Pending() (uint64, bool) { return e.ask.token, e.ask.token != 0 }

func (e *Engine) Apply(p config.Patch) svc.Out {
	if p.Path == config.PathVersion && !p.Reset && p.Value == "" {
		return e.Announce()
	}
	if p.Path == config.PathCiderAPIBase {
		raw := secret.DefaultBase
		if !p.Reset {
			v, err := config.Validate(p.Path, p.Value, &e.eff.Settings)
			if err != nil {
				return svc.Out{Events: []event.Event{applyNotice(err)}}
			}
			raw = v
		}
		if origin, _ := secret.NormalizeOrigin(raw); e.withheld(origin) && e.eff.SourceOf(p.Path) != config.SourceEnv {
			return svc.Out{Events: []event.Event{e.request(pending{patch: p, origin: origin}, hostOf(raw))}}
		}
	}
	return e.commit(p)
}

func (e *Engine) Confirm(token uint64, yes bool) svc.Out {
	p := e.ask
	if token == 0 || p.token != token {
		return svc.Out{}
	}
	e.ask = pending{}
	if !yes {
		kept := hostOf(e.eff.Backend.Cider.APIBase)
		return svc.Out{Events: []event.Event{notice(event.SevInfo, event.Notice{Key: event.NoticeKeptBase}, kept)}}
	}
	if err := e.deps.Secrets.Rebind(p.origin); err != nil {
		return svc.Out{Events: []event.Event{saveNotice(err)}}
	}
	if p.rebind {
		return svc.Out{Cmd: e.rebuild(), Events: []event.Event{e.tokenEvent()}}
	}
	out := e.commit(p.patch)
	out.Events = append(out.Events, e.tokenEvent())
	return out
}

func applyNotice(err error) event.Notice {
	var lock *config.EnvLockError
	if errors.As(err, &lock) {
		return notice(event.SevError, event.Notice{Key: event.NoticeEnvLocked}, lock.Name)
	}
	var fe *config.FieldError
	if errors.As(err, &fe) {
		return notice(event.SevError, event.Notice{Key: event.NoticeInvalid}, fe.Path.String(), text.Clean(fe.Reason, 120))
	}
	return notice(event.SevError, event.Notice{Key: event.NoticeInvalid}, "", "")
}

func saveNotice(err error) event.Notice {
	if errors.Is(err, config.ErrReadOnly) || errors.Is(err, config.ErrRejected) {
		return notice(event.SevWarn, event.Notice{Key: event.NoticeReadOnly})
	}
	return notice(event.SevError, event.Notice{Key: event.NoticeSaveFailed})
}

func (e *Engine) commit(p config.Patch) svc.Out {
	next, areas, err := e.deps.Store.Apply(e.eff, p)
	if err != nil {
		return svc.Out{Events: []event.Event{applyNotice(err)}}
	}
	e.eff = next
	if areas == 0 {
		return svc.Out{}
	}
	out := svc.Out{Events: []event.Event{event.ConfigChanged{Areas: areas, Eff: next}}}
	cmds := []tea.Cmd{e.arm()}
	if areas.Has(config.AreaBackend) || areas.Has(config.AreaStorefront) {
		cmds = append(cmds, e.rebuild())
	}
	if areas.Has(config.AreaBackend) {
		out.Events = append(out.Events, e.tokenEvent())
	}
	out.Cmd = tea.Batch(cmds...)
	return out
}

func (e *Engine) arm() tea.Cmd {
	e.saveRev++
	rev := e.saveRev
	return tea.Tick(SaveDebounce, func(time.Time) tea.Msg { return saveDue{rev: rev} })
}

func (e *Engine) onSaveDue(m saveDue) svc.Out {
	if m.rev != e.saveRev || m.rev <= e.saved {
		return svc.Out{}
	}
	st, rev := e.deps.Store, m.rev
	return svc.Out{Cmd: func() tea.Msg { return saveDone{rev: rev, err: st.Save()} }}
}

func (e *Engine) Flush() svc.Out {
	if e.saveRev <= e.saved {
		return svc.Out{}
	}
	e.saved = e.saveRev
	if err := e.deps.Store.Save(); err != nil {
		return svc.Out{Events: []event.Event{saveNotice(err)}}
	}
	return svc.Out{}
}

func (e *Engine) SaveCount() uint64 { return e.saved }

func Options(eff *config.Effective) map[string]string {
	s := &eff.Settings
	switch s.Backend.Kind {
	case "mpd":
		return map[string]string{"address": s.Backend.MPD.Address, "musicDir": s.Backend.MPD.MusicDir}
	case "mpris":
		return map[string]string{"player": s.Backend.MPRIS.Player}
	}
	return map[string]string{
		"apiBase":     s.Backend.Cider.APIBase,
		"tokenHeader": config.Format(s, config.PathCiderTokenHeader),
		"storefront":  s.Backend.Cider.Storefront,
		"caFile":      s.Backend.Cider.CAFile,
	}
}

func SecretFor(store *secret.Store, origin string) func(string) (secret.Secret, error) {
	return func(name string) (secret.Secret, error) {
		if name != tokenOption {
			return secret.Secret{}, nil
		}
		return store.For(origin), nil
	}
}

func lookup(ds []backend.Descriptor, kind string) (backend.Descriptor, bool) {
	for _, d := range ds {
		if d.Kind == kind {
			return d, true
		}
	}
	return backend.Descriptor{}, false
}

func (e *Engine) rebuild() tea.Cmd {
	e.gen++
	gen, eff := e.gen, e.eff
	d, ok := lookup(e.deps.Backends, eff.Backend.Kind)
	if !ok || d.Open == nil {
		return func() tea.Msg { return backendReady{gen: gen, err: errNoBackend} }
	}
	opts := Options(eff)
	env := backend.Env{Secret: SecretFor(e.deps.Secrets, baseOrigin(eff)), Clock: e.deps.Clock}
	ctx := e.deps.Ctx
	return func() tea.Msg {
		b, err := d.Open(ctx, opts, env)
		return backendReady{gen: gen, b: b, err: err}
	}
}

var errNoBackend = errors.New("settingsvc: backend not in this build")

func (e *Engine) onBackend(m backendReady) svc.Out {
	if m.gen != e.gen {
		if m.b != nil {
			_ = m.b.Close()
		}
		return svc.Out{}
	}
	if m.err != nil || m.b == nil {
		key := event.NoticeDisconnected
		if errors.Is(m.err, errNoBackend) {
			key = event.NoticeBackendMissing
		}
		return svc.Out{Events: []event.Event{notice(event.SevError, event.Notice{Key: key}, e.eff.Backend.Kind)}}
	}
	old := e.cur
	e.cur = m.b
	info := m.b.Info()
	evs := []event.Event{
		event.BackendSwapped{B: m.b, Info: info},
		event.CapsChanged{Caps: m.b.Caps(), Backend: info.Kind},
		notice(event.SevSuccess, event.Notice{Key: event.NoticeBackendSwitched}, info.Name),
	}
	if old != nil {
		_ = old.Close()
	}
	return svc.Out{Events: evs}
}
