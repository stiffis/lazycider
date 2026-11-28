package theme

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
