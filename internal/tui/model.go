package tui

import (
	"strings"
	"time"

	"github.com/stiffis/lazycider/internal/artwork"
	"github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/backend/cider"
	"github.com/stiffis/lazycider/internal/clock"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/svc/playback"
)

type State int
type RightPanelMode int
type PanelFocus int

type upNextRow struct {
	ID       string
	Title    string
	Subtitle string
}

type leftModule struct {
	Name     string
	Items    []string
	Expanded bool
}

type leftRow struct {
	Text      string
	ModuleIdx int
	ItemIdx   int
	IsModule  bool
}

type centerSongRow struct {
	ID         string
	URL        string
	ArtworkURL string
	Title      string
	Artist     string
	Duration   string
	IsModule   bool
	Section    int
	Item       int
	Kind       string
}

type searchSection struct {
	Title    string
	Expanded bool
	Songs    []centerSongRow
}

const laneCap = 16

const (
	StateNormal State = iota
	StateCommand
	StateQueue
	StateSearch
)

const (
	RightPanelCover RightPanelMode = iota
	RightPanelLyrics
)

const (
	PanelLeft PanelFocus = iota
	PanelCenter
	PanelCenterDetail
	PanelRight
)

type Model struct {
	stateLoaded      bool
	stateLoadFailed  bool
	stateError       string
	statusError      string
	playlistSelected int
	playlistLoading  bool
	stateWriter      *stateWriter
	requests         map[string]uint64
	inFlight         map[string]bool
	controlBusy      bool
	lyricsTrackID    string
	lyricsDocument   music.Lyrics
	lyricsFollow     bool
	karaokeTicking   bool
	positionSec      float64
	durationSec      float64
	positionAt       time.Time
	animationAt      time.Time
	volumeKnown      bool
	width            int
	height           int
	state            State
	cmdInput         string
	focus            PanelFocus
	pendingG         bool

	leftModules  []leftModule
	leftSelected int
	leftTop      int

	centerTitle           string
	centerSongs           []centerSongRow
	centerSelected        int
	centerTop             int
	heroSelected          bool
	restoreCenterSelected int
	searchActive          bool
	searchQuery           string
	searchSections        []searchSection
	searchPrevFocus       PanelFocus
	searchDetailTitle     string
	searchDetailLines     []string
	searchDetailTop       int
	catalogDetailActive   bool
	catalogDetailLoading  bool
	catalogDetailKind     string
	catalogDetailID       string
	catalogDetailTitle    string
	catalogDetailSubtitle string
	catalogDetailArtURL   string
	catalogDetailArt      *artwork.Display
	searchReturnSelected  int
	searchReturnTop       int

	playlists          []music.LegacyPlaylist
	activePlaylistURL  string
	playlistCache      map[string][]centerSongRow
	activePlaylistID   string
	activePlaylistName string

	track            string
	artist           string
	album            string
	playing          bool
	progress         float64
	current          string
	total            string
	volume           int
	shuffle          bool
	repeat           int
	autoplay         bool
	autoplayKnown    bool
	trackID          string
	ciderConnected   bool
	playbackFailures int

	rightPanelMode RightPanelMode
	lyricsText     string
	lyricsErr      string
	lyricsTop      int

	queueError     string
	upNext         []upNextRow
	upNextSelected int
	upNextTop      int

	coverArt    *artwork.Display
	playlistArt *artwork.Display
	coverPath   string
	coverURL    string
	coverW      int
	coverH      int
	coverErr    string

	facets *backend.Facets
	play   *playback.Service
}

func NewModel() Model {
	return NewModelWithClient(cider.NewFromEnv())
}

