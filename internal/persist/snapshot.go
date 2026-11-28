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
