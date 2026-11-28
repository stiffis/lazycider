package music

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

type LyricLine struct {
	StartMS int64
	Text    string
}

type Lyrics struct {
	Text   string
	Source string
	Lines  []LyricLine
}

var lyricOffset = regexp.MustCompile(`(?i)\[offset:([+-]?\d+)\]`)
var lyricMetadata = regexp.MustCompile(`^\[[a-zA-Z]+:.*\]$`)

const (
	MaxLyricsBytes = 256 << 10
	maxLyricCues   = 5000
	maxLineStamps  = 64
	maxCueBytes    = 2048
	maxOffsetMS    = 600_000
)

type lyricGroup struct {
	parts []string
	bytes int
}

func (g *lyricGroup) add(line string) {
	room := maxCueBytes - g.bytes
	if len(g.parts) > 0 {
		room--
	}
	if line == "" || room <= 0 {
		return
	}
	line = strings.TrimRight(lyricPrefix(line, room), " ")
	if line == "" {
		return
	}
	g.parts = append(g.parts, line)
	g.bytes += len(line)
	if len(g.parts) > 1 {
		g.bytes++
	}
}

func lyricPrefix(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

func ParseLyrics(raw, source string) Lyrics {
	raw = lyricPrefix(raw, MaxLyricsBytes)
	doc := Lyrics{Source: source}
	var offset int64
	if match := lyricOffset.FindStringSubmatch(raw); match != nil {
		offset, _ = strconv.ParseInt(match[1], 10, 64)
		offset = min(maxOffsetMS, max(-maxOffsetMS, offset))
	}
	var plain []string
	groups := make(map[int64]*lyricGroup)
	var stamps [maxLineStamps]int64
	cues := 0
	for line := range strings.SplitSeq(strings.TrimSpace(raw), "\n") {
		if len(plain) == maxLyricCues || cues == maxLyricCues {
			break
		}
		clean, count := splitStamps(line, &stamps)
		clean = strings.TrimSpace(clean)
		if strings.HasPrefix(clean, "[") && lyricMetadata.MatchString(clean) {
			continue
		}
		clean = strings.TrimSpace(lyricPrefix(strings.ToValidUTF8(clean, "�"), maxCueBytes))
		plain = append(plain, clean)
		for _, stamp := range stamps[:min(count, maxLineStamps, maxLyricCues-cues)] {
			start := max(0, stamp+offset)
			group := groups[start]
			if group == nil {
				group = &lyricGroup{}
				groups[start] = group
			}
			group.add(clean)
			cues++
		}
		if count > maxLineStamps {
			break
		}
	}
	doc.Lines = make([]LyricLine, 0, len(groups))
	for start, group := range groups {
		doc.Lines = append(doc.Lines, LyricLine{StartMS: start, Text: strings.Join(group.parts, "\n")})
	}
	sort.Slice(doc.Lines, func(i, j int) bool { return doc.Lines[i].StartMS < doc.Lines[j].StartMS })
	doc.Text = strings.TrimSpace(strings.Join(plain, "\n"))
	return doc
}

func splitStamps(line string, stamps *[maxLineStamps]int64) (string, int) {
	var text strings.Builder
	prev, count := 0, 0
	for scan := 0; scan < len(line); {
		start := strings.IndexByte(line[scan:], '[')
		if start < 0 {
			break
		}
		start += scan
		scan = start + 1
		at, n := readStamp(line[scan:])
		if n == 0 {
			continue
		}
		if count < len(stamps) {
			stamps[count] = at
		}
		count++
		text.WriteString(line[prev:start])
		scan += n
		prev = scan
	}
	if text.Len() == 0 {
		return line[prev:], count
	}
	text.WriteString(line[prev:])
	return text.String(), count
}

func digits(s string, limit int) (int64, int) {
	var value int64
	n := 0
	for n < min(len(s), limit) && s[n] >= '0' && s[n] <= '9' {
		value = value*10 + int64(s[n]-'0')
		n++
	}
	return value, n
}

func readStamp(s string) (int64, int) {
	minutes, n := digits(s, 3)
	if n == 0 || n+3 >= len(s) || s[n] != ':' {
		return 0, 0
	}
	seconds, width := digits(s[n+1:], 2)
	if width != 2 || seconds >= 60 {
		return 0, 0
	}
	n += 3
	var fraction int64
	if s[n] == '.' {
		fraction, width = digits(s[n+1:], 3)
		if width == 0 {
			return 0, 0
		}
		n += width + 1
		for width < 3 {
			fraction *= 10
			width++
		}
	}
	if n >= len(s) || s[n] != ']' {
		return 0, 0
	}
	return minutes*60000 + seconds*1000 + fraction, n + 1
}

func (d Lyrics) ActiveLine(positionMS int64) int {
	return sort.Search(len(d.Lines), func(i int) bool { return d.Lines[i].StartMS > positionMS }) - 1
}

func (d Lyrics) NextChange(pos time.Duration) (time.Duration, bool) {
	ms := pos.Milliseconds()
	i := sort.Search(len(d.Lines), func(i int) bool { return d.Lines[i].StartMS > ms })
	if i == len(d.Lines) {
		return 0, false
	}
	return time.Duration(d.Lines[i].StartMS)*time.Millisecond - pos, true
}
