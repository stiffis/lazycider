package config

import (
	"errors"
	"net/netip"
	"net/url"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/stiffis/lazycider/internal/text"
)

type FieldError struct {
	Path   Path
	Reason string
}

func (e *FieldError) Error() string { return e.Path.String() + ": " + e.Reason }

type EnvLockError struct {
	Path Path
	Name string
}

func (e *EnvLockError) Error() string { return e.Path.String() + ": set by " + e.Name }

var ErrReadOnly = errors.New("config: the file is not writable this session")

func fieldErr(p Path, reason string) error { return &FieldError{Path: p, Reason: reason} }

func Validate(p Path, raw string, s *Settings) (string, error) {
	spec := SpecOf(p)
	raw = text.Clean(raw, maxPath)
	switch spec.Kind {
	case KindEnum:
		return validEnum(p, spec, raw)
	case KindBool:
		b, ok := parseBool(raw)
		if !ok {
			return "", fieldErr(p, "use true or false")
		}
		return strconv.FormatBool(b), nil
	case KindInt:
		return validInt(p, spec, raw)
	case KindWidth:
		if strings.EqualFold(strings.TrimSpace(raw), "auto") {
			return "auto", nil
		}
		return validInt(p, spec, raw)
	case KindString:
		return validString(p, raw, s)
	case KindList:
		return validList(p, spec, raw, nil)
	case KindMap:
		return validMap(p, spec, raw)
	}
	return "", fieldErr(p, "not settable")
}

func validEnum(p Path, spec Spec, raw string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(raw))
	if p == PathThemeFamily && (v == "term" || v == "ansi") {
		v = "terminal"
	}
	if indexOf(spec.Values, v) < 0 {
		return "", fieldErr(p, "use one of "+strings.Join(spec.Values, ", "))
	}
	return v, nil
}

func validInt(p Path, spec Spec, raw string) (string, error) {
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		return "", fieldErr(p, "not a whole number")
	}
	if n < spec.Min || n > spec.Max {
		return "", fieldErr(p, "use "+strconv.Itoa(spec.Min)+".."+strconv.Itoa(spec.Max))
	}
	return strconv.Itoa(n), nil
}

func parseBool(raw string) (bool, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "true", "on", "yes", "1":
		return true, true
	case "false", "off", "no", "0":
		return false, true
	}
	return false, false
}

func validString(p Path, raw string, s *Settings) (string, error) {
	v := strings.TrimSpace(raw)
	switch p {
	case PathCiderAPIBase:
		insecure := s != nil && s.Backend.Cider.AllowInsecureRemote
		return ValidBase(v, insecure)
	case PathCiderStorefront:
		v = strings.ToLower(v)
		if v == "auto" || len(v) == 2 && v[0] >= 'a' && v[0] <= 'z' && v[1] >= 'a' && v[1] <= 'z' {
			return v, nil
		}
		return "", fieldErr(p, "use auto or two letters")
	case PathCiderCAFile, PathMPDMusicDir:
		if v == "" {
			return "", nil
		}
		if len(v) > maxPath || !filepath.IsAbs(v) {
			return "", fieldErr(p, "use an absolute path")
		}
		return filepath.Clean(v), nil
	case PathMPDAddress:
		return validAddress(p, v)
	case PathMPRISPlayer:
		suffix := strings.TrimPrefix(v, "org.mpris.MediaPlayer2.")
		if v == "" || suffix != "" && len(suffix) <= 128 && allIn(suffix, "._-") {
			return v, nil
		}
		return "", fieldErr(p, "use letters, digits, '.', '_' or '-'")
	}
	return "", fieldErr(p, "not settable")
}

func allIn(v, extra string) bool {
	for i := 0; i < len(v); i++ {
		c := v[i]
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte(extra, c) >= 0) {
			return false
		}
	}
	return true
}

func validAddress(p Path, v string) (string, error) {
	if v == "" {
		return "", nil
	}
	if strings.HasPrefix(v, "@") && len(v) > 1 && len(v) <= 108 && !strings.ContainsAny(v, "\r\n\x00") {
		return v, nil
	}
	if strings.HasPrefix(v, "/") {
		if len(v) > 108 {
			return "", fieldErr(p, "socket path longer than 108 bytes")
		}
		return filepath.Clean(v), nil
	}
	host, port, err := splitHostPort(v)
	if err != nil || host == "" || len(host) > 253 || !allIn(host, ".-:[]_") {
		return "", fieldErr(p, "use host:port or an absolute socket path")
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		return "", fieldErr(p, "port must be 1..65535")
	}
	return v, nil
}