func NewModelWithClient(client *cider.Client) Model {
	if client == nil {
		client = cider.NewFromEnv()
	}
	adapter := cider.NewAdapter(client, nil)
	facets := adapter.Facets()
	facets.Lyrics = legacyLyrics(facets.Lyrics, adapter.Info().Name)
	return Model{
		state:                 StateNormal,
		focus:                 PanelCenter,
		leftModules:           seedLeftModules(),
		leftSelected:          0,
		leftTop:               0,
		centerTitle:           "Center Content",
		centerSongs:           []centerSongRow{{Title: "Select a playlist", Artist: "Left panel", Duration: ""}},
		centerSelected:        0,
		centerTop:             0,
		restoreCenterSelected: -1,
		searchActive:          false,
		searchQuery:           "",
		searchSections:        nil,
		searchPrevFocus:       PanelCenter,
		searchDetailTitle:     "Detail",
		searchDetailLines:     []string{"Select a result and press Enter"},
		searchDetailTop:       0,
		stateWriter:           &stateWriter{},
		requests:              make(map[string]uint64),
		inFlight:              make(map[string]bool),
		playlistCache:         make(map[string][]centerSongRow),
		track:                 "Connecting to Cider…",
		artist:                "",
		album:                 "",
		playing:               false,
		progress:              0,
		current:               "0:00",
		total:                 "0:00",
		volume:                0,
		shuffle:               false,
		repeat:                0,
		autoplay:              false,
		autoplayKnown:         false,
		ciderConnected:        false,
		rightPanelMode:        RightPanelCover,
		lyricsTop:             0,
		lyricsFollow:          true,
		upNext:                nil,
		upNextSelected:        0,
		upNextTop:             0,
		statusError:           client.Warning(),
		facets:                &facets,
		play:                  playback.New(adapter, playback.Options{Profile: playback.Normal(), Clock: clock.Real{}, LaneCap: laneCap}),
	}
}

func seedLeftModules() []leftModule {
	return []leftModule{{Name: "Playlists", Expanded: true}}
}

func (m Model) focusLabel() string {
	switch m.focus {
	case PanelLeft:
		return "left"
	case PanelCenter:
		return "center"
	case PanelCenterDetail:
		return "detail"
	case PanelRight:
		return "right"
	default:
		return "center"
	}
}

func (m *Model) moveUpNextSelection(delta, visible int) {
	if len(m.upNext) == 0 {
		m.upNextSelected = 0
		m.upNextTop = 0
		return
	}
	if delta == 0 {
		m.ensureUpNextViewport(visible)
		return
	}

	m.upNextSelected += delta
	if m.upNextSelected < 0 {
		m.upNextSelected = 0
	}
	if m.upNextSelected >= len(m.upNext) {
		m.upNextSelected = len(m.upNext) - 1
	}
	m.ensureUpNextViewport(visible)
}

func (m Model) leftVisibleRows() []leftRow {
	rows := make([]leftRow, 0, 48)
	for mi, mod := range m.leftModules {
		rows = append(rows, leftRow{Text: mod.Name, ModuleIdx: mi, ItemIdx: -1, IsModule: true})
		if !mod.Expanded {
			continue
		}
		for ii, item := range mod.Items {
			rows = append(rows, leftRow{Text: item, ModuleIdx: mi, ItemIdx: ii, IsModule: false})
		}
	}
	return rows
}

func (m *Model) ensureLeftViewport(visible int) {
	rows := m.leftVisibleRows()
	if len(rows) == 0 {
		m.leftSelected = 0
		m.leftTop = 0
		return
	}
	if visible < 1 {
		visible = 1
	}
	if m.leftSelected < 0 {
		m.leftSelected = 0
	}
	if m.leftSelected >= len(rows) {
		m.leftSelected = len(rows) - 1
	}

	maxTop := len(rows) - visible
	if maxTop < 0 {
		maxTop = 0
	}
	if m.leftTop < 0 {
		m.leftTop = 0
	}
	if m.leftTop > maxTop {
		m.leftTop = maxTop
	}

	if m.leftSelected < m.leftTop {
		m.leftTop = m.leftSelected
	}
	if m.leftSelected >= m.leftTop+visible {
		m.leftTop = m.leftSelected - visible + 1
	}
	if m.leftTop < 0 {
		m.leftTop = 0
	}
	if m.leftTop > maxTop {
		m.leftTop = maxTop
	}
}

func (m *Model) moveLeftSelection(delta, visible int) {
	rows := m.leftVisibleRows()
	if len(rows) == 0 {
		m.leftSelected = 0
		m.leftTop = 0
		return
	}
	if delta == 0 {
		m.ensureLeftViewport(visible)
		return
	}

	m.leftSelected += delta
	if m.leftSelected < 0 {
		m.leftSelected = 0
	}
	if m.leftSelected >= len(rows) {
		m.leftSelected = len(rows) - 1
	}
	m.ensureLeftViewport(visible)
}

