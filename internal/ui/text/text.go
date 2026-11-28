package text

func Width(s string) int { return width(s) }

func Fit(s string, w int) string { return fit(s, w) }

func Truncate(s string, w int) string { return truncateTo(s, w) }

func Pad(s string, w int) string { return padTo(s, w) }

func AppendFit(dst []byte, s string, w int) []byte { return appendFit(dst, s, w) }
