package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/stiffis/lazycider/internal/term/kitty"
)

func (m Model) renderPlaylistHero(width, height int) string {
	if width <= 0 || height <= 0 {
		return ""
	}
	artWidth := min(22, max(12, width/3))
	art := renderArtwork(m.playlistArt, artWidth, height, kitty.PlaylistImageID)
	infoWidth := max(1, width-artWidth-3)
	count := len(m.centerSongs)
	countLabel := "Loading tracks…"
	if !m.playlistLoading {
		countLabel = fmt.Sprintf("%d tracks", count)
	}
	name := strings.TrimSpace(m.activePlaylistName)
	if name == "" {
		name = "Playlist"
	}
	playStyle := lipgloss.NewStyle().Foreground(gruvGreen).Background(gruvRaised).Bold(true)
	if m.heroSelected && m.focus == PanelCenter {
		playStyle = lipgloss.NewStyle().Foreground(gruvBg).Background(gruvGreen).Bold(true)
	}
	lines := []string{
		lipgloss.NewStyle().Foreground(gruvGray).Bold(true).Render("PLAYLIST"),
		lipgloss.NewStyle().Foreground(gruvFg).Bold(true).Render(truncateDisplay(name, infoWidth)),
		lipgloss.NewStyle().Foreground(gruvGray).Render(countLabel),
		"",
		playStyle.Render(truncateDisplay("  ▶  PLAY  ", max(1, infoWidth-1))),
	}
	for len(lines) < height {
		lines = append(lines, "")
	}
	info := lipgloss.NewStyle().Background(gruvSurface).Width(max(1, infoWidth-1)).Height(height).PaddingLeft(1).Render(strings.Join(lines, "\n"))
	gap := lipgloss.NewStyle().Background(gruvSurface).Width(3).Height(height).Render("")
	return lipgloss.NewStyle().Background(gruvSurface).Width(width).Height(height).Render(
		lipgloss.JoinHorizontal(lipgloss.Top, art, gap, info),
	)
}

func (m Model) renderCatalogDetailHero(width, height int) string {
	if width <= 0 || height <= 0 {
		return ""
	}
	artWidth := min(22, max(12, width/3))
	art := renderArtwork(m.catalogDetailArt, artWidth, height, kitty.PlaylistImageID)
	infoWidth := max(1, width-artWidth-3)
	label := "ITEM"
	switch strings.TrimSpace(m.catalogDetailKind) {
	case "albums", "library-albums":
		label = "ALBUM"
	case "artists", "library-artists":
		label = "ARTIST"
	case "playlists", "library-playlists":
		label = "PLAYLIST"
	}
	countLabel := "Loading songs…"
	if !m.catalogDetailLoading {
		count := 0
		for _, row := range m.centerSongs {
			if isSong(row) {
				count++
			}
		}
		countLabel = fmt.Sprintf("%d songs", count)
	}
	title := strings.TrimSpace(m.catalogDetailTitle)
	if title == "" {
		title = label
	}
	lines := []string{
		lipgloss.NewStyle().Foreground(gruvGray).Bold(true).Render(label),
		lipgloss.NewStyle().Foreground(gruvFg).Bold(true).Render(truncateDisplay(title, infoWidth)),
		lipgloss.NewStyle().Foreground(gruvGray).Render(truncateDisplay(m.catalogDetailSubtitle, infoWidth)),
		lipgloss.NewStyle().Foreground(gruvGray).Render(countLabel),
		"",
		lipgloss.NewStyle().Foreground(gruvAqua).Render("h / Esc  back"),
	}
	for len(lines) < height {
		lines = append(lines, "")
	}
	info := lipgloss.NewStyle().Background(gruvSurface).Width(max(1, infoWidth-1)).Height(height).PaddingLeft(1).Render(strings.Join(lines, "\n"))
	gap := lipgloss.NewStyle().Background(gruvSurface).Width(3).Height(height).Render("")
	return lipgloss.NewStyle().Background(gruvSurface).Width(width).Height(height).Render(
		lipgloss.JoinHorizontal(lipgloss.Top, art, gap, info),
	)
}