func (m *Model) toggleLeftModuleAtSelection(visible int) {
	rows := m.leftVisibleRows()
	if len(rows) == 0 || m.leftSelected < 0 || m.leftSelected >= len(rows) {
		return
	}
	r := rows[m.leftSelected]
	if !r.IsModule || r.ModuleIdx < 0 || r.ModuleIdx >= len(m.leftModules) {
		return
	}
	m.leftModules[r.ModuleIdx].Expanded = !m.leftModules[r.ModuleIdx].Expanded
	m.ensureLeftViewport(visible)
}

func (m *Model) expandLeftModuleAtSelection(visible int) {
	rows := m.leftVisibleRows()
	if len(rows) == 0 || m.leftSelected < 0 || m.leftSelected >= len(rows) {
		return
	}
	r := rows[m.leftSelected]
	if !r.IsModule || r.ModuleIdx < 0 || r.ModuleIdx >= len(m.leftModules) {
		return
	}
	m.leftModules[r.ModuleIdx].Expanded = true
	m.ensureLeftViewport(visible)
}

func (m *Model) collapseLeftModuleAtSelection(visible int) {
	rows := m.leftVisibleRows()
	if len(rows) == 0 || m.leftSelected < 0 || m.leftSelected >= len(rows) {
		return
	}
	r := rows[m.leftSelected]
	if r.IsModule {
		if r.ModuleIdx >= 0 && r.ModuleIdx < len(m.leftModules) {
			m.leftModules[r.ModuleIdx].Expanded = false
		}
		m.ensureLeftViewport(visible)
		return
	}
	if r.ModuleIdx >= 0 && r.ModuleIdx < len(m.leftModules) {
		m.leftModules[r.ModuleIdx].Expanded = false
		m.leftSelected = m.leftModuleRowIndex(r.ModuleIdx)
	}
	m.ensureLeftViewport(visible)
}

func (m Model) leftModuleRowIndex(moduleIdx int) int {
	if moduleIdx < 0 || moduleIdx >= len(m.leftModules) {
		return 0
	}
	idx := 0
	for i := 0; i < moduleIdx; i++ {
		idx++
		if m.leftModules[i].Expanded {
			idx += len(m.leftModules[i].Items)
		}
	}
	return idx
}

func leftVisibleItems(totalHeight int) int {
	v := totalHeight - 3
	if v < 1 {
		v = 1
	}
	return v
}

func (m Model) centerVisibleItems(totalHeight int) int {
	inner := totalHeight - centerPlayerHeight(totalHeight)
	if m.searchResultsVisible() {
		inner, _ = centerSearchPaneHeights(inner)
	} else {
		inner -= m.centerHeroHeight(inner)
	}
	v := inner - 2
	if v < 1 {
		v = 1
	}
	return v
}

func centerPlayerHeight(totalHeight int) int {
	h := 5
	if totalHeight < h {
		h = totalHeight
	}
	if h < 0 {
		h = 0
	}
	return h
}

func (m Model) centerHeroHeight(available int) int {
	if available < 17 {
		return 0
	}
	if !m.catalogDetailActive && (m.searchActive || m.activePlaylistID == "") {
		return 0
	}
	h := available / 3
	if h < 8 {
		h = 8
	}
	if h > 12 {
		h = 12
	}
	return h
}

func (m Model) playlistHeroVisible() bool {
	if m.catalogDetailActive {
		return false
	}
	l := m.layoutInfo()
	available := l.panelHeight - centerPlayerHeight(l.panelHeight)
	return m.centerHeroHeight(available) > 0
}

func (m *Model) ensureCenterViewport(visible int) {
	if len(m.centerSongs) == 0 {
		m.centerSelected = 0
		m.centerTop = 0
		return
	}
	if visible < 1 {
		visible = 1
	}
	if m.centerSelected < 0 {
		m.centerSelected = 0
	}
	if m.centerSelected >= len(m.centerSongs) {
		m.centerSelected = len(m.centerSongs) - 1
	}

	maxTop := len(m.centerSongs) - visible
	if maxTop < 0 {
		maxTop = 0
	}
	if m.centerTop < 0 {
		m.centerTop = 0
	}
	if m.centerTop > maxTop {
		m.centerTop = maxTop
	}
	if m.centerSelected < m.centerTop {
		m.centerTop = m.centerSelected
	}
	if m.centerSelected >= m.centerTop+visible {
		m.centerTop = m.centerSelected - visible + 1
	}
	if m.centerTop < 0 {
		m.centerTop = 0
	}
	if m.centerTop > maxTop {
		m.centerTop = maxTop
	}
}

