package keymap

const MaxCount = 9999

type Motion struct {
	Act Action
	N   int
}

type Invocation struct {
	Action Action
	Count  int
	Reg    rune
	Motion Motion
	Arg    rune
	Lo, Hi int
	Ranged bool
}

func ValidRegister(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r == '0' || r == '"' || r == '_' || r == '+'
}

func (i Invocation) N() int { return max(1, i.Count) }

type Result struct {
	Inv         Invocation
	Pending     bool
	Dropped     bool
	Unsupported bool
}

func (r Result) Fired() bool { return r.Inv.Action != ActNone && !r.Unsupported }
