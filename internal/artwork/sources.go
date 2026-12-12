package artwork

import (
	"bytes"
	"context"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/httpx"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/safefile"
)

func isPublic(addr netip.Addr) bool {
	addr = addr.Unmap()
	if !addr.IsGlobalUnicast() || addr.IsPrivate() {
		return false
	}
	for _, private := range [...]netip.Prefix{
		netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"),
		netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("198.18.0.0/15"),
		netip.MustParsePrefix("240.0.0.0/4"), netip.MustParsePrefix("64:ff9b::/96"),
	} {
		if private.Contains(addr) {
			return false
		}
	}
	return true
}

func denyPrivate(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return ErrSource
	}
	addr, err := netip.ParseAddr(host)
	if err != nil || !isPublic(addr) {
		return ErrSource
	}
	return nil
}

func publicURL(u *url.URL) bool {
	if u == nil || u.Hostname() == "" || u.User != nil || u.Opaque != "" || (u.Scheme != "https" && u.Scheme != "http") {
		return false
	}
	if port := u.Port(); port != "" && port != "80" && port != "443" {
		return false
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if addr, err := netip.ParseAddr(host); err == nil {
		return isPublic(addr)
	}
	return host != "localhost" && !strings.HasSuffix(host, ".localhost")
}

func artworkHost(kind, host string) bool {
	return kind != "cider" || strings.HasSuffix(strings.TrimSuffix(strings.ToLower(host), "."), ".mzstatic.com")
}

func originOf(u *url.URL) string {
	port := u.Port()
	if port == "" {
		port = "80"
		if u.Scheme == "https" {
			port = "443"
		}
	}
	return u.Scheme + "://" + net.JoinHostPort(strings.ToLower(u.Hostname()), port)
}

func loopbackSource(u *url.URL, endpoint string) bool {
	return u != nil && u.User == nil && u.Opaque == "" && endpoint != "" && originOf(u) == endpoint
}

func allowedSource(u *url.URL, ref music.ArtworkRef, endpoint string) bool {
	if ref.Origin == music.ArtBackend && ref.Backend == "cider" {
		return loopbackSource(u, endpoint) || (publicURL(u) && u.Scheme == "https" && artworkHost(ref.Backend, u.Hostname()))
	}
	return publicURL(u)
}

func loopbackClient(rt http.RoundTripper) (*http.Client, error) {
	return httpx.NewClient(httpx.Opts{
		Timeout: 12 * time.Second, Transport: rt, NoProxy: true,
		DialControl: func(_, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil || !httpx.IsLoopbackHost(host) {
				return ErrSource
			}
			return nil
		},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) > 3 || len(via) == 0 || !loopbackSource(req.URL, originOf(via[0].URL)) {
				return ErrSource
			}
			return nil
		},
	})
}

func artClient(rt http.RoundTripper, kind string, budget *hostBudget) (*http.Client, error) {
	return httpx.NewClient(httpx.Opts{
		Timeout: 12 * time.Second, Transport: rt, NoProxy: true, DialControl: denyPrivate,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) > 3 || !publicURL(req.URL) || !artworkHost(kind, req.URL.Hostname()) || (len(via) > 0 && via[len(via)-1].URL.Scheme == "https" && req.URL.Scheme != "https") {
				return ErrSource
			}
			if !budget.take(req.URL.Hostname()) {
				return ErrBudget
			}
			return nil
		},
	})
}

func (s *Store) readSource(ctx context.Context, ref music.ArtworkRef, src backend.ArtworkSource, endpoint string) (*bytes.Reader, error) {
	if ref.Origin == music.ArtBackend && src != nil && ref.Key != "" {
		reader, err := src.Artwork(ctx, ref, maxThumbnailSide)
		if err != nil {
			return nil, err
		}
		if reader == nil {
			return nil, ErrSource
		}
		defer reader.Close()
		data, err := httpx.ReadCapped(reader, s.opts.MaxBytes)
		return bytes.NewReader(data), err
	}
	parsed, err := url.Parse(ref.URL)
	if err != nil || !allowedSource(parsed, ref, endpoint) {
		return nil, ErrSource
	}
	client := s.public
	if ref.Origin == music.ArtBackend && ref.Backend == "cider" {
		client = s.cider
		if loopbackSource(parsed, endpoint) {
			client = s.local
		}
	}
	if client != s.local && !s.budget.take(parsed.Hostname()) {
		return nil, ErrBudget
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, ErrSource
	}
	req.Header.Set("User-Agent", httpx.UserAgent(""))
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if errors.Is(err, ErrBudget) {
			return nil, ErrBudget
		}
		return nil, errors.New("artwork: download failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, &httpx.StatusError{Status: resp.StatusCode}
	}
	data, err := httpx.ReadCapped(resp.Body, s.opts.MaxBytes)
	return bytes.NewReader(data), err
}

func filePath(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "file" || (u.Host != "" && !strings.EqualFold(u.Host, "localhost")) || u.User != nil || u.RawQuery != "" || u.Fragment != "" || !filepath.IsAbs(u.Path) {
		return "", ErrSource
	}
	for segment := range strings.SplitSeq(filepath.ToSlash(u.Path), "/") {
		if segment == ".." || strings.IndexByte(segment, 0) >= 0 {
			return "", ErrSource
		}
	}
	path := filepath.Clean(u.Path)
	for _, blocked := range []string{"/dev", "/proc", "/sys"} {
		if path == blocked || strings.HasPrefix(path, blocked+"/") {
			return "", ErrSource
		}
	}
	return path, nil
}

func (s *Store) openLocal(raw string) (*os.File, safefile.FileID, error) {
	path, err := filePath(raw)
	if err != nil {
		return nil, safefile.FileID{}, err
	}
	for _, root := range s.opts.FileRoots {
		if !filepath.IsAbs(root) || filepath.Clean(root) == string(filepath.Separator) {
			continue
		}
		rel, err := filepath.Rel(root, path)
		if err != nil || rel == "." || !filepath.IsLocal(rel) {
			continue
		}
		tree, err := safefile.OpenTree(root)
		if err != nil {
			continue
		}
		f, info, err := tree.OpenRegular(rel, s.opts.MaxBytes, true)
		_ = tree.Close()
		if err != nil {
			return nil, safefile.FileID{}, ErrSource
		}
		st, ok := info.Sys().(*syscall.Stat_t)
		if !ok {
			f.Close()
			return nil, safefile.FileID{}, ErrSource
		}
		return f, safefile.FileID{Dev: uint64(st.Dev), Ino: uint64(st.Ino), Size: info.Size(), Mtime: info.ModTime()}, nil
	}
	return nil, safefile.FileID{}, ErrSource
}
