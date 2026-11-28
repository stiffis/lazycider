package keymap

const MaxCount = 9999

const (
	MotionNone uint8 = iota
	MotionLines
)

type Motion struct {
	Kind uint8
	N    int
}

type Invocation struct {
	Action Action
	Count  int
	Reg    rune
	Motion Motion
	Arg    rune
}

func (i Invocation) N() int { return max(1, i.Count) }

type Result struct {
	Inv         Invocation
	Pending     bool
	Dropped     bool
	Unsupported bool
}

func (r Result) Fired() bool { return r.Inv.Action != ActNone && !r.Unsupported }
