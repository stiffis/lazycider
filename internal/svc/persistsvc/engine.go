package persistsvc

import (
	"context"
	"errors"
	"io/fs"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/persist"
	"github.com/stiffis/lazycider/internal/svc"
)

const source = "persist"

type loaded struct {
	st  persist.State
	err error
}

func (loaded) To() svc.ID { return svc.Persist }

type saved struct {
	quit bool
	err  error
}

func (saved) To() svc.ID { return svc.Persist }

type ConfirmAnswer struct {
	Token uint64
	Yes   bool
}

func (ConfirmAnswer) To() svc.ID { return svc.Persist }

type Engine struct {
	deps    Deps
	gate    persist.Gate
	snap    persist.Snapshot
	writer  *persist.Writer
	booted  bool
	ask     uint64
	tokens  uint64
	flushed func() svc.Out
	now     func() time.Time
}

func NewEngine(d Deps) *Engine {
	if d.Ctx == nil {
		d.Ctx = context.Background()
	}
	return &Engine{deps: d, writer: &persist.Writer{}, now: time.Now}
}

func (e *Engine) OnQuitFlush(f func() svc.Out) { e.flushed = f }

func (e *Engine) Gate() persist.Gate { return e.gate }

func (e *Engine) Snapshot() persist.Snapshot { return e.snap }

func (e *Engine) ID() svc.ID { return svc.Persist }

func (e *Engine) SetBackendKind(kind string) {
	previous := e.snap.BackendKind
	if previous == "" {
		previous = "cider" // Sessions written before backend selection used Cider.
	}
	if previous != kind {
		e.snap.State = persist.State{}
		e.snap.Pins = nil
		e.gate.ContextReady = true
	}
	e.snap.BackendKind = kind
}

func (e *Engine) Start() svc.Out { return svc.Out{} }

func (e *Engine) Stop() {}

func (e *Engine) Load() svc.Out {
	st := e.deps.Store
	if st == nil {
		return svc.Out{Events: []event.Event{e.finish(persist.State{}, fs.ErrNotExist)}}
	}
	return svc.Out{Cmd: func() tea.Msg {
		s, err := st.Load()
		return loaded{st: s, err: err}
	}}
}

func notice(sev event.Severity, n event.Notice) event.Notice {
	n.Source, n.Severity = source, sev
	return n
}

func (e *Engine) finish(st persist.State, err error) event.Event {
	e.booted = true
	switch {
	case err == nil:
		e.snap = persist.SnapshotOf(st)
		e.gate = persist.Gate{Loaded: true, ContextReady: true}
		return event.StateLoaded{Snapshot: e.snap}
	case errors.Is(err, fs.ErrNotExist):
		e.gate = persist.Gate{Loaded: true, ContextReady: true}
		return event.StateLoaded{}
	}
	e.gate = persist.Gate{Loaded: true, Failed: true, ContextReady: true}
	return event.StateLoaded{Err: err}
}

func (e *Engine) onLoaded(m loaded) svc.Out {
	if e.booted {
		return svc.Out{}
	}
	evs := []event.Event{e.finish(m.st, m.err)}
	switch {
	case m.err == nil, errors.Is(m.err, fs.ErrNotExist):
	case persist.IsNewer(m.err):
		evs = append(evs, notice(event.SevWarn, event.Notice{Key: event.NoticeStateNewer}))
	case errors.Is(m.err, persist.ErrRejected):
		e.tokens++
		e.ask = e.tokens
		evs = append(evs, event.ConfirmRequested{Source: source, Token: e.ask, Key: event.NoticeStateReplace})
	default:
		evs = append(evs, notice(event.SevWarn, event.Notice{Key: event.NoticeStateUnsafe}))
	}
	return svc.Out{Events: evs}
}

func (e *Engine) Confirm(token uint64, yes bool) svc.Out {
	if token == 0 || token != e.ask {
		return svc.Out{}
	}
	e.ask = 0
	if !yes || e.deps.Store == nil {
		return svc.Out{}
	}
	if err := e.deps.Store.Reject(); err != nil {
		return svc.Out{Events: []event.Event{notice(event.SevError, event.Notice{Key: event.NoticeStateSaveFailed})}}
	}
	e.gate.Failed = false
	return svc.Out{}
}

func (e *Engine) OnEvent(ev event.Event) svc.Out {
	switch ev := ev.(type) {
	case event.ContextChanged:
		c := ev.Ctx
		e.gate.ContextReady = c.Ready
		if !c.Ready {
			return svc.Out{}
		}
		e.snap.State.ActivePlaylistID = strings.TrimSpace(c.Ref.ID)
		e.snap.State.ActivePlaylistName = strings.TrimSpace(c.Name)
		e.snap.State.ContextTrackIDs = append(e.snap.State.ContextTrackIDs[:0:0], c.IDs...)
		e.snap.State.CenterSelected = max(c.Cursor, 0)
	case event.TrackChanged:
		if id := strings.TrimSpace(ev.To.ID); id != "" {
			e.snap.State.CurrentTrackID = id
		}
	case event.PinsChanged:
		e.snap.Pins = e.snap.Pins[:0:0]
		e.snap.PinMarks = e.snap.PinMarks[:0:0]
		for i, it := range ev.Pins {
			e.snap.Pins = append(e.snap.Pins, it.Ref)
			var mark rune
			if i < len(ev.Marks) {
				mark = ev.Marks[i]
			}
			e.snap.PinMarks = append(e.snap.PinMarks, mark)
		}
	case event.BackendSwapped:
		e.SetBackendKind(ev.Info.Kind)
	}
	return svc.Out{}
}

func (e *Engine) SetUI(ui persist.UI) { e.snap.UI = ui }

func (e *Engine) Handle(m svc.Addressed) svc.Out {
	switch m := m.(type) {
	case loaded:
		return e.onLoaded(m)
	case saved:
		return e.onSaved(m)
	case ConfirmAnswer:
		return e.Confirm(m.Token, m.Yes)
	}
	return svc.Out{}
}

func (e *Engine) save(quit bool) tea.Cmd {
	st, store, w := e.snap.Encode(), e.deps.Store, e.writer
	st.SavedAt = e.now().UTC().Format(time.RFC3339)
	rev := w.Issue()
	return func() tea.Msg {
		err := w.Run(rev, func() error { return store.Save(st) })
		return saved{quit: quit, err: err}
	}
}

func (e *Engine) Save() svc.Out {
	if e.deps.Store == nil || !e.gate.Allows() {
		return svc.Out{}
	}
	return svc.Out{Cmd: e.save(false)}
}

func (e *Engine) SaveAndQuit() svc.Out {
	var out svc.Out
	if e.flushed != nil {
		out = e.flushed()
	}
	if e.deps.Store == nil || !e.gate.Allows() {
		out.Events = append(out.Events, event.StateSaved{Quit: true})
		return out
	}
	out.Cmd = tea.Batch(out.Cmd, e.save(true))
	return out
}

func (e *Engine) onSaved(m saved) svc.Out {
	evs := []event.Event{event.StateSaved{Quit: m.quit, Err: m.err}}
	if m.err != nil {
		evs = append(evs, notice(event.SevError, event.Notice{Key: event.NoticeStateSaveFailed}))
	}
	return svc.Out{Events: evs}
}
