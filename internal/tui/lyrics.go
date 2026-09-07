package tui

import (
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type animationTickMsg time.Time

func animationTick() tea.Cmd {
	return tea.Tick(200*time.Millisecond, func(t time.Time) tea.Msg { return animationTickMsg(t) })
}

func (m *Model) startKaraokeTick() tea.Cmd {
	if m.karaokeTicking || !m.playing || !m.lyricsFollow || m.rightPanelMode != RightPanelLyrics || len(m.lyricsDocument.Lines) == 0 {
		return nil
	}
	m.karaokeTicking = true
	return animationTick()
}

func (m Model) playbackPosition(at time.Time) float64 {
	position := m.positionSec
	if m.playing && !m.positionAt.IsZero() {
		// The local monotonic clock keeps lyrics moving between Cider polls and
		// during transient API delays. Each successful poll reconciles seeks,
		// pauses and position drift with the player again.
		position += max(0, at.Sub(m.positionAt).Seconds())
	}
	if m.durationSec > 0 {
		position = min(position, m.durationSec)
	}
	return max(0, position)
}

func (m Model) renderLyrics(width, height int) string {
	if width <= 0 || height <= 0 {
		return ""
	}
	inner := max(1, width-4)
	line := func(s string, color lipgloss.Color, bold bool) string {
		return lipgloss.NewStyle().Foreground(color).Background(gruvBg).Bold(bold).Render(fitDisplayWidth("  "+s, width))
	}
	label := "Lyrics"
	synced := len(m.lyricsDocument.Lines) > 0
	if synced {
		if m.lyricsFollow {
			label += " · Live"
		} else {
			label += " · f to follow"
		}
	} else if m.lyricsText != "" {
		label += " · Unsynced"
	}
	if m.lyricsDocument.Source != "" {
		label += " · " + m.lyricsDocument.Source
	}
	lines := []string{line(label, gruvFg, true), line("", gruvGray, false)}
	if m.trackID == "" {
		lines = append(lines, line("Play a song to see", gruvGray, false), line("its lyrics here.", gruvGray, false))
	} else if m.lyricsErr != "" {
		lines = append(lines, line("Lyrics unavailable", gruvGray, false), line("r  Try again", gruvGray, false))
	} else if m.lyricsText == "" && !synced {
		lines = append(lines, line("Finding lyrics…", gruvGray, false))
	} else if synced && m.lyricsFollow {
		active := m.lyricsDocument.ActiveLine(int64(m.playbackPosition(m.animationAt) * 1000))
		// Put the complete current phrase before upcoming phrases. Long lines
		// wrap; when space is tight, the active phrase wins over context.
		if active < 0 {
			lines = append(lines, line("♪  Intro", gruvGray, false), line("", gruvGray, false))
		} else if active > 0 && height >= 12 {
			prev := m.lyricsDocument.Lines[active-1].Text
			lines = append(lines, line(truncateDisplay(sanitizeDisplay(prev), inner), gruvGray, false), line("", gruvGray, false))
		}
		for i := max(0, active); i < len(m.lyricsDocument.Lines) && len(lines) < height; i++ {
			cue := m.lyricsDocument.Lines[i]
			text := cue.Text
			if strings.TrimSpace(text) == "" {
				text = "♪  Instrumental"
			}
			color, bold := gruvGray, false
			if i == active {
				color, bold = gruvBright, true
			}
			for j, wrapped := range wrapWordsDisplayLine(sanitizeDisplay(text), inner) {
				if len(lines) >= height {
					break
				}
				prefix := "  "
				if i == active && j == 0 {
					prefix = "› "
				}
				lines = append(lines, lipgloss.NewStyle().Foreground(color).Background(gruvBg).Bold(bold).Render(fitDisplayWidth(prefix+wrapped, width)))
			}
			if len(lines) < height {
				lines = append(lines, line("", gruvGray, false))
			}
		}
	} else {
		body := m.lyricsBodyLines(inner)
		top := max(0, min(m.lyricsTop, max(0, len(body)-(height-2))))
		for i := top; i < len(body) && len(lines) < height; i++ {
			lines = append(lines, line(body[i], gruvFg, false))
		}
	}
	for len(lines) < height {
		lines = append(lines, line("", gruvGray, false))
	}
	return clipBox(strings.Join(lines, "\n"), width, height)
}

func wrapWordsDisplayLine(s string, width int) []string {
	if width <= 0 || strings.TrimSpace(s) == "" {
		return []string{""}
	}
	var lines []string
	current := ""
	flush := func() {
		if current != "" {
			lines = append(lines, current)
			current = ""
		}
	}
	for _, word := range strings.Fields(s) {
		if lipgloss.Width(word) > width {
			flush()
			chunks := wrapDisplayLine(word, width)
			lines = append(lines, chunks[:len(chunks)-1]...)
			current = chunks[len(chunks)-1]
			continue
		}
		candidate := word
		if current != "" {
			candidate = current + " " + word
		}
		if lipgloss.Width(candidate) <= width {
			current = candidate
		} else {
			flush()
			current = word
		}
	}
	flush()
	return lines
}
