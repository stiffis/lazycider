package tui_test

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/stiffis/lazycider/internal/backend/cider"
	"github.com/stiffis/lazycider/internal/tui"
)

func TestSECFS02_StartupStatusShowsTheClientWarning(t *testing.T) {
	for _, tc := range []struct{ base, want string }{
		{"http://localhost:10767@evil.example", "CIDER_API_BASE rejected"},
		{"http://cider.example:10767", "token not sent over plain http"},
		{"http://localhost:10767", ""},
	} {
		isolateEnvironment(t)
		m := tui.NewModelWithClient(cider.New(tc.base, "fixture"))
		m.Update(tea.WindowSizeMsg{Width: 200, Height: 60})
		// Deliver the persisted state before executing any network commands.
		m.Update(m.Init()())
		bar := plain(m.View())
		if strings.Contains(bar, "evil") || strings.Contains(bar, "fixture") || (tc.want != "" && !strings.Contains(bar, tc.want)) || (tc.want == "" && strings.Contains(bar, "Player warning")) {
			t.Fatalf("invalid startup warning for %q", tc.base)
		}
	}
}
