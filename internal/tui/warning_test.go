package tui

import (
	"strings"
	"testing"

	"github.com/stiffis/lazycider/internal/backend/cider"
)

func TestSECFS02_StartupStatusShowsTheClientWarning(t *testing.T) {
	m := NewModelWithClient(cider.New("http://localhost:10767@evil.example", "fake-token"))
	m.width, m.height = 120, 40
	bar := m.renderStatusBar(120)
	if !strings.Contains(bar, "CIDER_API_BASE rejected") || strings.Contains(bar, "evil") {
		t.Fatalf("status bar = %q", bar)
	}
	m = NewModelWithClient(cider.New("http://cider.example:10767", "fake-token"))
	if bar := m.renderStatusBar(120); !strings.Contains(bar, "token not sent over plain http to cider.example:10767") {
		t.Fatalf("status bar = %q", bar)
	}
	m = NewModelWithClient(cider.New("http://localhost:10767", "fake-token"))
	if m.statusError != "" {
		t.Fatalf("valid base produced a warning: %q", m.statusError)
	}
}
