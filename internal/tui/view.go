package tui

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/mattn/go-runewidth"
)

func (m Model) View() string {
	if m.width <= 0 || m.height <= 0 {
		return ""
	}
	if m.width < 60 || m.height < 12 {
		return lipgloss.NewStyle().MaxWidth(m.width).MaxHeight(m.height).MaxHeight(m.height).MaxWidth(m.width).Render("Terminal too small. Resize to at least 60×12. Ctrl+C quits.")
	}
	l := m.layoutInfo()

	focusBar := m.renderFocusBar(l)
	statusBar := ansi.Truncate(m.renderStatusBar(m.width), m.width, "")

	left := lipgloss.NewStyle().
		Background(gruvBg).
		Width(l.leftWidth).
		Height(l.panelHeight).MaxHeight(l.panelHeight).MaxWidth(l.leftWidth).
		Render(m.renderLeftPanel(l.leftWidth, l.panelHeight))

	dividerLines := make([]string, l.panelHeight)
	for i := range dividerLines {
		dividerLines[i] = lipgloss.NewStyle().
			Foreground(gruvDivider).
			Background(gruvBg).
			Faint(true).
			Render("│")
	}
	divider := strings.Join(dividerLines, "\n")

	center := lipgloss.NewStyle().
		Background(gruvBg).
		Width(l.centerWidth).
		Height(l.panelHeight).MaxHeight(l.panelHeight).MaxWidth(l.centerWidth).
		Render(m.renderCenterPanel(l.centerWidth, l.panelHeight))

	right := lipgloss.NewStyle().
		Background(gruvBg).
		Width(l.rightWidth).
		Height(l.panelHeight).MaxHeight(l.panelHeight).MaxWidth(l.rightWidth).
		Render(m.renderRightPanel(l.rightWidth, l.panelHeight, l.rightCoverHeight, l.rightQueueHeight))

	panels := lipgloss.JoinHorizontal(lipgloss.Top, clipBox(left, l.leftWidth, l.panelHeight), divider, clipBox(center, l.centerWidth, l.panelHeight), divider, clipBox(right, l.rightWidth, l.panelHeight))

	return clipBox(lipgloss.JoinVertical(lipgloss.Left, panels, focusBar, statusBar), m.width, m.height)
}

func (m Model) renderNowPlaying(width int) string {
	bg := gruvBg
	center := func(s string) string {
		return lipgloss.NewStyle().Background(bg).Width(width).Align(lipgloss.Center).Render(s)
	}

	track := lipgloss.NewStyle().
		Foreground(gruvFg).
		Background(bg).
		Bold(true).
		Render(truncateDisplay(sanitizeDisplay(m.track), width))

	meta := lipgloss.NewStyle().
		Foreground(gruvGray).
		Background(bg).
		Render(truncateDisplay(fmt.Sprintf("%s — %s", sanitizeDisplay(m.artist), sanitizeDisplay(m.album)), width))

	barWidth := (width * 2) / 5
	filled := int(float64(barWidth) * m.progress)
	bar := lipgloss.NewStyle().Foreground(gruvGreen).Background(bg).Render(strings.Repeat("━", filled)) +
		lipgloss.NewStyle().Foreground(gruvGray).Background(bg).Render(strings.Repeat("━", barWidth-filled))

	timeStr := lipgloss.NewStyle().
		Foreground(gruvGray).
		Background(bg).
		Render(fmt.Sprintf("%s  %s  %s", m.current, bar, m.total))

	playIcon := "▶"
	if m.playing {
		playIcon = "❚❚"
	}
	shuffleIcon := "⇄"
	if m.shuffle {
		shuffleIcon = lipgloss.NewStyle().Foreground(gruvYellow).Bold(true).Render("⇄")
	}
	repeatIcon := "↻"
	if m.repeat != 0 {
		repeatIcon = lipgloss.NewStyle().Foreground(gruvYellow).Bold(true).Render("↻")
	}
	controls := center(fmt.Sprintf("%s    ◀◀    %s    ▶▶    %s", shuffleIcon, playIcon, repeatIcon))

	return lipgloss.JoinVertical(lipgloss.Left,
		center(track),
		center(meta),
		center(timeStr),
		controls,
		center(""),
	)
}

