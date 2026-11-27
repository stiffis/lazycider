package tui

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/stiffis/lazycider/internal/artwork"
	"github.com/stiffis/lazycider/internal/term/kitty"
)

func fetchPlaylistArtCmd(id, url string) tea.Cmd {
	return func() tea.Msg {
		if url == "" {
			return playlistArtLoadedMsg{id: id}
		}
		path, _, _, err := artwork.Cache(url)
		if err != nil {
			return playlistArtLoadedMsg{id: id, err: err}
		}
		display, err := artwork.LoadDisplay(path)
		return playlistArtLoadedMsg{id: id, display: display, err: err}
	}
}

func fetchCatalogDetailArtCmd(kind, id, url string) tea.Cmd {
	return func() tea.Msg {
		if strings.TrimSpace(url) == "" {
			return catalogDetailArtLoadedMsg{kind: kind, id: id, url: url}
		}
		path, _, _, err := artwork.Cache(url)
		if err != nil {
			return catalogDetailArtLoadedMsg{kind: kind, id: id, url: url, err: err}
		}
		display, err := artwork.LoadDisplay(path)
		return catalogDetailArtLoadedMsg{kind: kind, id: id, url: url, display: display, err: err}
	}
}

func renderArtwork(art *artwork.Display, width, height, id int) string {
	if width < 1 || height < 1 {
		return ""
	}
	if art == nil {
		return lipgloss.NewStyle().Foreground(gruvYellow).Background(gruvSurface).Width(width).Height(height).Align(lipgloss.Center, lipgloss.Center).Render("♫")
	}
	b := art.Image.Bounds()
	w, h := kitty.ComputeCoverPlacementSize(width*5, width, height, b.Dx(), b.Dy())
	inline := kitty.InlineSupported()
	transfer := false
	if inline {
		transfer = art.InlineTransferNeeded(fmt.Sprint(id), fmt.Sprintf("%dx%d", w, h), time.Now())
	}
	cacheKey := fmt.Sprintf("tui:%d:%dx%d:%dx%d:inline=%t:transfer=%t", id, width, height, w, h, inline, transfer)
	return art.CachedRender(cacheKey, func() string {
		var content string
		if inline {
			content = kitty.Inline(art.PNG, id, w, h, transfer)
		}
		if content == "" {
			content = art.Blocks(w, h)
		}
		// Padding is ordinary text; never sanitize the trusted image protocol.
		lines := strings.Split(content, "\n")
		leftWidth := max(0, (width-w)/2)
		left := strings.Repeat(" ", leftWidth)
		right := strings.Repeat(" ", max(0, width-w-leftWidth))
		for i := range lines {
			lines[i] = left + lines[i] + right
		}
		for len(lines) < height {
			lines = append(lines, strings.Repeat(" ", width))
		}
		return strings.Join(lines, "\n")
	})
}
