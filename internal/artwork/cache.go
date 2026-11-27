package artwork

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const maxArtworkBytes = 20 * 1024 * 1024
const maxArtworkPixels = 25_000_000

func Cache(raw string) (string, int, int, error) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "", 0, 0, err
	}
	if (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return "", 0, 0, fmt.Errorf("invalid artwork URL: HTTP or HTTPS required")
	}
	base, err := os.UserCacheDir()
	if err != nil {
		return "", 0, 0, err
	}
	dir := filepath.Join(base, "lazycider", "artwork")
	if err = os.MkdirAll(dir, 0o700); err != nil {
		return "", 0, 0, err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return "", 0, 0, err
	}
	if !info.IsDir() {
		return "", 0, 0, fmt.Errorf("artwork cache is not a directory")
	}
	if err = os.Chmod(dir, 0o700); err != nil {
		return "", 0, 0, err
	}
	hash := sha256.Sum256([]byte(parsed.String()))
	local := filepath.Join(dir, hex.EncodeToString(hash[:])+".img")
	if w, h, err := imageDimensions(local); err == nil {
		return local, w, h, nil
	}

	req, err := http.NewRequest(http.MethodGet, parsed.String(), nil)
	if err != nil {
		return "", 0, 0, err
	}
	req.Header.Set("User-Agent", "github.com/stiffis/lazycider/0.1")
	client := &http.Client{Timeout: 12 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", 0, 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", 0, 0, fmt.Errorf("artwork http %d", resp.StatusCode)
	}
	f, err := os.CreateTemp(dir, ".download-*")
	if err != nil {
		return "", 0, 0, err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	n, err := io.Copy(f, io.LimitReader(resp.Body, maxArtworkBytes+1))
	if err != nil {
		return "", 0, 0, err
	}
	if n > maxArtworkBytes {
		return "", 0, 0, fmt.Errorf("artwork too large")
	}
	if err = f.Close(); err != nil {
		return "", 0, 0, err
	}
	w, h, err := imageDimensions(f.Name())
	if err != nil {
		return "", 0, 0, err
	}
	// Each writer publishes a complete file; concurrent downloads never share a temporary file.
	if err = os.Rename(f.Name(), local); err != nil {
		return "", 0, 0, err
	}
	return local, w, h, nil
}

func imageDimensions(path string) (int, int, error) {
	st, err := os.Lstat(path)
	if err != nil {
		return 0, 0, err
	}
	if !st.Mode().IsRegular() || st.Size() > maxArtworkBytes {
		return 0, 0, fmt.Errorf("invalid cached artwork")
	}
	f, err := os.Open(path)
	if err != nil {
		return 0, 0, err
	}
	defer f.Close()
	cfg, _, err := image.DecodeConfig(f)
	if err != nil {
		return 0, 0, err
	}
	if cfg.Width < 1 || cfg.Height < 1 || int64(cfg.Width)*int64(cfg.Height) > maxArtworkPixels {
		return 0, 0, fmt.Errorf("artwork dimensions too large")
	}
	return cfg.Width, cfg.Height, nil
}
