package config

func DefaultLyrics() []Toggle {
	return []Toggle{{ID: "backend", On: true}, {ID: "lrclib", On: true}, {ID: "lyricsovh", On: true}}
}

func DefaultSections() []Toggle {
	return []Toggle{
		{ID: "appleMusic", On: true},
		{ID: "library", On: true},
		{ID: "pins", On: true},
		{ID: "appleMusicPlaylists", On: true},
		{ID: "playlists", On: true},
	}
}

func DefaultSettings() Settings {
	return Settings{
		Theme:    ThemeSettings{Mode: ModeSystem, Family: FamilyTerminal, Background: BackgroundTerminal},
		Language: "auto",
		Artwork:  ArtworkSettings{Mode: ArtworkAuto, CacheMaxMB: 64},
		Backend: BackendSettings{
			Kind: "cider",
			Cider: CiderSettings{
				APIBase:     "http://localhost:10767",
				TokenHeader: "apptoken",
				Storefront:  "auto",
			},
			MPD: MPDSettings{Address: "localhost:6600"},
		},
		Lyrics:  DefaultLyrics(),
		Polling: PollingSettings{Profile: ProfileNormal, Unfocused: UnfocusedSaver},
		Layout: LayoutSettings{
			SidebarWidth: Width{Auto: true},
			RightWidth:   Width{Auto: true},
			SearchBox:    true,
			Cover:        true,
			Sections:     DefaultSections(),
		},
		Keys: KeySettings{
			TimeoutLen:  1000,
			WhichKey:    true,
			LegacyHints: true,
			Clipboard:   ClipboardOSC52,
			IgnoreCase:  true,
			SmartCase:   true,
			WrapScan:    true,
			HLSearch:    true,
			IncSearch:   true,
		},
	}
}

func Defaults() *Effective {
	return &Effective{
		Settings: DefaultSettings(),
		Origin:   map[Path]Source{},
		EnvName:  map[Path]string{},
		File:     FileStatus{State: FileAbsent},
	}
}

func (e *Effective) LyricsProviders() []Toggle {
	if e.SourceOf(PathLyricsProviders) != SourceDefault || e.Backend.Kind == "cider" {
		return e.Lyrics
	}
	out := make([]Toggle, len(e.Lyrics))
	for i, t := range e.Lyrics {
		out[i] = Toggle{ID: t.ID, On: t.On && t.ID == "backend"}
	}
	return out
}