func (m Model) renderCenterPanel(width, height int) string {
	if width <= 0 || height <= 0 {
		return ""
	}

	playerHeight := centerPlayerHeight(height)
	if height < playerHeight {
		playerHeight = height
	}

	innerHeight := height - playerHeight
	if innerHeight < 0 {
		innerHeight = 0
	}

	player := lipgloss.NewStyle().
		Background(gruvBg).
		Width(width).
		Height(playerHeight).
		Render(m.renderNowPlaying(width))

	if innerHeight == 0 {
		return player
	}

	if m.searchResultsVisible() {
		inner := m.renderCenterSearchSplit(width, height, innerHeight)
		return lipgloss.JoinVertical(lipgloss.Left, player, inner)
	}

	heroHeight := m.centerHeroHeight(innerHeight)
	hero := ""
	if heroHeight > 0 {
		if m.catalogDetailActive {
			hero = m.renderCatalogDetailHero(width, heroHeight)
		} else {
			hero = m.renderPlaylistHero(width, heroHeight)
		}
		innerHeight -= heroHeight
	}

	listRows := m.centerVisibleItems(height)
	if listRows < 1 {
		listRows = 1
	}

	innerLines := make([]string, 0, innerHeight)
	title := fitDisplayWidth(m.centerTitle, width)
	innerLines = append(innerLines, lipgloss.NewStyle().Foreground(gruvFg).Bold(true).Render(title))
	header := formatCenterColumns("#", "Title", "Artist", "Duration", width)
	innerLines = append(innerLines, lipgloss.NewStyle().Foreground(gruvFg).Bold(true).Render(header))

	visibleSongs := m.centerSongs
	if m.centerTop < len(m.centerSongs) {
		visibleSongs = m.centerSongs[m.centerTop:]
	} else {
		visibleSongs = nil
	}
	if len(visibleSongs) > listRows {
		visibleSongs = visibleSongs[:listRows]
	}

	for i := 0; i < len(visibleSongs); i++ {
		s := visibleSongs[i]
		isModuleRow := s.IsModule
		dur := strings.TrimSpace(s.Duration)
		if dur == "" {
			dur = "--:--"
		}
		abs := m.centerTop + i
		idx := strconv.Itoa(abs + 1)
		if isModuleRow {
			idx = ""
			dur = ""
		}
		playingRow := false
		if strings.TrimSpace(s.ID) != "" && strings.TrimSpace(s.ID) == strings.TrimSpace(m.trackID) {
			idx = "▶"
			playingRow = true
		}
		line := formatCenterColumns(idx, s.Title, s.Artist, dur, width)
		if m.focus == PanelCenter && !m.heroSelected && abs == m.centerSelected {
			hl := lipgloss.NewStyle().
				Foreground(gruvBg).
				Background(gruvYellow).
				Bold(true).
				Width(width)
			line = hl.Render(line)
		} else {
			if playingRow {
				markerCell := padLeftDisplay("▶", 3)
				coloredCell := strings.Replace(markerCell, "▶", lipgloss.NewStyle().Foreground(gruvGreen).Bold(true).Render("▶"), 1)
				line = strings.Replace(line, markerCell, coloredCell, 1)
			}
			if isModuleRow {
				line = lipgloss.NewStyle().Foreground(gruvFg).Bold(true).Render(line)
			} else {
				line = lipgloss.NewStyle().Foreground(gruvGray).Render(line)
			}
		}
		innerLines = append(innerLines, line)
	}

	for len(innerLines) < innerHeight {
		innerLines = append(innerLines, strings.Repeat(" ", width))
	}
	inner := lipgloss.NewStyle().
		Foreground(gruvGray).
		Background(gruvBg).
		Width(width).
		Height(innerHeight).
		Render(strings.Join(innerLines, "\n"))

	return lipgloss.JoinVertical(lipgloss.Left, player, hero, inner)
}

