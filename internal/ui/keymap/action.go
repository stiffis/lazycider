package keymap

type Action uint16

const ActNone Action = 0

const (
	areaMotion   Action = 1 << 8
	areaScroll   Action = 2 << 8
	areaFold     Action = 3 << 8
	areaPane     Action = 4 << 8
	areaPage     Action = 5 << 8
	areaSearch   Action = 6 << 8
	areaPlayback Action = 7 << 8
	areaToggle   Action = 8 << 8
	areaQueue    Action = 9 << 8
	areaMode     Action = 10 << 8
	areaSettings Action = 11 << 8
	areaConfirm  Action = 12 << 8
)

const (
	ActDown Action = areaMotion + iota
	ActUp
	ActLeft
	ActRight
	ActFirst
	ActLast
	ActPercent
	ActScreenTop
	ActScreenMiddle
	ActScreenBottom
	ActWordNext
	ActWordPrev
	ActRowStart
	ActRowEnd
	ActParagraphPrev
	ActParagraphNext
	ActSectionPrev
	ActSectionNext
)

const (
	ActHalfDown Action = areaScroll + iota
	ActHalfUp
	ActPageDown
	ActPageUp
	ActScrollDown
	ActScrollUp
	ActCenter
	ActToTop
	ActToBottom
)

const (
	ActFoldToggle Action = areaFold + iota
	ActFoldOpen
	ActFoldClose
	ActFoldOpenAll
	ActFoldCloseAll
	ActFoldNext
	ActFoldPrev
)

const (
	ActPaneLeft Action = areaPane + iota
	ActPaneDown
	ActPaneUp
	ActPaneRight
	ActPaneNext
	ActPanePrev
	ActPaneLast
	ActPaneTop
	ActPaneBottom
	ActPaneClose
	ActPaneOnly
	ActPaneNarrower
	ActPaneWider
	ActPaneTaller
	ActPaneShorter
	ActPaneEqual
)

const (
	ActOpen Action = areaPage + iota
	ActBack
	ActForward
	ActAlternate
	ActPreview
	ActHome
	ActCurrent
	ActSettings
	ActLyrics
	ActUpNext
	ActTabNext
	ActTabPrev
	ActRefresh
	ActMark
	ActJumpMark
)

const (
	ActSearchForward Action = areaSearch + iota
	ActSearchBackward
	ActMatchNext
	ActMatchPrev
	ActStarForward
	ActStarBackward
	ActCatalogSearch
	ActInsert
)

const (
	ActPlayPause Action = areaPlayback + iota
	ActNextTrack
	ActPrevTrack
	ActSeekForward
	ActSeekBack
	ActSeekForwardLong
	ActSeekBackLong
	ActVolumeUp
	ActVolumeDown
	ActPlay
)

const (
	ActToggleShuffle Action = areaToggle + iota
	ActShuffleOn
	ActShuffleOff
	ActCycleRepeat
	ActRepeatAll
	ActRepeatOff
	ActToggleAutoplay
	ActAutoplayOn
	ActAutoplayOff
	ActToggleMute
	ActMuteOn
	ActMuteOff
	ActToggleFollow
	ActFollowOn
	ActFollowOff
)

const (
	ActPlayNext Action = areaQueue + iota
	ActPlayLater
	ActRemove
	ActYank
	ActPut
	ActPutBefore
	ActExchangeDown
	ActExchangeUp
	ActDot
	ActUndo
	ActRedo
)

const (
	ActQuit Action = areaMode + iota
	ActCmdline
	ActEscape
	ActHelp
	ActInfo
	ActFileInfo
	ActClose
	ActSaveQuit
	ActQuitNoSave
	ActRepeatCmdline
	ActRepeatLast
	ActSuspend
	ActVisual
	ActVisualSwap
	ActVisualReselect
)

const (
	ActValuePrev Action = areaSettings + iota
	ActValueNext
	ActApply
	ActEdit
	ActIncrement
	ActDecrement
	ActReset
)

const (
	ActConfirmYes Action = areaConfirm + iota
	ActConfirmNo
)

func (a Action) Area() uint8 { return uint8(a >> 8) }
