package mpris

import (
	"context"
	"errors"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/caps"
	"github.com/stiffis/lazycider/internal/clock"
)

const (
	prefix  = "org.mpris.MediaPlayer2."
	player  = "org.mpris.MediaPlayer2.Player"
	path    = dbus.ObjectPath("/org/mpris/MediaPlayer2")
	props   = "org.freedesktop.DBus.Properties"
	daemon  = "org.freedesktop.DBus"
	timeout = 500 * time.Millisecond
)

var playerName = regexp.MustCompile(`^org\.mpris\.MediaPlayer2\.[A-Za-z0-9._-]{1,128}$`)

type client struct {
	conn   *dbus.Conn
	name   string
	object interface {
		CallWithContext(context.Context, string, dbus.Flags, ...any) *dbus.Call
	}
	clock   clock.Clock
	volume  chan struct{}
	modes   caps.Set
	facets  backend.Facets
	signals *signals
}

func Descriptor() backend.Descriptor {
	return backend.Descriptor{
		Kind: "mpris", Name: "MPRIS",
		Static:  caps.Volume | caps.Seek | caps.Shuffle | caps.Repeat | caps.Watch | caps.Lyrics,
		Options: []backend.Option{{Key: "player", Kind: backend.OptString, Staged: true}},
		Open:    open,
	}
}

func open(ctx context.Context, opts map[string]string, env backend.Env) (backend.Backend, error) {
	name := opts["player"]
	if name != "" && !strings.HasPrefix(name, prefix) {
		name = prefix + name
	}
	if name != "" && !playerName.MatchString(name) {
		return nil, backend.NewError("player", backend.KindRejectedConfig, 0, "invalid MPRIS name")
	}
	sig := &signals{dirty: make(chan struct{}, 1)}
	conn, err := session(ctx, sig)
	if err != nil {
		return nil, failure("session bus", err)
	}
	success := false
	defer func() {
		if !success {
			conn.Close()
		}
	}()
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	if name == "" {
		var names []string
		err = conn.BusObject().CallWithContext(ctx, daemon+".ListNames", 0).Store(&names)
		if err != nil {
			return nil, failure("list players", err)
		}
		sort.Strings(names)
		for _, n := range names {
			if playerName.MatchString(n) {
				name = n
				break
			}
		}
		if name == "" {
			return nil, backend.NewError("list players", backend.KindNotFound, 0, "open an MPRIS player first")
		}
	}
	if env.Clock == nil {
		env.Clock = clock.Real{}
	}
	c := &client{conn: conn, name: name, object: conn.Object(name, path), volume: make(chan struct{}, 1), clock: env.Clock, signals: sig}
	if err := sig.subscribe(ctx, conn, name); err != nil {
		return nil, failure("watch player", err)
	}
	properties, err := c.properties(ctx)
	if err != nil {
		return nil, err
	}
	c.facets = backend.Facets{Player: c, Watch: c, Lyrics: c}
	if control, _ := value[bool](properties, "CanControl"); control {
		if _, ok := value[float64](properties, "Volume"); ok {
			c.facets.Volume = c
		}
		if seek, _ := value[bool](properties, "CanSeek"); seek {
			c.facets.Seeker = c
		}
		if _, ok := value[bool](properties, "Shuffle"); ok {
			c.modes |= caps.Shuffle
		}
		if _, ok := value[string](properties, "LoopStatus"); ok {
			c.modes |= caps.Repeat
		}
		if c.modes != 0 {
			c.facets.Modes = c
		}
	}
	success = true
	return c, nil
}