func (m Model) renderCenterSearchSplit(width, centerHeight, innerHeight int) string {
	topHeight, bottomHeight := centerSearchPaneHeights(innerHeight)
	if topHeight < 1 {
		topHeight = innerHeight
	}
	if bottomHeight < 0 {
		bottomHeight = 0
	}

	listRows := topHeight - 2
	if listRows < 1 {
		listRows = 1
	}

	topLines := make([]string, 0, topHeight)
	title := fitDisplayWidth(m.centerTitle, width)
	topLines = append(topLines, lipgloss.NewStyle().Foreground(gruvFg).Bold(true).Render(title))
	header := formatCenterColumns("#", "Title", "Artist", "Duration", width)
	topLines = append(topLines, lipgloss.NewStyle().Foreground(gruvFg).Bold(true).Render(header))

	visibleSongs := m.centerSongs
	if m.centerTop < len(m.centerSongs) {
		visibleSongs = m.centerSongs[m.centerTop:]
	} else {
		visibleSongs = nil
	}
	if len(visibleSongs) > listRows {
		visibleSongs = visibleSongs[:listRows]
	}

	for i := 0; i < len(visibleSongs); i++ {
		s := visibleSongs[i]
		isModuleRow := s.IsModule
		dur := strings.TrimSpace(s.Duration)
		if dur == "" {
			dur = "--:--"
		}
		abs := m.centerTop + i
		idx := strconv.Itoa(abs + 1)
		if isModuleRow {
			idx = ""
			dur = ""
		}
		playingRow := false
		if strings.TrimSpace(s.ID) != "" && strings.TrimSpace(s.ID) == strings.TrimSpace(m.trackID) {
			idx = "▶"
			playingRow = true
		}
		line := formatCenterColumns(idx, s.Title, s.Artist, dur, width)
		if m.focus == PanelCenter && abs == m.centerSelected {
			hl := lipgloss.NewStyle().
				Foreground(gruvBg).
				Background(gruvYellow).
				Bold(true).
				Width(width)
			line = hl.Render(line)
		} else {
			if playingRow {
				markerCell := padLeftDisplay("▶", 3)
				coloredCell := strings.Replace(markerCell, "▶", lipgloss.NewStyle().Foreground(gruvGreen).Bold(true).Render("▶"), 1)
				line = strings.Replace(line, markerCell, coloredCell, 1)
			}
			if isModuleRow {
				line = lipgloss.NewStyle().Foreground(gruvFg).Bold(true).Render(line)
			} else {
				line = lipgloss.NewStyle().Foreground(gruvGray).Render(line)
			}
		}
		topLines = append(topLines, line)
	}
	for len(topLines) < topHeight {
		topLines = append(topLines, strings.Repeat(" ", width))
	}
	topStyle := lipgloss.NewStyle().
		Foreground(gruvGray).
		Background(gruvBg).
		Width(width).
		Height(topHeight)
	top := topStyle.Render(strings.Join(topLines, "\n"))

	if bottomHeight <= 0 {
		return top
	}

	visibleDetail := bottomHeight - 2
	if visibleDetail < 1 {
		visibleDetail = 1
	}
	maxTop := len(m.searchDetailLines) - visibleDetail
	if maxTop < 0 {
		maxTop = 0
	}
	detailTop := m.searchDetailTop
	if detailTop < 0 {
		detailTop = 0
	}
	if detailTop > maxTop {
		detailTop = maxTop
	}

	bottomLines := make([]string, 0, bottomHeight)
	headerLine := "Detail"
	t := strings.TrimSpace(m.searchDetailTitle)
	if t != "" {
		headerLine = "Detail · " + t
	}
	bottomLines = append(bottomLines, fitDisplayWidth(headerLine, width))
	bottomLines = append(bottomLines, fitDisplayWidth("", width))
	for i := detailTop; i < len(m.searchDetailLines) && len(bottomLines) < bottomHeight; i++ {
		bottomLines = append(bottomLines, fitDisplayWidth(m.searchDetailLines[i], width))
	}
	for len(bottomLines) < bottomHeight {
		bottomLines = append(bottomLines, strings.Repeat(" ", width))
	}
	bottomStyle := lipgloss.NewStyle().
		Foreground(gruvGray).
		Background(gruvBg).
		Width(width).
		Height(bottomHeight)
	bottom := bottomStyle.Render(strings.Join(bottomLines, "\n"))

	return lipgloss.JoinVertical(lipgloss.Left, top, bottom)
}

func formatCenterColumns(num, title, artist, duration string, width int) string {
	if width <= 0 {
		return ""
	}

	numWidth := 3
	durWidth := 7
	spacer := 2
	artistWidth := width / 4
	if artistWidth < 10 {
		artistWidth = 10
	}
	titleWidth := width - numWidth - artistWidth - durWidth - (spacer * 3)
	if titleWidth < 8 {
		titleWidth = 8
		artistWidth = width - numWidth - durWidth - titleWidth - (spacer * 3)
		if artistWidth < 6 {
			artistWidth = 6
		}
	}

	n := padLeftDisplay(truncateDisplay(num, numWidth), numWidth)
	t := padRightDisplay(truncateDisplay(title, titleWidth), titleWidth)
	a := padRightDisplay(truncateDisplay(artist, artistWidth), artistWidth)
	d := padLeftDisplay(truncateDisplay(duration, durWidth), durWidth)
	row := n + strings.Repeat(" ", spacer) + t + strings.Repeat(" ", spacer) + a + strings.Repeat(" ", spacer) + d
	return fitDisplayWidth(row, width)
}

