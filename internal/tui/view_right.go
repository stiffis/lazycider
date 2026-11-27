package tui

import (
	"fmt"
	"github.com/charmbracelet/lipgloss"
	"github.com/mattn/go-runewidth"
	"github.com/stiffis/lazycider/internal/term/kitty"
	"strings"
)

func (m Model) renderRightPanel(width, panelHeight, coverHeight, queueHeight int) string {
	if width <= 0 {
		return ""
	}
	coverBG := gruvSurface
	queueBG := gruvBg

	coverContent := ""
	if coverHeight > 0 {
		coverContent = lipgloss.NewStyle().
			Background(coverBG).
			Width(width).
			Height(coverHeight).MaxHeight(coverHeight).MaxWidth(width).
			Render(renderArtwork(m.coverArt, width, coverHeight, kitty.CoverImageID))
	}

	queueContent := ""
	if queueHeight > 0 {
		queueText := ""
		if m.rightPanelMode == RightPanelLyrics {
			queueText = m.renderLyrics(width, queueHeight)
		} else {
			header := fmt.Sprintf("Up Next · %d", len(m.upNext))
			if m.queueError != "" {
				header = "Queue unavailable"
			}
			lines := []string{fitDisplayWidth(header, width), fitDisplayWidth("", width)}
			top := max(0, min(m.upNextTop, len(m.upNext)))
			visible := upNextVisibleItems(queueHeight)
			for i := top; i < len(m.upNext) && i < top+visible; i++ {
				row := m.upNext[i]
				title := fitDisplayWidth(row.Title, width)
				if m.focus == PanelRight && i == m.upNextSelected {
					title = lipgloss.NewStyle().Foreground(gruvBg).Background(gruvYellow).Bold(true).Render(title)
				}
				lines = append(lines, title, fitDisplayWidth(row.Subtitle, width))
			}
			if len(m.upNext) == 0 {
				text := "Queue is empty"
				if m.queueError != "" {
					text = m.queueError
				}
				lines = append(lines, fitDisplayWidth(text, width))
			}
			queueText = strings.Join(lines, "\n")

		}
		queueContent = lipgloss.NewStyle().
			Foreground(gruvFg).
			Background(queueBG).
			Width(width).
			Height(queueHeight).MaxHeight(queueHeight).MaxWidth(width).
			Render(queueText)
	}

	if coverContent == "" {
		return queueContent
	}
	if queueContent == "" {
		return coverContent
	}

	return lipgloss.JoinVertical(lipgloss.Left, coverContent, queueContent)
}

func (m Model) lyricsBodyLines(width int) []string {
	lyrics := strings.TrimSpace(m.lyricsText)
	if lyrics == "" {
		lyrics = "lyrics loading..."
	}
	if m.lyricsErr != "" {
		lyrics = "lyrics error\n\n" + m.lyricsErr
	}

	raw := strings.Split(lyrics, "\n")
	lines := make([]string, 0, len(raw))
	for _, line := range raw {
		wrapped := wrapDisplayLine(sanitizeDisplay(strings.TrimRight(line, "\r")), width)
		lines = append(lines, wrapped...)
	}
	if len(lines) == 0 {
		return []string{""}
	}
	return lines
}

func wrapDisplayLine(s string, width int) []string {
	if width <= 0 {
		return []string{""}
	}
	if s == "" {
		return []string{""}
	}

	out := make([]string, 0, 4)
	var b strings.Builder
	current := 0

	flush := func() {
		out = append(out, b.String())
		b.Reset()
		current = 0
	}

	for _, r := range s {
		rw := runewidth.RuneWidth(r)
		if rw < 0 {
			rw = 0
		}
		if current+rw > width && b.Len() > 0 {
			flush()
		}
		if rw > width {
			if b.Len() > 0 {
				flush()
			}
			out = append(out, string(r))
			continue
		}
		b.WriteRune(r)
		current += rw
	}
	if b.Len() > 0 {
		flush()
	}
	if len(out) == 0 {
		return []string{""}
	}
	return out
}
