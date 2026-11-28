package all

import (
	"context"
	"strings"

	"github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/caps"
	"github.com/stiffis/lazycider/internal/lyrics"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/text"
)

const BackendID = "backend"

func Backend() lyrics.Descriptor {
	return lyrics.Descriptor{
		ID:     BackendID,
		Synced: true,
		Needs:  caps.Lyrics,
		New:    func(env lyrics.Env) lyrics.Provider { return backendProvider{src: env.Backend} },
	}
}

type backendProvider struct{ src backend.LyricsSource }

func (p backendProvider) ID() string { return BackendID }

func (p backendProvider) Synced() bool { return true }

func (p backendProvider) Applicable(q lyrics.Query) bool {
	return p.src != nil && strings.TrimSpace(q.Track.Ref.ID) != ""
}

func (p backendProvider) Lyrics(ctx context.Context, q lyrics.Query) (music.Lyrics, error) {
	doc, err := p.src.Lyrics(ctx, q.Track)
	if err != nil {
		return music.Lyrics{}, err
	}
	doc.Text = lyrics.CleanText(doc.Text)
	doc.Source = text.Clean(doc.Source, text.MaxLabel)
	if len(doc.Lines) > 0 {
		lines := make([]music.LyricLine, len(doc.Lines))
		for i, l := range doc.Lines {
			lines[i] = music.LyricLine{StartMS: l.StartMS, Text: lyrics.CleanText(l.Text)}
		}
		doc.Lines = lines
	}
	return doc, nil
}