// Only dial Unix transports from the desktop session. Autolaunch can execute a helper.
func session(ctx context.Context, s *signals) (*dbus.Conn, error) {
	address := os.Getenv("DBUS_SESSION_BUS_ADDRESS")
	if address == "" {
		dir := os.Getenv("XDG_RUNTIME_DIR")
		if !filepath.IsAbs(dir) {
			return nil, backend.ErrDisconnected
		}
		address = "unix:path=" + filepath.Join(dir, "bus")
	}
	var socket string
	for _, addr := range strings.Split(address, ";") {
		rest, ok := strings.CutPrefix(addr, "unix:")
		if !ok {
			continue
		}
		for _, pair := range strings.Split(rest, ",") {
			key, val, _ := strings.Cut(pair, "=")
			val, err := url.PathUnescape(val)
			if err != nil || strings.ContainsRune(val, 0) {
				continue
			}
			if key == "path" && filepath.IsAbs(val) {
				socket = val
				break
			}
			if key == "abstract" && val != "" {
				socket = "@" + val
				break
			}
		}
		if socket != "" {
			break
		}
	}
	if socket == "" {
		return nil, backend.ErrDisconnected
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var dial net.Dialer
	raw, err := dial.DialContext(ctx, "unix", socket)
	if err != nil {
		return nil, err
	}
	until, _ := ctx.Deadline()
	if err := raw.SetDeadline(until); err != nil {
		raw.Close()
		return nil, err
	}
	conn, err := dbus.NewConn(raw, dbus.WithSignalHandler(s))
	if err != nil {
		raw.Close()
		return nil, err
	}
	if err := conn.Auth(nil); err != nil {
		conn.Close()
		return nil, err
	}
	if err := conn.Hello(); err != nil {
		conn.Close()
		return nil, err
	}
	if err = raw.SetDeadline(time.Time{}); err != nil {
		conn.Close()
		return nil, err
	}
	return conn, nil
}

func (c *client) Info() backend.Info {
	return backend.Info{Kind: "mpris", Name: strings.TrimPrefix(c.name, prefix), Endpoint: c.name}
}

func (c *client) Facets() backend.Facets { return c.facets }

func (c *client) Caps() caps.Set {
	return c.facets.Caps()&^(caps.Quality|caps.Shuffle|caps.Repeat) | c.modes
}

func (c *client) Close() error {
	if c.conn != nil {
		return c.conn.Close()
	}
	return nil
}

func failure(op string, err error) error {
	if err == nil {
		return nil
	}
	var be *backend.Error
	if errors.As(err, &be) {
		return be
	}
	if errors.Is(err, context.Canceled) {
		return context.Canceled
	}
	kind := backend.KindUnreachable
	var de dbus.Error
	if errors.Is(err, context.DeadlineExceeded) {
		kind = backend.KindTimeout
	} else if errors.As(err, &de) {
		switch strings.TrimPrefix(de.Name, daemon+".Error.") {
		case "AccessDenied", "AuthFailed":
			kind = backend.KindAuth
		case "ServiceUnknown", "NameHasNoOwner", "Disconnected":
			kind = backend.KindUnreachable
		case "NoReply", "Timeout":
			kind = backend.KindTimeout
		case "UnknownMethod", "NotSupported", "PropertyReadOnly":
			kind = backend.KindUnsupported
		case "LimitsExceeded":
			kind = backend.KindRateLimited
		default:
			kind = backend.KindProtocol
		}
	}
	return backend.NewError(op, kind, 0, "")
}

func (c *client) invoke(ctx context.Context, method string, args ...any) ([]any, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return nil, failure(method, err)
	}
	reply := c.object.CallWithContext(ctx, method, dbus.FlagNoAutoStart, args...)
	return reply.Body, failure(method, reply.Err)
}

func (c *client) command(ctx context.Context, method string, args ...any) error {
	_, err := c.invoke(ctx, method, args...)
	return err
}

func (c *client) properties(ctx context.Context) (map[string]dbus.Variant, error) {
	body, err := c.invoke(ctx, props+".GetAll", player)
	if err != nil {
		return nil, err
	}
	if len(body) == 1 {
		if properties, ok := body[0].(map[string]dbus.Variant); ok {
			return properties, nil
		}
	}
	return nil, backend.NewError("properties", backend.KindProtocol, 0, "invalid property dictionary")
}

func (c *client) PlayPause(ctx context.Context) error { return c.command(ctx, player+".PlayPause") }

func (c *client) Next(ctx context.Context) error { return c.command(ctx, player+".Next") }

func (c *client) Previous(ctx context.Context) error { return c.command(ctx, player+".Previous") }
