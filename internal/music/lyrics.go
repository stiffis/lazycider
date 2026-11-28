package music

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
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

var lyricStamp = regexp.MustCompile(`\[(\d{1,3}):([0-5]\d)(?:\.(\d{1,3}))?\]`)
var lyricOffset = regexp.MustCompile(`(?i)\[offset:([+-]?\d+)\]`)
var lyricMetadata = regexp.MustCompile(`^\[[a-zA-Z]+:.*\]$`)

// ParseLyrics keeps real LRC timestamps, including repeated timestamps and
// empty instrumental cues. Plain lyrics never receive invented timings.
func ParseLyrics(text, source string) Lyrics {
	doc := Lyrics{Source: source}
	var offset int64
	if match := lyricOffset.FindStringSubmatch(text); match != nil {
		offset, _ = strconv.ParseInt(match[1], 10, 64)
	}
	var plain []string
	for _, raw := range strings.Split(strings.TrimSpace(text), "\n") {
		line := strings.TrimSpace(raw)
		matches := lyricStamp.FindAllStringSubmatch(line, -1)
		clean := strings.TrimSpace(lyricStamp.ReplaceAllString(line, ""))
		if lyricMetadata.MatchString(clean) {
			continue
		}
		plain = append(plain, clean)
		for _, stamp := range matches {
			minutes, _ := strconv.ParseInt(stamp[1], 10, 64)
			seconds, _ := strconv.ParseInt(stamp[2], 10, 64)
			fraction, _ := strconv.ParseInt((stamp[3] + "000")[:3], 10, 64)
			doc.Lines = append(doc.Lines, LyricLine{StartMS: max(0, minutes*60000+seconds*1000+fraction+offset), Text: clean})
		}
	}
	sort.SliceStable(doc.Lines, func(i, j int) bool { return doc.Lines[i].StartMS < doc.Lines[j].StartMS })
	// Simultaneous vocal lines are one phrase, so no line disappears at a tie.
	merged := make([]LyricLine, 0, len(doc.Lines))
	for _, line := range doc.Lines {
		if len(merged) > 0 && merged[len(merged)-1].StartMS == line.StartMS {
			last := &merged[len(merged)-1]
			last.Text = strings.TrimSpace(last.Text + "\n" + line.Text)
		} else {
			merged = append(merged, line)
		}
	}
	doc.Lines = merged
	doc.Text = strings.TrimSpace(strings.Join(plain, "\n"))
	return doc
}

// ActiveLine also handles backwards seeks and the intro before the first cue.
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
