//go:build !linux

package mpd

import "net"

func peerUID(net.Conn) (uint32, error) { return 0, errResponse }
