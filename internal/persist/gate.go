package persist

type Gate struct {
	Loaded       bool
	Failed       bool
	ContextReady bool
}

func (g Gate) Allows() bool { return g.Loaded && !g.Failed && g.ContextReady }
