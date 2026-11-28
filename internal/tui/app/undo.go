package app

type Undo struct {
	steps int
}

func newUndo(steps int) *Undo { return &Undo{steps: steps} }

func (u *Undo) Len() int { return 0 }