func (m Model) renderLeftPanel(width, height int) string {
	if width <= 0 || height <= 0 {
		return ""
	}
	bg := gruvBg

	leftText := "Search..."
	rightIcon := ""
	searchBG := gruvSearchBg
	searchFG := gruvFg
	if m.state == StateSearch {
		q := strings.TrimSpace(sanitizeDisplay(m.cmdInput))
		if q == "" {
			leftText = "Search songs..."
		} else {
			leftText = q + "▏"
		}
		rightIcon = "↵"
		searchBG = gruvYellow
		searchFG = gruvBg
	}
	barWidth := width - 4
	minWidth := lipgloss.Width(leftText) + lipgloss.Width(rightIcon) + 3
	if barWidth < minWidth {
		barWidth = minWidth
	}
	if barWidth > width {
		barWidth = width
	}
	maxLeft := barWidth - lipgloss.Width(rightIcon) - 3
	if maxLeft < 1 {
		maxLeft = 1
	}
	leftText = truncateDisplay(leftText, maxLeft)

	gap := barWidth - lipgloss.Width(leftText) - lipgloss.Width(rightIcon) - 2
	if gap < 1 {
		gap = 1
	}
	searchLabel := " " + leftText + strings.Repeat(" ", gap) + rightIcon + " "

	searchBar := lipgloss.NewStyle().
		Foreground(searchFG).
		Background(searchBG).
		Bold(true).
		Width(barWidth).
		Align(lipgloss.Left).
		Render(searchLabel)

	searchRow := lipgloss.PlaceHorizontal(width, lipgloss.Center, searchBar)

	topHeight := 3
	if height < topHeight {
		topHeight = height
	}
	bottomHeight := height - topHeight
	rows := m.leftVisibleRows()
	lineCount := bottomHeight
	if lineCount < 1 {
		lineCount = 1
	}
	visible := rows
	if m.leftTop < len(rows) {
		visible = rows[m.leftTop:]
	} else {
		visible = nil
	}
	if len(visible) > lineCount {
		visible = visible[:lineCount]
	}

	lines := make([]string, 0, lineCount)
	for i := 0; i < len(visible); i++ {
		r := visible[i]
		prefix := "  "
		if !r.IsModule {
			prefix = "    "
		}
		line := fitDisplayWidth(prefix+r.Text, width)
		abs := m.leftTop + i
		if m.focus == PanelLeft && abs == m.leftSelected {
			hl := lipgloss.NewStyle().
				Foreground(gruvBg).
				Background(gruvYellow).
				Bold(true).
				Width(width)
			line = hl.Render(line)
		} else {
			if r.IsModule {
				line = lipgloss.NewStyle().Foreground(gruvFg).Bold(true).Render(line)
			} else {
				line = lipgloss.NewStyle().Foreground(gruvGray).Render(line)
			}
		}
		lines = append(lines, line)
	}
	for len(lines) < lineCount {
		lines = append(lines, strings.Repeat(" ", width))
	}
	bottomContent := strings.Join(lines, "\n")

	topSection := lipgloss.NewStyle().
		Background(bg).
		Width(width).
		Height(topHeight).
		Render("\n" + searchRow)

	bottomSection := lipgloss.NewStyle().
		Background(bg).
		Width(width).
		Height(bottomHeight).
		Render(bottomContent)

	return lipgloss.NewStyle().
		Background(bg).
		Width(width).
		Height(height).
		Render(lipgloss.JoinVertical(lipgloss.Left, topSection, bottomSection))
}

func fitDisplayWidth(s string, width int) string {
	return padRightDisplay(truncateDisplay(sanitizeDisplay(s), width), width)
}

