package persist

import "github.com/stiffis/lazycider/internal/music"

type UI struct {
	Folds     []string
	Right     string
	UpNextTab string
	Marks     []Mark
}

type Snapshot struct {
	State       State
	Pins        []music.ItemRef
	PinMarks    []rune
	UI          UI
	BackendKind string
}

func pinOf(r music.ItemRef, mark rune) Pin {
	p := Pin{Kind: uint8(r.Kind), Origin: uint8(r.Origin), ID: r.ID}
	if mark >= 'A' && mark <= 'Z' {
		p.Mark = string(mark)
	}
	return p
}

func (p Pin) Letter() rune {
	if len(p.Mark) == 1 {
		return rune(p.Mark[0])
	}
	return 0
}

func (p Pin) Ref() music.ItemRef {
	return music.ItemRef{Kind: music.Kind(p.Kind), Origin: music.Origin(p.Origin), ID: p.ID}
}

func (s Snapshot) Encode() State {
	st := s.State
	st.SchemaVersion = Schema
	st.Pins = st.Pins[:0:0]
	for i, r := range s.Pins {
		var mark rune
		if i < len(s.PinMarks) {
			mark = s.PinMarks[i]
		}
		st.Pins = append(st.Pins, pinOf(r, mark))
	}
	st.Folds, st.Right, st.UpNextTab, st.Marks = s.UI.Folds, s.UI.Right, s.UI.UpNextTab, s.UI.Marks
	st.BackendKind = s.BackendKind
	return st
}

func SnapshotOf(st State) Snapshot {
	s := Snapshot{State: st, UI: UI{Folds: st.Folds, Right: st.Right, UpNextTab: st.UpNextTab, Marks: st.Marks}, BackendKind: st.BackendKind}
	for _, p := range st.Pins {
		s.Pins = append(s.Pins, p.Ref())
		s.PinMarks = append(s.PinMarks, p.Letter())
	}
	s.State.Pins, s.State.Folds, s.State.Right, s.State.UpNextTab, s.State.BackendKind, s.State.Marks = nil, nil, "", "", "", nil
	return s
}
