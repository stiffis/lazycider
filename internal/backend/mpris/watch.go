package mpris

import (
	"context"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/stiffis/lazycider/internal/music"
)

// Retain only a dirty bit. Signal payloads never enter the UI mailbox.
type signals struct {
	mu          sync.Mutex
	name, owner string
	ownerSeq    dbus.Sequence
	dirty       chan struct{}
}

func (s *signals) DeliverSignal(iface, member string, sig *dbus.Signal) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case iface == daemon && member == "NameOwnerChanged" && sig.Sender == daemon && sig.Path == "/org/freedesktop/DBus" && len(sig.Body) == 3:
		name, ok := sig.Body[0].(string)
		owner, valid := sig.Body[2].(string)
		if !ok || !valid || name != s.name {
			return
		}
		s.owner = owner
		s.ownerSeq = sig.Sequence
	case sig.Sender != "" && sig.Sender == s.owner && sig.Path == path:
		if !(iface == player && member == "Seeked") {
			if iface != props || member != "PropertiesChanged" || len(sig.Body) < 1 {
				return
			}
			name, ok := sig.Body[0].(string)
			if !ok || name != player {
				return
			}
		}
	default:
		return
	}
	select {
	case s.dirty <- struct{}{}:
	default:
	}
}

func (s *signals) subscribe(ctx context.Context, c *dbus.Conn, name string) error {
	s.mu.Lock()
	s.name = name
	s.mu.Unlock()
	for _, rule := range [][]dbus.MatchOption{
		{dbus.WithMatchSender(daemon), dbus.WithMatchInterface(daemon), dbus.WithMatchMember("NameOwnerChanged"), dbus.WithMatchArg(0, name)},
		{dbus.WithMatchSender(name), dbus.WithMatchObjectPath(path), dbus.WithMatchInterface(props), dbus.WithMatchMember("PropertiesChanged"), dbus.WithMatchArg(0, player)},
		{dbus.WithMatchSender(name), dbus.WithMatchObjectPath(path), dbus.WithMatchInterface(player), dbus.WithMatchMember("Seeked")},
	} {
		if err := c.AddMatchSignalContext(ctx, rule...); err != nil {
			return err
		}
	}
	var owner string
	reply := c.BusObject().CallWithContext(ctx, daemon+".GetNameOwner", 0, name)
	if err := reply.Store(&owner); err != nil {
		return err
	}
	s.mu.Lock()
	if reply.ResponseSequence >= s.ownerSeq {
		s.owner = owner
	}
	s.mu.Unlock()
	return nil
}

func (c *client) Watch(ctx context.Context) (<-chan music.Change, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return c.signals.watch(ctx, c.conn.Context()), nil
}

func (s *signals) watch(ctx, root context.Context) <-chan music.Change {
	out := make(chan music.Change, 1)
	out <- music.Change{Fields: music.FieldsAll}
	go func() {
		defer close(out)
		timer := time.NewTimer(100 * time.Millisecond)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-root.Done():
				return
			case <-s.dirty:
			}
			select {
			case <-ctx.Done():
				return
			case <-root.Done():
				return
			case <-timer.C:
			}
			select {
			case <-ctx.Done():
				return
			case <-root.Done():
				return
			case out <- music.Change{Fields: music.FieldsAll}:
			}
			timer.Reset(100 * time.Millisecond)
		}
	}()
	return out
}