func splitHostPort(v string) (string, string, error) {
	i := strings.LastIndexByte(v, ':')
	if i <= 0 || i == len(v)-1 {
		return "", "", errors.New("missing port")
	}
	return strings.Trim(v[:i], "[]"), v[i+1:], nil
}

func ValidBase(raw string, allowInsecure bool) (string, error) {
	p := PathCiderAPIBase
	if raw == "" {
		return "", fieldErr(p, "empty")
	}
	if len(raw) > maxString {
		return "", fieldErr(p, "longer than 256 bytes")
	}
	for i := 0; i < len(raw); i++ {
		if raw[i] < 0x21 || raw[i] >= 0x7f {
			return "", fieldErr(p, "contains spaces or control characters")
		}
	}
	if strings.ContainsAny(raw, "?#") {
		return "", fieldErr(p, "query or fragment not allowed")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", fieldErr(p, "not a valid URL")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", fieldErr(p, "scheme must be http or https")
	}
	if u.Opaque != "" || u.Host == "" || u.Hostname() == "" {
		return "", fieldErr(p, "missing host")
	}
	if u.User != nil {
		return "", fieldErr(p, "user info not allowed")
	}
	if u.Path != "" && u.Path != "/" {
		return "", fieldErr(p, "path not allowed")
	}
	if strings.HasSuffix(u.Host, ":") {
		return "", fieldErr(p, "invalid port")
	}
	if port := u.Port(); port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 {
			return "", fieldErr(p, "invalid port")
		}
	}
	if a, err := netip.ParseAddr(u.Hostname()); err == nil && a.IsUnspecified() {
		return "", fieldErr(p, "unspecified address")
	}
	if u.Scheme == "http" && !IsLoopback(u.Hostname()) && !allowInsecure {
		return "", fieldErr(p, "plain http to a remote host needs allowInsecureRemote")
	}
	return u.Scheme + "://" + u.Host, nil
}

func IsLoopback(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	a, err := netip.ParseAddr(host)
	return err == nil && a.Zone() == "" && a.IsLoopback()
}

