package mpd

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/secret"
)

const defaultTCP = "127.0.0.1:6600"

type endpoint struct {
	network string
	address string
	local   bool
}

func rejected(reason string) *backend.Error {
	return backend.NewError("mpd open", backend.KindRejectedConfig, 0, reason)
}

func splitHost(value string) (string, secret.Secret, error) {
	if !strings.HasPrefix(value, "/") && !strings.HasPrefix(value, "@") {
		if at := strings.LastIndexByte(value, '@'); at >= 0 {
			pass, err := secret.NewPassword(value[:at])
			if err != nil {
				return "", secret.Secret{}, rejected("invalid MPD password")
			}
			return value[at+1:], pass, nil
		}
	}
	return value, secret.Secret{}, nil
}

func endpoints(address string, allowRemote bool, getenv func(string) string) ([]endpoint, secret.Secret, error) {
	var password secret.Secret
	if address == "" {
		var err error
		address, password, err = splitHost(getenv("MPD_HOST"))
		if err != nil {
			return nil, password, err
		}
		if address == "" && password.IsSet() {
			return nil, secret.Secret{}, rejected("missing MPD host")
		}
	}
	if address == "" {
		var targets []endpoint
		if runtime := getenv("XDG_RUNTIME_DIR"); filepath.IsAbs(runtime) {
			targets = append(targets, endpoint{"unix", filepath.Join(runtime, "mpd", "socket"), true})
		}
		return append(targets, endpoint{"unix", "/run/mpd/socket", true}, endpoint{"tcp", defaultTCP, true}), password, nil
	}
	if strings.ContainsAny(address, "\r\n\x00") {
		return nil, secret.Secret{}, rejected("invalid MPD address")
	}
	if filepath.IsAbs(address) || strings.HasPrefix(address, "@") {
		return []endpoint{{"unix", address, true}}, password, nil
	}
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		host = strings.TrimPrefix(strings.TrimSuffix(address, "]"), "[")
		port = getenv("MPD_PORT")
		if port == "" {
			port = "6600"
		}
	}
	p, err := strconv.ParseUint(port, 10, 16)
	if err != nil || p == 0 || host == "" || strings.ContainsAny(host, "/@% \\[]") {
		return nil, secret.Secret{}, rejected("invalid MPD TCP address")
	}
	port = strconv.FormatUint(p, 10)
	if strings.EqualFold(strings.TrimSuffix(host, "."), "localhost") {
		return []endpoint{{"tcp", net.JoinHostPort("127.0.0.1", port), true}, {"tcp", net.JoinHostPort("::1", port), true}}, password, nil
	}
	addr, err := netip.ParseAddr(host)
	if err != nil && strings.Contains(host, ":") {
		return nil, secret.Secret{}, rejected("invalid MPD TCP address")
	}
	local := err == nil && addr.Unmap().IsLoopback()
	if !local && !allowRemote {
		return nil, secret.Secret{}, rejected("remote MPD requires confirmation")
	}
	return []endpoint{{"tcp", net.JoinHostPort(host, port), local}}, password, nil
}

func (m *client) dial(ctx context.Context) (*wire, error) {
	dialer := net.Dialer{Timeout: commandTimeout}
	var lastErr error
	for _, target := range m.targets {
		conn, err := dialer.DialContext(ctx, target.network, target.address)
		if err != nil {
			lastErr = err
			continue
		}
		w := newWire(conn)
		if err := w.hello(ctx); err != nil {
			w.Close()
			return nil, err
		}
		if err := m.authorize(ctx, w, target); err != nil {
			w.Close()
			return nil, err
		}
		return w, nil
	}
	return nil, lastErr
}

func (m *client) authorize(ctx context.Context, w *wire, target endpoint) error {
	if !m.password.IsSet() {
		return nil
	}
	if target.local {
		uid, err := peerUID(w.Conn)
		if err != nil || (uid != uint32(os.Geteuid()) && (!m.hasUID || uid != m.uid)) {
			return backend.NewError("mpd password", backend.KindAuth, 0, "peer owner could not be verified")
		}
	}
	if _, err := w.run(ctx, cmd("password", m.password.Reveal())); err != nil {
		var refused *ack
		if errors.As(err, &refused) {
			return backend.NewError("mpd password", backend.KindAuth, refused.code, "")
		}
		return m.failure(ctx, "mpd password", err)
	}
	return nil
}
