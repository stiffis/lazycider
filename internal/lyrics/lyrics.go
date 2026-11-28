package lyrics

import (
	"context"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/caps"
	"github.com/stiffis/lazycider/internal/clock"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/text"
)

type Query struct {
	Track    music.Track
	Duration time.Duration
}

type Provider interface {
	ID() string
	Synced() bool
	Applicable(q Query) bool
	Lyrics(ctx context.Context, q Query) (music.Lyrics, error)
}

type Env struct {
	HTTP      http.RoundTripper
	UserAgent string
	Backend   backend.LyricsSource
	Name      string
	Clock     clock.Clock
}

type Descriptor struct {
	ID     string
	Name   string
	Synced bool
	Remote bool
	Hosts  []string
	Needs  caps.Set
	New    func(env Env) Provider
}

type ChainConfig struct {
	Order        []string
	Disabled     map[string]bool
	CacheEntries int
	MissTTL      time.Duration
	Timeout      time.Duration
	BreakAfter   map[string]int
	HalfOpen     time.Duration
}

type ProviderHealth struct {
	ID      string
	Enabled bool
	Open    bool
	Misses  int
}

const (
	ProviderTimeout = 4 * time.Second
	MaxBody         = 512 << 10
)

var lrcStamp = regexp.MustCompile(`\[[0-9]{1,2}:[0-9]{2}(?:\.[0-9]{1,3})?\]`)

func StripTimestamps(s string) string {
	raw := strings.Split(strings.TrimSpace(s), "\n")
	lines := make([]string, 0, len(raw))
	for _, line := range raw {
		lines = append(lines, strings.TrimSpace(lrcStamp.ReplaceAllString(line, "")))
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

func CleanText(s string) string {
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		lines[i] = text.Clean(line, text.MaxLyricLine)
	}
	return strings.TrimRight(text.Truncate(strings.Join(lines, "\n"), text.MaxLyricsDoc), " \n")
}

func Document(raw, source string) music.Lyrics {
	return music.ParseLyrics(CleanText(raw), source)
}

func Empty(d music.Lyrics) bool { return len(d.Lines) == 0 && strings.TrimSpace(d.Text) == "" }

func HasTitleAndArtist(q Query) bool {
	return strings.TrimSpace(q.Track.Title) != "" && strings.TrimSpace(q.Track.Artist) != ""
}
