//go:build linux

package mpd

import (
	"bufio"
	"encoding/binary"
	"io"
	"net"
	"strconv"
	"strings"
	"syscall"

	"github.com/stiffis/lazycider/internal/safefile"
)

func peerUID(conn net.Conn) (uint32, error) {
	switch c := conn.(type) {
	case *net.UnixConn:
		raw, err := c.SyscallConn()
		if err != nil {
			return 0, err
		}
		var cred *syscall.Ucred
		var peerErr error
		if err := raw.Control(func(fd uintptr) {
			cred, peerErr = syscall.GetsockoptUcred(int(fd), syscall.SOL_SOCKET, syscall.SO_PEERCRED)
		}); err != nil {
			return 0, err
		}
		if peerErr != nil {
			return 0, peerErr
		}
		return cred.Uid, nil
	case *net.TCPConn:
		return tcpPeerUID(c.RemoteAddr().(*net.TCPAddr), c.LocalAddr().(*net.TCPAddr))
	}
	return 0, errResponse
}

func procAddress(addr *net.TCPAddr, v6 bool) string {
	ip := addr.IP.To4()
	if v6 {
		ip = addr.IP.To16()
	}
	if ip == nil {
		return ""
	}
	var out strings.Builder
	pad := func(value uint64, size int) {
		hex := strconv.FormatUint(value, 16)
		out.WriteString(strings.Repeat("0", size-len(hex)))
		out.WriteString(hex)
	}
	for i := 0; i < len(ip); i += 4 {
		pad(uint64(binary.NativeEndian.Uint32(ip[i:])), 8)
	}
	out.WriteByte(':')
	pad(uint64(addr.Port), 4)
	return out.String()
}

func tcpPeerUID(server, client *net.TCPAddr) (uint32, error) {
	if !server.IP.IsLoopback() || !client.IP.IsLoopback() {
		return 0, errResponse
	}
	tree, err := safefile.OpenTree("/proc/net")
	if err != nil {
		return 0, err
	}
	defer tree.Close()
	for _, name := range []string{"tcp", "tcp6"} {
		local, remote := procAddress(server, name == "tcp6"), procAddress(client, name == "tcp6")
		if local == "" || remote == "" {
			continue
		}
		f, _, err := tree.OpenRegular(name, maxReply, false)
		if err != nil {
			continue
		}
		s := bufio.NewScanner(io.LimitReader(f, maxReply))
		for s.Scan() {
			columns := strings.Fields(s.Text())
			if len(columns) > 7 && columns[3] == "01" && strings.EqualFold(columns[1], local) && strings.EqualFold(columns[2], remote) {
				uid, err := strconv.ParseUint(columns[7], 10, 32)
				_ = f.Close()
				return uint32(uid), err
			}
		}
		_ = f.Close()
	}
	return 0, errResponse
}
