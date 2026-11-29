package pane

import (
	"github.com/stiffis/lazycider/internal/ui/keymap"
	"github.com/stiffis/lazycider/internal/ui/listview"
)

func Motion(v *listview.View, inv keymap.Invocation) bool {
	n := inv.Count
	switch inv.Action {
	case keymap.ActDown, keymap.ActWordNext:
		v.Down(n)
	case keymap.ActUp, keymap.ActWordPrev:
		v.Up(n)
	case keymap.ActFirst:
		v.First(n)
	case keymap.ActLast:
		v.Last(n)
	case keymap.ActPercent:
		return v.Percent(n)
	case keymap.ActScreenTop:
		v.ScreenTop(n)
	case keymap.ActScreenMiddle:
		v.ScreenMiddle()
	case keymap.ActScreenBottom:
		v.ScreenBottom(n)
	case keymap.ActHalfDown:
		v.HalfDown(n)
	case keymap.ActHalfUp:
		v.HalfUp(n)
	case keymap.ActPageDown:
		v.PageDown(n)
	case keymap.ActPageUp:
		v.PageUp(n)
	case keymap.ActScrollDown:
		v.ScrollDown(n)
	case keymap.ActScrollUp:
		v.ScrollUp(n)
	case keymap.ActCenter:
		v.Center(n)
	case keymap.ActToTop:
		v.ToTop(n)
	case keymap.ActToBottom:
		v.ToBottom(n)
	default:
		return false
	}
	return true
}

func Sized(v listview.View, n, h int) listview.View {
	v.Len = max(0, n)
	v.SetHeight(h)
	return v
}