func (m *Model) moveCenterSelection(delta, visible int) {
	if m.playlistHeroVisible() {
		if m.heroSelected {
			if delta > 0 {
				m.heroSelected = false
				m.centerSelected = 0
				m.ensureCenterViewport(visible)
			}
			return
		}
		if delta < 0 && m.centerSelected == 0 {
			m.heroSelected = true
			m.centerTop = 0
			return
		}
	} else {
		m.heroSelected = false
	}
	if len(m.centerSongs) == 0 {
		m.centerSelected = 0
		m.centerTop = 0
		return
	}
	if delta == 0 {
		m.ensureCenterViewport(visible)
		return
	}

	m.centerSelected += delta
	if m.centerSelected < 0 {
		m.centerSelected = 0
	}
	if m.centerSelected >= len(m.centerSongs) {
		m.centerSelected = len(m.centerSongs) - 1
	}
	m.ensureCenterViewport(visible)
}

func (m Model) selectedPlaylist() (music.LegacyPlaylist, bool) {
	rows := m.leftVisibleRows()
	if m.leftSelected < 0 || m.leftSelected >= len(rows) {
		return music.LegacyPlaylist{}, false
	}
	row := rows[m.leftSelected]
	if row.IsModule || row.ItemIdx < 0 || row.ItemIdx >= len(m.playlists) {
		return music.LegacyPlaylist{}, false
	}
	return m.playlists[row.ItemIdx], true
}

func (m Model) selectedCenterTrackID() (string, bool) {
	if len(m.centerSongs) == 0 || m.centerSelected < 0 || m.centerSelected >= len(m.centerSongs) {
		return "", false
	}
	if !isSong(m.centerSongs[m.centerSelected]) {
		return "", false
	}
	id := strings.TrimSpace(m.centerSongs[m.centerSelected].ID)
	if id == "" {
		return "", false
	}
	return id, true
}

func isSong(row centerSongRow) bool {
	return !row.IsModule && strings.TrimSpace(row.ID) != "" && (row.Kind == "" || row.Kind == "songs" || row.Kind == "library-songs")
}

func (m *Model) clearSearchContext() {
	m.searchActive = false
	m.searchQuery = ""
	m.searchSections = nil
	m.searchDetailTitle = "Detail"
	m.searchDetailLines = []string{"Select a result and press Enter"}
	m.searchDetailTop = 0
	m.catalogDetailActive = false
	m.catalogDetailLoading = false
	m.catalogDetailKind = ""
	m.catalogDetailID = ""
	m.catalogDetailTitle = ""
	m.catalogDetailSubtitle = ""
	m.catalogDetailArtURL = ""
	m.catalogDetailArt = nil
	m.searchReturnSelected = 0
	m.searchReturnTop = 0
	if m.focus == PanelCenterDetail {
		m.focus = PanelCenter
	}
}

func (m Model) searchResultsVisible() bool {
	return m.searchActive && !m.catalogDetailActive
}

func (m *Model) beginCatalogDetail(row centerSongRow) {
	m.searchReturnSelected = m.centerSelected
	m.searchReturnTop = m.centerTop
	m.catalogDetailActive = true
	m.catalogDetailLoading = true
	m.catalogDetailKind = strings.TrimSpace(row.Kind)
	m.catalogDetailID = strings.TrimSpace(row.ID)
	m.catalogDetailTitle = strings.TrimSpace(row.Title)
	m.catalogDetailSubtitle = strings.TrimSpace(row.Artist)
	m.catalogDetailArtURL = strings.TrimSpace(row.ArtworkURL)
	m.catalogDetailArt = nil
	m.centerTitle = catalogTrackListTitle(m.catalogDetailKind, m.catalogDetailTitle)
	m.centerSongs = []centerSongRow{{Title: "Loading…", Artist: m.catalogDetailTitle}}
	m.centerSelected, m.centerTop = 0, 0
	m.heroSelected = false
	m.focus = PanelCenter
}

