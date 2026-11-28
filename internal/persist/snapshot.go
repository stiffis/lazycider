package persist

import "github.com/stiffis/lazycider/internal/music"

type UI struct {
	Folds     []string
	Right     string
	UpNextTab string
}

type Snapshot struct {
	State       State
	Pins        []music.ItemRef
	UI          UI
	BackendKind string
}

func pinOf(r music.ItemRef) Pin { return Pin{Kind: uint8(r.Kind), Origin: uint8(r.Origin), ID: r.ID} }

func (p Pin) Ref() music.ItemRef {
	return music.ItemRef{Kind: music.Kind(p.Kind), Origin: music.Origin(p.Origin), ID: p.ID}
}

func (s Snapshot) Encode() State {
	st := s.State
	st.SchemaVersion = Schema
	st.Pins = st.Pins[:0:0]
	for _, r := range s.Pins {
		st.Pins = append(st.Pins, pinOf(r))
	}
	st.Folds, st.Right, st.UpNextTab = s.UI.Folds, s.UI.Right, s.UI.UpNextTab
	st.BackendKind = s.BackendKind
	return st
}

func SnapshotOf(st State) Snapshot {
	s := Snapshot{State: st, UI: UI{Folds: st.Folds, Right: st.Right, UpNextTab: st.UpNextTab}, BackendKind: st.BackendKind}
	for _, p := range st.Pins {
		s.Pins = append(s.Pins, p.Ref())
	}
	s.State.Pins, s.State.Folds, s.State.Right, s.State.UpNextTab, s.State.BackendKind = nil, nil, "", "", ""
	return s
}
