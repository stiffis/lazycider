package theme

import "github.com/stiffis/lazycider/internal/term/probe"

func terminal(dark bool) [RoleCount]Style {
	pick := func(d, l uint8) Color {
		if dark {
			return Slot(d)
		}
		return Slot(l)
	}
	muted := Style{FG: Slot(8)}
	accent := Style{FG: pick(9, 1)}
	var s [RoleCount]Style
	s[TextStrong] = Style{Attr: Bold}
	s[TextMuted] = muted
	s[TextDisabled] = muted
	s[Divider] = muted
	s[FocusMark] = accent
	s[SectionHeader] = Style{Attr: Bold}
	s[Selection] = Style{Attr: Reverse}
	s[SelectionInactive] = Style{Attr: Bold}
	s[Playing] = Style{FG: pick(10, 2), Attr: Bold}
	s[Accent] = accent
	s[OnAccent] = Style{FG: Slot(1), Attr: Reverse | Bold}
	s[Badge] = Style{FG: Slot(8), Attr: Reverse}
	s[TransportActive] = accent
	s[ProgressFill] = accent
	s[ProgressTrack] = muted
	s[VolumeFill] = accent
	s[VolumeTrack] = muted
	s[LyricActive] = Style{Attr: Bold}
	s[LyricInactive] = muted
	s[LyricEmpty] = muted
	s[Error] = Style{FG: pick(9, 1)}
	s[Warning] = Style{FG: pick(11, 3)}
	s[Success] = Style{FG: pick(10, 2)}
	s[Info] = Style{FG: pick(12, 4)}
	s[PendingKeys] = accent
	s[FieldLabel] = muted
	s[FieldValueFocused] = Style{Attr: Reverse}
	s[FieldSourceBadge] = Style{FG: Slot(8), Attr: Reverse}
	s[TabActive] = Style{FG: Slot(1), Attr: Reverse | Bold}
	s[TabInactive] = muted
	s[KeyHint] = muted
	return s
}

func mono() [RoleCount]Style {
	var s [RoleCount]Style
	s[TextStrong] = Style{Attr: Bold}
	s[Accent] = Style{Attr: Bold}
	s[TextMuted] = Style{Attr: Faint}
	s[Selection] = Style{Attr: Reverse}
	s[FieldValueFocused] = Style{Attr: Reverse}
	s[OnAccent] = Style{Attr: Reverse | Bold}
	s[TabActive] = Style{Attr: Reverse | Bold}
	return s
}

type candidates struct {
	role       Role
	dark, lite [2]uint8
	reverse    bool
}

func slotCandidates() []candidates {
	accent := [2]uint8{9, 1}
	accentL := [2]uint8{1, 9}
	return []candidates{
		{TextMuted, [2]uint8{8, 7}, [2]uint8{8, 7}, false},
		{Playing, [2]uint8{10, 2}, [2]uint8{2, 10}, false},
		{Accent, accent, accentL, false},
		{FocusMark, accent, accentL, false},
		{TransportActive, accent, accentL, false},
		{ProgressFill, accent, accentL, false},
		{VolumeFill, accent, accentL, false},
		{PendingKeys, accent, accentL, false},
		{Error, accent, accentL, false},
		{Warning, [2]uint8{11, 3}, [2]uint8{3, 11}, false},
		{Success, [2]uint8{10, 2}, [2]uint8{2, 10}, false},
		{Info, [2]uint8{12, 4}, [2]uint8{4, 12}, false},
		{OnAccent, [2]uint8{1, 9}, [2]uint8{1, 9}, true},
		{Badge, [2]uint8{8, 7}, [2]uint8{8, 7}, true},
		{FieldSourceBadge, [2]uint8{8, 7}, [2]uint8{8, 7}, true},
		{Divider, [2]uint8{8, 7}, [2]uint8{8, 7}, false},
		{ProgressTrack, [2]uint8{8, 7}, [2]uint8{8, 7}, false},
		{VolumeTrack, [2]uint8{8, 7}, [2]uint8{8, 7}, false},
	}
}

func refine(s *[RoleCount]Style, p probe.Result, dark bool) bool {
	if !p.HasBG {
		return false
	}
	low := false
	for _, c := range slotCandidates() {
		list := c.lite
		if dark {
			list = c.dark
		}
		tier := roleTier(c.role)
		best, bestC, chosen := -1, 0.0, -1
		for _, slot := range list {
			if !p.Has(int(slot)) {
				continue
			}
			ct := contrast(p.Palette[slot], p.BG)
			if ct >= tier {
				chosen = int(slot)
				break
			}
			if ct > bestC {
				best, bestC = int(slot), ct
			}
		}
		if chosen < 0 && best < 0 {
			continue
		}
		if chosen < 0 {
			low = true
			if c.role == TextMuted {
				s[c.role] = Style{Attr: Faint}
				continue
			}
			chosen = best
		}
		s[c.role].FG = Slot(uint8(chosen))
	}
	return low
}