func (m *Model) closeCatalogDetail() {
	if !m.catalogDetailActive {
		return
	}
	m.invalidate("detail", "detail-art")
	m.catalogDetailActive = false
	m.catalogDetailLoading = false
	m.catalogDetailKind = ""
	m.catalogDetailID = ""
	m.catalogDetailTitle = ""
	m.catalogDetailSubtitle = ""
	m.catalogDetailArtURL = ""
	m.catalogDetailArt = nil
	m.rebuildCenterFromSearch()
	m.centerTitle = "Search · " + m.searchQuery
	m.centerSelected = m.searchReturnSelected
	m.centerTop = m.searchReturnTop
	m.heroSelected = false
	m.focus = PanelCenter
	l := m.layoutInfo()
	m.ensureCenterViewport(m.centerVisibleItems(l.panelHeight))
}

func catalogTrackListTitle(kind, title string) string {
	prefix := "Tracks"
	switch strings.TrimSpace(kind) {
	case "artists", "library-artists":
		prefix = "Top songs"
	case "albums", "library-albums":
		prefix = "Album"
	case "playlists", "library-playlists":
		prefix = "Playlist"
	}
	t := strings.TrimSpace(title)
	if t == "" {
		return prefix
	}
	return prefix + " · " + t
}

func (m *Model) rebuildCenterFromSearch() {
	rows := make([]centerSongRow, 0, 64)
	for si, sec := range m.searchSections {
		rows = append(rows, centerSongRow{Title: sec.Title, IsModule: true, Section: si, Item: -1})
		if !sec.Expanded {
			continue
		}
		if len(sec.Songs) == 0 {
			rows = append(rows, centerSongRow{Title: "  No matches", Artist: "Try another query", Section: si, Item: -1})
			continue
		}
		for i, s := range sec.Songs {
			row := s
			row.Title = "  " + strings.TrimSpace(row.Title)
			row.IsModule = false
			row.Section = si
			row.Item = i
			if strings.TrimSpace(row.Kind) == "" {
				row.Kind = "songs"
			}
			rows = append(rows, row)
		}
	}
	if len(rows) == 0 {
		rows = []centerSongRow{{Title: "Songs (0)", IsModule: true, Section: 0, Item: -1, Kind: "songs"}}
	}
	m.centerSongs = rows
}

func (m Model) selectedCenterSearchRow() (centerSongRow, bool) {
	if len(m.centerSongs) == 0 || m.centerSelected < 0 || m.centerSelected >= len(m.centerSongs) {
		return centerSongRow{}, false
	}
	return m.centerSongs[m.centerSelected], true
}

func (m *Model) setSearchDetail(title string, lines []string) {
	t := strings.TrimSpace(title)
	if t == "" {
		t = "Detail"
	}
	if len(lines) == 0 {
		lines = []string{"No details available"}
	}
	m.searchDetailTitle = t
	m.searchDetailLines = append([]string(nil), lines...)
	m.searchDetailTop = 0
}

func (m *Model) ensureSearchDetailViewport(visible int) {
	if visible < 1 {
		visible = 1
	}
	total := len(m.searchDetailLines)
	if total < 0 {
		total = 0
	}
	maxTop := total - visible
	if maxTop < 0 {
		maxTop = 0
	}
	if m.searchDetailTop < 0 {
		m.searchDetailTop = 0
	}
	if m.searchDetailTop > maxTop {
		m.searchDetailTop = maxTop
	}
}

func (m *Model) moveSearchDetail(delta, visible int) {
	if delta == 0 {
		m.ensureSearchDetailViewport(visible)
		return
	}
	m.searchDetailTop += delta
	m.ensureSearchDetailViewport(visible)
}

func centerSearchPaneHeights(innerHeight int) (int, int) {
	if innerHeight <= 0 {
		return 0, 0
	}
	top := (innerHeight * 55) / 100
	if top < 6 {
		top = 6
	}
	if innerHeight-top < 6 {
		top = innerHeight - 6
	}
	if top < 1 {
		top = innerHeight
	}
	bottom := innerHeight - top
	if bottom < 0 {
		bottom = 0
	}
	return top, bottom
}

