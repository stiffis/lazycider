package mpd

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"sync"

	"github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/caps"
	"github.com/stiffis/lazycider/internal/clock"
	"github.com/stiffis/lazycider/internal/safefile"
	"github.com/stiffis/lazycider/internal/secret"
)

const kindName = "mpd"

type client struct {
	info     backend.Info
	targets  []endpoint
	password secret.Secret
	uid      uint32
	hasUID   bool
	clock    clock.Clock
	files    *safefile.Tree
	root     context.Context
	stop     context.CancelFunc
	gate     chan struct{}
	conn     *wire
	watches  sync.WaitGroup
	closeMu  sync.Mutex
	closed   bool
}

func Descriptor() backend.Descriptor {
	return backend.Descriptor{
		Kind: kindName, Name: "MPD", Static: (&client{}).Caps() | caps.Lyrics,
		Options: []backend.Option{
			{Key: "address", Kind: backend.OptString, Env: "MPD_HOST", Staged: true},
			{Key: "musicDir", Kind: backend.OptPath, Staged: true},
			{Key: "allowInsecureRemote", Kind: backend.OptBool, Staged: true},
			{Key: "mpdUID", Kind: backend.OptInt, Staged: true},
		},
		Open: open,
	}
}

func open(ctx context.Context, opts map[string]string, env backend.Env) (backend.Backend, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	allow := opts["allowInsecureRemote"] == "true" && opts["confirmRemote"] == "true"
	targets, password, err := endpoints(opts["address"], allow, os.Getenv)
	if err != nil {
		return nil, err
	}
	if env.Clock == nil {
		env.Clock = clock.Real{}
	}
	m := &client{
		info:    backend.Info{Kind: kindName, Name: "MPD", Endpoint: targets[0].address},
		targets: targets, password: password, clock: env.Clock, gate: make(chan struct{}, 1),
	}
	if raw := opts["mpdUID"]; raw != "" {
		uid, err := strconv.ParseUint(raw, 10, 32)
		if err != nil {
			return nil, rejected("invalid MPD peer UID")
		}
		m.uid, m.hasUID = uint32(uid), true
	}
	if root := opts["musicDir"]; root != "" {
		config, err := os.UserConfigDir()
		if err != nil || !filepath.IsAbs(root) || filepath.Clean(root) == string(filepath.Separator) || within(filepath.Join(config, "lazycider"), root) || within(root, filepath.Join(config, "lazycider")) {
			return nil, rejected("invalid MPD music directory")
		}
		m.files, err = safefile.OpenTree(root)
		if err != nil {
			return nil, rejected("cannot open MPD music directory")
		}
	}
	m.root, m.stop = context.WithCancel(context.Background())
	return m, nil
}

func within(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && filepath.IsLocal(rel)
}

func (m *client) Info() backend.Info { return m.info }

func (m *client) Facets() backend.Facets {
	f := backend.Facets{
		Player: m, Volume: m, Seeker: m, Modes: m, Starter: m, Enqueuer: m,
		Queue: m, QueueEd: m, Library: m, Sections: m, Catalog: m, Artwork: m, Watch: m,
	}
	if m.files != nil {
		f.Lyrics = m
	}
	return f
}

func (m *client) Caps() caps.Set { return m.Facets().Caps() &^ caps.EditorialPlaylists }

func (m *client) Close() error {
	m.closeMu.Lock()
	defer m.closeMu.Unlock()
	if m.closed {
		return nil
	}
	m.closed = true
	m.stop()
	m.watches.Wait()
	m.gate <- struct{}{}
	defer func() { <-m.gate }()
	m.disconnect()
	if m.files != nil {
		return m.files.Close()
	}
	return nil
}

func (m *client) joinedContext(ctx context.Context) (context.Context, func()) {
	ctx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(m.root, cancel)
	if m.root.Err() != nil {
		cancel()
	}
	return ctx, func() {
		stop()
		cancel()
	}
}

func (m *client) use(ctx context.Context, op string, call func(context.Context, *wire) error) error {
	ctx, done := m.joinedContext(ctx)
	defer done()
	select {
	case m.gate <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	defer func() { <-m.gate }()
	if err := ctx.Err(); err != nil {
		return err
	}
	if m.conn == nil {
		w, err := m.dial(ctx)
		if err != nil {
			return m.failure(ctx, op, err)
		}
		m.conn = w
	}
	err := call(ctx, m.conn)
	if err != nil {
		var refused *ack
		var typed *backend.Error
		if !errors.As(err, &refused) && !errors.As(err, &typed) && !errors.Is(err, errArgument) {
			m.disconnect()
		}
		return m.failure(ctx, op, err)
	}
	return nil
}

func (m *client) disconnect() {
	if m.conn != nil {
		_ = m.conn.Close()
		m.conn = nil
	}
}

func (m *client) request(ctx context.Context, commands ...command) ([]reply, error) {
	var replies []reply
	err := m.use(ctx, commands[0].name, func(ctx context.Context, w *wire) error {
		var err error
		replies, err = w.run(ctx, commands...)
		return err
	})
	return replies, err
}

func (m *client) send(ctx context.Context, commands ...command) error {
	_, err := m.request(ctx, commands...)
	return err
}

var _ backend.Backend = (*client)(nil)