func validList(p Path, spec Spec, raw string, drop *[]string) (string, error) {
	var items []string
	if strings.TrimSpace(raw) != "" {
		items = strings.Split(raw, ",")
	}
	if len(items) > maxListItems {
		return "", fieldErr(p, "at most 8 entries")
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(spec.IDs))
	for _, it := range items {
		it = strings.TrimSpace(it)
		off := strings.HasPrefix(it, "!")
		id, ok := spec.id(strings.TrimPrefix(it, "!"))
		if !ok {
			if drop == nil {
				return "", fieldErr(p, "unknown id "+text.Clean(it, maxKeyName))
			}
			*drop = append(*drop, text.Clean(it, maxKeyName))
			continue
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		if off {
			id = "!" + id
		}
		out = append(out, id)
	}
	for _, id := range spec.IDs {
		if !seen[id] {
			out = append(out, id)
		}
	}
	return strings.Join(out, ","), nil
}

func validMap(p Path, spec Spec, raw string) (string, error) {
	if strings.TrimSpace(raw) == "" {
		return "", nil
	}
	pairs := strings.Split(raw, ",")
	if len(pairs) > maxOverrides {
		return "", fieldErr(p, "at most 32 entries")
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(pairs))
	for _, pr := range pairs {
		k, v, ok := strings.Cut(strings.TrimSpace(pr), "=")
		role, known := spec.id(k)
		if !ok || !known {
			return "", fieldErr(p, "unknown role "+text.Clean(k, maxKeyName))
		}
		c, ok := validColor(v)
		if !ok {
			return "", fieldErr(p, role+": use default, 0..255 or #rrggbb")
		}
		if !seen[role] {
			seen[role] = true
			out = append(out, role+"="+c)
		}
	}
	slices.Sort(out)
	return strings.Join(out, ","), nil
}

func validColor(v string) (string, bool) {
	v = strings.ToLower(strings.TrimSpace(v))
	if v == "default" {
		return v, true
	}
	if len(v) == 7 && v[0] == '#' {
		for i := 1; i < 7; i++ {
			if !(v[i] >= '0' && v[i] <= '9' || v[i] >= 'a' && v[i] <= 'f') {
				return "", false
			}
		}
		return v, true
	}
	n, err := strconv.Atoi(v)
	return strconv.Itoa(n), err == nil && n >= 0 && n <= 255
}

func toggles(canon string) []Toggle {
	if canon == "" {
		return nil
	}
	parts := strings.Split(canon, ",")
	out := make([]Toggle, 0, len(parts))
	for _, it := range parts {
		off := strings.HasPrefix(it, "!")
		out = append(out, Toggle{ID: strings.TrimPrefix(it, "!"), On: !off})
	}
	return out
}

func formatToggles(ts []Toggle) string {
	var b strings.Builder
	for i, t := range ts {
		if i > 0 {
			b.WriteByte(',')
		}
		if !t.On {
			b.WriteByte('!')
		}
		b.WriteString(t.ID)
	}
	return b.String()
}

func overrides(canon string) []Override {
	if canon == "" {
		return nil
	}
	parts := strings.Split(canon, ",")
	out := make([]Override, 0, len(parts))
	for _, pr := range parts {
		k, v, _ := strings.Cut(pr, "=")
		out = append(out, Override{Role: k, Color: v})
	}
	return out
}

func formatOverrides(ov []Override) string {
	parts := make([]string, len(ov))
	for i, o := range ov {
		parts[i] = o.Role + "=" + o.Color
	}
	return strings.Join(parts, ",")
}

func formatWidth(w Width) string {
	if w.Auto {
		return "auto"
	}
	return strconv.Itoa(w.Cols)
}

func parseWidth(canon string) Width {
	if canon == "auto" {
		return Width{Auto: true}
	}
	n, _ := strconv.Atoi(canon)
	return Width{Cols: n}
}

func enumName(p Path, i uint8) string {
	vals := SpecOf(p).Values
	if int(i) < len(vals) {
		return vals[i]
	}
	return ""
}

func enumIndex(p Path, v string) uint8 { return uint8(max(indexOf(SpecOf(p).Values, v), 0)) }

func Format(s *Settings, p Path) string {
	switch p {
	case PathVersion:
		return strconv.Itoa(Version)
	case PathThemeMode:
		return enumName(p, uint8(s.Theme.Mode))
	case PathThemeFamily:
		return enumName(p, uint8(s.Theme.Family))
	case PathThemeBackground:
		return enumName(p, uint8(s.Theme.Background))
	case PathThemeOverrides:
		return formatOverrides(s.Theme.Overrides)
	case PathLanguage:
		return s.Language
	case PathArtworkMode:
		return enumName(p, uint8(s.Artwork.Mode))
	case PathArtworkCacheMaxMB:
		return strconv.Itoa(s.Artwork.CacheMaxMB)
	case PathBackendKind:
		return s.Backend.Kind
	case PathCiderAPIBase:
		return s.Backend.Cider.APIBase
	case PathCiderTokenHeader:
		return s.Backend.Cider.TokenHeader
	case PathCiderStorefront:
		return s.Backend.Cider.Storefront
	case PathCiderAllowInsecureRemote:
		return strconv.FormatBool(s.Backend.Cider.AllowInsecureRemote)
	case PathCiderCAFile:
		return s.Backend.Cider.CAFile
	case PathCiderCheckListener:
		return strconv.FormatBool(s.Backend.Cider.CheckListener)
	case PathMPDAddress:
		return s.Backend.MPD.Address
	case PathMPDMusicDir:
		return s.Backend.MPD.MusicDir
	case PathMPRISPlayer:
		return s.Backend.MPRIS.Player
	case PathLyricsProviders:
		return formatToggles(s.Lyrics)
	case PathPollingProfile:
		return enumName(p, uint8(s.Polling.Profile))
	case PathPollingUnfocused:
		return enumName(p, uint8(s.Polling.Unfocused))
	case PathLayoutSidebarWidth:
		return formatWidth(s.Layout.SidebarWidth)
	case PathLayoutRightWidth:
		return formatWidth(s.Layout.RightWidth)
	case PathLayoutSearchBox:
		return strconv.FormatBool(s.Layout.SearchBox)
	case PathLayoutCover:
		return strconv.FormatBool(s.Layout.Cover)
	case PathLayoutSections:
		return formatToggles(s.Layout.Sections)
	case PathKeysTimeoutLen:
		return strconv.Itoa(s.Keys.TimeoutLen)
	case PathKeysWhichKey:
		return strconv.FormatBool(s.Keys.WhichKey)
	case PathKeysLegacyHints:
		return strconv.FormatBool(s.Keys.LegacyHints)
	case PathKeysClipboard:
		return enumName(p, uint8(s.Keys.Clipboard))
	case PathKeysIgnoreCase:
		return strconv.FormatBool(s.Keys.IgnoreCase)
	case PathKeysSmartCase:
		return strconv.FormatBool(s.Keys.SmartCase)
	case PathKeysWrapScan:
		return strconv.FormatBool(s.Keys.WrapScan)
	case PathKeysHLSearch:
		return strconv.FormatBool(s.Keys.HLSearch)
	case PathKeysIncSearch:
		return strconv.FormatBool(s.Keys.IncSearch)
	}
	return ""
}

func set(s *Settings, p Path, v string) {
	b := v == "true"
	n, _ := strconv.Atoi(v)
	switch p {
	case PathThemeMode:
		s.Theme.Mode = Mode(enumIndex(p, v))
	case PathThemeFamily:
		s.Theme.Family = Family(enumIndex(p, v))
	case PathThemeBackground:
		s.Theme.Background = Background(enumIndex(p, v))
	case PathThemeOverrides:
		s.Theme.Overrides = overrides(v)
	case PathLanguage:
		s.Language = v
	case PathArtworkMode:
		s.Artwork.Mode = ArtworkMode(enumIndex(p, v))
	case PathArtworkCacheMaxMB:
		s.Artwork.CacheMaxMB = n
	case PathBackendKind:
		s.Backend.Kind = v
	case PathCiderAPIBase:
		s.Backend.Cider.APIBase = v
	case PathCiderTokenHeader:
		s.Backend.Cider.TokenHeader = v
	case PathCiderStorefront:
		s.Backend.Cider.Storefront = v
	case PathCiderAllowInsecureRemote:
		s.Backend.Cider.AllowInsecureRemote = b
	case PathCiderCAFile:
		s.Backend.Cider.CAFile = v
	case PathCiderCheckListener:
		s.Backend.Cider.CheckListener = b
	case PathMPDAddress:
		s.Backend.MPD.Address = v
	case PathMPDMusicDir:
		s.Backend.MPD.MusicDir = v
	case PathMPRISPlayer:
		s.Backend.MPRIS.Player = v
	case PathLyricsProviders:
		s.Lyrics = toggles(v)
	case PathPollingProfile:
		s.Polling.Profile = Profile(enumIndex(p, v))
	case PathPollingUnfocused:
		s.Polling.Unfocused = Unfocused(enumIndex(p, v))
	case PathLayoutSidebarWidth:
		s.Layout.SidebarWidth = parseWidth(v)
	case PathLayoutRightWidth:
		s.Layout.RightWidth = parseWidth(v)
	case PathLayoutSearchBox:
		s.Layout.SearchBox = b
	case PathLayoutCover:
		s.Layout.Cover = b
	case PathLayoutSections:
		s.Layout.Sections = toggles(v)
	case PathKeysTimeoutLen:
		s.Keys.TimeoutLen = n
	case PathKeysWhichKey:
		s.Keys.WhichKey = b
	case PathKeysLegacyHints:
		s.Keys.LegacyHints = b
	case PathKeysClipboard:
		s.Keys.Clipboard = Clipboard(enumIndex(p, v))
	case PathKeysIgnoreCase:
		s.Keys.IgnoreCase = b
	case PathKeysSmartCase:
		s.Keys.SmartCase = b
	case PathKeysWrapScan:
		s.Keys.WrapScan = b
	case PathKeysHLSearch:
		s.Keys.HLSearch = b
	case PathKeysIncSearch:
		s.Keys.IncSearch = b
	}
}

func cloneSettings(s Settings) Settings {
	s.Theme.Overrides = append([]Override(nil), s.Theme.Overrides...)
	s.Lyrics = append([]Toggle(nil), s.Lyrics...)
	s.Layout.Sections = append([]Toggle(nil), s.Layout.Sections...)
	return s
}
