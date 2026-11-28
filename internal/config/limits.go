package config

import "time"

const (
	MinPoll       = 500 * time.Millisecond
	MaxPoll       = 10 * time.Second
	MinOnChange   = 3 * time.Second
	MaxOnChange   = 5 * time.Minute
	MinFrame      = 100 * time.Millisecond
	MinBackoffMax = time.Second
	MaxBackoffMax = 5 * time.Minute
	CentreMin     = 30
)

type Cadence struct {
	Playing, Paused, Stopped, Blurred time.Duration
	Slow, Queue, Cover                time.Duration
	Frame, BackoffMax                 time.Duration
}

func clampDur(d, lo, hi time.Duration) time.Duration { return min(max(d, lo), hi) }

func onChange(d time.Duration) time.Duration {
	if d <= 0 {
		return 0
	}
	return clampDur(d, MinOnChange, MaxOnChange)
}

func ClampCadence(c Cadence) Cadence {
	return Cadence{
		Playing:    clampDur(c.Playing, MinPoll, MaxPoll),
		Paused:     clampDur(c.Paused, MinPoll, MaxPoll),
		Stopped:    clampDur(c.Stopped, MinPoll, MaxPoll),
		Blurred:    clampDur(c.Blurred, MinPoll, MaxPoll),
		Slow:       clampDur(c.Slow, MinOnChange, MaxOnChange),
		Queue:      onChange(c.Queue),
		Cover:      onChange(c.Cover),
		Frame:      max(c.Frame, MinFrame),
		BackoffMax: clampDur(c.BackoffMax, MinBackoffMax, MaxBackoffMax),
	}
}

func ClampWidths(total int, l LayoutSettings) (sidebar, right int) {
	sb, rs := SpecOf(PathLayoutSidebarWidth), SpecOf(PathLayoutRightWidth)
	sidebar = autoWidth(l.SidebarWidth, total*19/100, sb)
	right = autoWidth(l.RightWidth, total*23/100, rs)
	if over := sidebar + right + CentreMin - total; over > 0 {
		cut := min(over, max(right-rs.Min, 0))
		right -= cut
		over -= cut
		sidebar -= min(over, max(sidebar-sb.Min, 0))
	}
	return sidebar, right
}

func autoWidth(w Width, auto int, s Spec) int {
	if w.Auto {
		return auto
	}
	return min(max(w.Cols, s.Min), s.Max)
}
