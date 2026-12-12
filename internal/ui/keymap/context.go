package keymap

type Context uint8

const (
	CtxNone Context = iota
	CtxTree
	CtxList
	CtxHero
	CtxGrid
	CtxQueue
	CtxHistory
	CtxLyrics
	CtxNowPlaying
	CtxSettings
	CtxHelp
	CtxCmdline
	CtxConfirm
	ContextCount
)

type CtxSet uint32

func (c Context) Bit() CtxSet { return 1 << c }

func (s CtxSet) Has(c Context) bool { return s&c.Bit() != 0 }

const (
	CtxAll      CtxSet = 1<<ContextCount - 1
	CtxListLike        = CtxSet(1<<CtxTree | 1<<CtxList | 1<<CtxHero | 1<<CtxGrid | 1<<CtxQueue | 1<<CtxHistory | 1<<CtxLyrics | 1<<CtxSettings | 1<<CtxHelp)
	CtxItems           = CtxSet(1<<CtxTree | 1<<CtxList | 1<<CtxHero | 1<<CtxGrid | 1<<CtxQueue | 1<<CtxHistory)
	CtxFolds           = CtxSet(1<<CtxTree | 1<<CtxSettings)
)

type Mode uint8

const (
	ModeNormal Mode = iota
	ModeOperator
	ModeInsert
	ModeCmdline
	ModeConfirm
	ModeOverlay
	ModeVisual
	ModeCount
)

type ModeSet uint16

func (m Mode) Bit() ModeSet { return 1 << m }

func (s ModeSet) Has(m Mode) bool { return s&m.Bit() != 0 }

const (
	ModesAll    ModeSet = 1<<ModeCount - 1
	ModesNormal         = ModeSet(1 << ModeNormal)
)
