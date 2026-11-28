package app

import "github.com/stiffis/lazycider/internal/persist"

func (a *App) snapshotUI() persist.UI { return persist.UI{} }

func (a *App) restoreUI(ui persist.UI) {}