func sanitizeDisplay(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case r == '\n' || r == '\t':
			b.WriteRune(' ')
		case unicode.IsControl(r):
			continue
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func (m Model) renderFocusBar(l layoutInfo) string {
	if l.focusBarHeight == 0 {
		return ""
	}

	seg := func(width int, focused bool) string {
		if width <= 0 {
			return ""
		}
		line := strings.Repeat(" ", width)
		if focused {
			line = strings.Repeat("━", width)
		}
		return lipgloss.NewStyle().Background(gruvBg).Foreground(gruvDivider).Width(width).Render(line)
	}

	divider := lipgloss.NewStyle().Background(gruvBg).Width(1).Render(" ")
	left := seg(l.leftWidth, m.focus == PanelLeft)
	center := seg(l.centerWidth, m.focus == PanelCenter || m.focus == PanelCenterDetail)
	right := seg(l.rightWidth, m.focus == PanelRight)

	return lipgloss.JoinHorizontal(lipgloss.Top, left, divider, center, divider, right)
}

func truncateDisplay(s string, width int) string {
	if width <= 0 {
		return ""
	}
	if runewidth.StringWidth(s) <= width {
		return s
	}
	if width == 1 {
		return "…"
	}

	target := width - 1
	current := 0
	var b strings.Builder
	for _, r := range s {
		rw := runewidth.RuneWidth(r)
		if current+rw > target {
			break
		}
		b.WriteRune(r)
		current += rw
	}
	return b.String() + "…"
}

func padRightDisplay(s string, width int) string {
	w := runewidth.StringWidth(s)
	if w >= width {
		return s
	}
	return s + strings.Repeat(" ", width-w)
}

func padLeftDisplay(s string, width int) string {
	w := runewidth.StringWidth(s)
	if w >= width {
		return s
	}
	return strings.Repeat(" ", width-w) + s
}

func (m Model) renderStatusBar(width int) string {
	if m.stateError != "" && m.state == StateNormal {
		return fitDisplayWidth(m.stateError, width)
	}
	if m.statusError != "" && m.state == StateNormal {
		return fitDisplayWidth(m.statusError, width)
	}
	if m.state == StateCommand {
		return lipgloss.NewStyle().Foreground(gruvFg).Background(gruvBg).Width(width).Render(fitDisplayWidth(m.cmdInput, width))
	}
	if m.state == StateSearch {
		prompt := "search> " + m.cmdInput
		return lipgloss.NewStyle().Foreground(gruvFg).Background(gruvBg).Width(width).Render(fitDisplayWidth(prompt, width))
	}

	state := "⏸ paused"
	if !m.ciderConnected {
		state = "disconnected"
	}
	if m.playing && m.ciderConnected {
		state = "▶ playing"
	}

	stateStr := lipgloss.NewStyle().Foreground(gruvYellow).Background(gruvBg).Bold(true).Render(" " + state + " ")
	shuffleLabel := "shf off"
	if m.shuffle {
		shuffleLabel = "shf on"
	}
	repeatLabel := "rep off"
	if m.repeat == 1 {
		repeatLabel = "rep one"
	} else if m.repeat == 2 {
		repeatLabel = "rep all"
	}
	autoplayLabel := "auto ?"
	if m.autoplayKnown {
		autoplayLabel = "auto off"
		if m.autoplay {
			autoplayLabel = "auto on"
		}
	}
	modeStyle := lipgloss.NewStyle().Foreground(gruvGray).Background(gruvBg)
	shuffleStr := modeStyle.Render(" " + shuffleLabel + " ")
	repeatStr := modeStyle.Render(" " + repeatLabel + " ")
	autoplayStr := modeStyle.Render(" " + autoplayLabel + " ")
	volumeLabel := " vol ? "
	if m.volumeKnown {
		volumeLabel = fmt.Sprintf(" vol %d%% ", m.volume)
	}
	volStr := lipgloss.NewStyle().Foreground(gruvFg).Background(gruvBg).Render(volumeLabel)
	focusStr := lipgloss.NewStyle().Foreground(gruvGray).Background(gruvBg).Render(" focus " + m.focusLabel() + " ")
	panelLabel := " y lyrics "
	if m.rightPanelMode == RightPanelLyrics {
		panelLabel = " y queue "
	}
	panelStr := lipgloss.NewStyle().Foreground(gruvAqua).Background(gruvBg).Render(panelLabel)

	gap := width - lipgloss.Width(stateStr) - lipgloss.Width(shuffleStr) - lipgloss.Width(repeatStr) - lipgloss.Width(autoplayStr) - lipgloss.Width(panelStr) - lipgloss.Width(volStr) - lipgloss.Width(focusStr)
	if gap < 0 {
		gap = 0
	}

	return stateStr + shuffleStr + repeatStr + autoplayStr + lipgloss.NewStyle().Background(gruvBg).Render(strings.Repeat(" ", gap)) + panelStr + focusStr + volStr
}

// Lip Gloss dimensions can be exceeded by wrapped content; clip whole ANSI-aware lines last.
func clipBox(s string, width, height int) string {
	if width <= 0 || height <= 0 {
		return ""
	}
	lines := strings.Split(s, "\n")
	if len(lines) > height {
		lines = lines[:height]
	}
	for i := range lines {
		lines[i] = ansi.Truncate(lines[i], width, "")
	}
	return strings.Join(lines, "\n")
}