func searchDetailVisibleItems(centerHeight int) int {
	player := centerPlayerHeight(centerHeight)
	inner := centerHeight - player
	if inner < 1 {
		return 1
	}
	_, bottom := centerSearchPaneHeights(inner)
	v := bottom - 2
	if v < 1 {
		v = 1
	}
	return v
}

func (m Model) selectedCenterSection() (int, bool) {
	if len(m.centerSongs) == 0 || m.centerSelected < 0 || m.centerSelected >= len(m.centerSongs) {
		return 0, false
	}
	r := m.centerSongs[m.centerSelected]
	if r.Section < 0 || r.Section >= len(m.searchSections) {
		return 0, false
	}
	return r.Section, true
}

func (m *Model) toggleCenterSearchModuleAtSelection(visible int) {
	if !m.searchActive {
		return
	}
	sectionIdx, ok := m.selectedCenterSection()
	if !ok {
		return
	}
	m.searchSections[sectionIdx].Expanded = !m.searchSections[sectionIdx].Expanded
	m.rebuildCenterFromSearch()
	for i := range m.centerSongs {
		if m.centerSongs[i].IsModule && m.centerSongs[i].Section == sectionIdx {
			m.centerSelected = i
			break
		}
	}
	m.ensureCenterViewport(visible)
}

func (m *Model) setCenterSearchModuleExpandedAtSelection(expanded bool, visible int) {
	if !m.searchActive {
		return
	}
	sectionIdx, ok := m.selectedCenterSection()
	if !ok {
		return
	}
	m.searchSections[sectionIdx].Expanded = expanded
	m.rebuildCenterFromSearch()
	for i := range m.centerSongs {
		if m.centerSongs[i].IsModule && m.centerSongs[i].Section == sectionIdx {
			if expanded && m.centerSelected < len(m.centerSongs)-1 {
				if i+1 < len(m.centerSongs) && !m.centerSongs[i+1].IsModule && m.centerSongs[i+1].Section == sectionIdx {
					m.centerSelected = i + 1
				} else {
					m.centerSelected = i
				}
			} else {
				m.centerSelected = i
			}
			break
		}
	}
	m.ensureCenterViewport(visible)
}

func (m *Model) ensureUpNextViewport(visible int) {
	if len(m.upNext) == 0 {
		m.upNextSelected = 0
		m.upNextTop = 0
		return
	}
	if visible < 1 {
		visible = 1
	}
	if m.upNextSelected < 0 {
		m.upNextSelected = 0
	}
	if m.upNextSelected >= len(m.upNext) {
		m.upNextSelected = len(m.upNext) - 1
	}

	maxTop := len(m.upNext) - visible
	if maxTop < 0 {
		maxTop = 0
	}
	if m.upNextTop < 0 {
		m.upNextTop = 0
	}
	if m.upNextTop > maxTop {
		m.upNextTop = maxTop
	}

	if m.upNextSelected < m.upNextTop {
		m.upNextTop = m.upNextSelected
	}
	if m.upNextSelected >= m.upNextTop+visible {
		m.upNextTop = m.upNextSelected - visible + 1
	}
	if m.upNextTop < 0 {
		m.upNextTop = 0
	}
	if m.upNextTop > maxTop {
		m.upNextTop = maxTop
	}
}

func (m *Model) ensureLyricsViewport(visible, total int) {
	if visible < 1 {
		visible = 1
	}
	if total < 0 {
		total = 0
	}
	maxTop := total - visible
	if maxTop < 0 {
		maxTop = 0
	}
	if m.lyricsTop < 0 {
		m.lyricsTop = 0
	}
	if m.lyricsTop > maxTop {
		m.lyricsTop = maxTop
	}
}

func (m *Model) moveLyricsScroll(delta, visible, total int) {
	if delta == 0 {
		m.ensureLyricsViewport(visible, total)
		return
	}
	m.lyricsTop += delta
	m.ensureLyricsViewport(visible, total)
}

func upNextVisibleItems(queueHeight int) int {
	v := (queueHeight - 2) / 2
	if v < 1 {
		v = 1
	}
	return v
}

func lyricsVisibleItems(queueHeight int) int {
	v := queueHeight - 2
	if v < 1 {
		v = 1
	}
	return v
}
