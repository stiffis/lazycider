package mpd

import (
	"context"
	"math"
	"strconv"
	"time"

	"github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/music"
)

func integer(s string, fallback int) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		return fallback
	}
	return n
}

func seconds(s string) time.Duration {
	n, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(n) || math.IsInf(n, 0) || n <= 0 {
		return 0
	}
	return time.Duration(min(n, (24*time.Hour).Seconds()) * float64(time.Second))
}

func (m *client) Status(ctx context.Context, req backend.StatusRequest) (music.Status, error) {
	want := req.Want
	if want == 0 {
		want = music.FieldsAll
	}
	commands := []command{cmd("status")}
	if want&music.FieldTrack != 0 {
		commands = append(commands, cmd("currentsong"))
	}
	rs, err := m.request(ctx, commands...)
	if err != nil {
		return music.Status{}, err
	}
	status := parseStatus(rs[0], m.clock.Now())
	if len(rs) > 1 {
		status.Track = track(rs[1])
		status.HasTrack = status.Track.Ref.ID != ""
		if status.Duration == 0 {
			status.Duration = status.Track.Duration
		}
		status.Known |= music.FieldTrack
	}
	status.Known &= want
	return status, nil
}

func parseStatus(r reply, now time.Time) music.Status {
	s := music.Status{
		ObservedAt: now, Position: seconds(r.get("elapsed")), Duration: seconds(r.get("duration")),
		Volume: integer(r.get("volume"), -1), Shuffle: r.get("random") == "1",
		Known: music.FieldState | music.FieldPosition | music.FieldShuffle | music.FieldRepeat,
	}
	if s.Volume >= 0 {
		s.Volume = min(100, s.Volume)
		s.Known |= music.FieldVolume
	}
	switch r.get("state") {
	case "play":
		s.State = music.StatePlaying
	case "pause":
		s.State = music.StatePaused
	}
	if r.get("repeat") == "1" {
		s.Repeat = music.RepeatAll
		if r.get("single") == "1" {
			s.Repeat = music.RepeatOne
		}
	}
	if k := integer(r.get("bitrate"), 0); k > 0 {
		s.Quality.BitrateKbps = min(k, 100_000)
		s.Known |= music.FieldQuality
	}
	return s
}

func (m *client) PlayPause(ctx context.Context) error {
	return m.withStatus(ctx, "play/pause", func(r reply) []command {
		if r.get("state") == "stop" {
			return []command{cmd("play")}
		}
		return []command{cmd("pause")}
	})
}

func (m *client) Next(ctx context.Context) error     { return m.send(ctx, cmd("next")) }
func (m *client) Previous(ctx context.Context) error { return m.send(ctx, cmd("previous")) }

func (m *client) Seek(ctx context.Context, pos time.Duration) error {
	return m.send(ctx, cmd("seekcur", strconv.FormatFloat(max(0, pos).Seconds(), 'f', 3, 64)))
}

func (m *client) SetVolume(ctx context.Context, percent int) (int, error) {
	percent = min(100, max(0, percent))
	return percent, m.send(ctx, cmd("setvol", number(percent)))
}

func (m *client) AdjustVolume(ctx context.Context, delta int) (int, error) {
	var volume int
	err := m.withStatus(ctx, "adjust volume", func(r reply) []command {
		volume = integer(r.get("volume"), -1)
		if volume < 0 {
			return nil
		}
		volume = min(100, max(0, min(volume, 100)+max(-100, min(100, delta))))
		return []command{cmd("setvol", number(volume))}
	})
	return volume, err
}

func (m *client) ToggleShuffle(ctx context.Context) error {
	return m.withStatus(ctx, "shuffle", func(r reply) []command {
		if r.get("random") == "1" {
			return []command{cmd("random", "0")}
		}
		return []command{cmd("random", "1")}
	})
}

func (m *client) CycleRepeat(ctx context.Context) error {
	return m.withStatus(ctx, "repeat", func(r reply) []command {
		s := parseStatus(r, time.Time{})
		switch s.Repeat {
		case music.RepeatOff:
			return []command{cmd("repeat", "1"), cmd("single", "1")}
		case music.RepeatOne:
			return []command{cmd("single", "0")}
		default:
			return []command{cmd("repeat", "0")}
		}
	})
}

func (m *client) withStatus(ctx context.Context, op string, commands func(reply) []command) error {
	return m.use(ctx, op, func(ctx context.Context, w *wire) error {
		r, err := w.run(ctx, cmd("status"))
		if err != nil {
			return err
		}
		cs := commands(r[0])
		if len(cs) == 0 {
			return backend.NewError(op, backend.KindUnsupported, 0, "")
		}
		_, err = w.run(ctx, cs...)
		return err
	})
}
