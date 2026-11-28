package keymap

import "github.com/stiffis/lazycider/internal/i18n"

func bootstrapBindings() []Binding {
	list := CtxListLike | CtxNowPlaying.Bit()
	return []Binding{
		{Seq: MustSeq("<C-c>"), Action: ActQuit, Help: i18n.InputHelpQuit, Ctx: CtxAll, Modes: ModesAll},
		{Seq: MustSeq("j"), Action: ActDown, Counts: CountRepeat, Help: i18n.InputHelpDown, Ctx: CtxListLike, Modes: ModesNormal},
		{Seq: MustSeq("k"), Action: ActUp, Counts: CountRepeat, Help: i18n.InputHelpUp, Ctx: CtxListLike, Modes: ModesNormal},
		{Seq: MustSeq("gg"), Action: ActFirst, Counts: CountRepeat, Help: i18n.InputHelpFirst, Ctx: CtxListLike, Modes: ModesNormal},
		{Seq: MustSeq("G"), Action: ActLast, Counts: CountRepeat, Help: i18n.InputHelpLast, Ctx: CtxListLike, Modes: ModesNormal},
		{Seq: MustSeq("<CR>"), Action: ActOpen, Help: i18n.InputHelpOpen, Ctx: list, Modes: ModesNormal},
		{Seq: MustSeq("l"), Action: ActRight, Counts: CountRepeat, Help: i18n.InputHelpRight, Ctx: list, Modes: ModesNormal},
		{Seq: MustSeq("h"), Action: ActLeft, Counts: CountRepeat, Help: i18n.InputHelpLeft, Ctx: list, Modes: ModesNormal},
		{Seq: MustSeq("g/"), Action: ActCatalogSearch, Help: i18n.InputHelpCatalogSearch, Ctx: CtxAll, Modes: ModesNormal},
		{Seq: MustSeq("gl"), Action: ActLyrics, Help: i18n.InputHelpLyrics, Ctx: CtxAll, Modes: ModesNormal},
		{Seq: MustSeq("gq"), Action: ActUpNext, Help: i18n.InputHelpUpNext, Ctx: CtxAll, Modes: ModesNormal},
		{Seq: MustSeq("<C-w>l"), Action: ActPaneRight, Counts: CountRepeat, Help: i18n.InputHelpPaneRight, Ctx: CtxAll, Modes: ModesNormal},
		{Seq: MustSeq("<C-l>"), Action: ActPaneRight, Counts: CountRepeat, Help: i18n.InputHelpPaneRight, Ctx: CtxAll, Modes: ModesNormal},
		{Seq: MustSeq(":"), Action: ActCmdline, Help: i18n.InputHelpCmdline, Ctx: CtxAll, Modes: ModesNormal},
		{Seq: MustSeq("<Esc>"), Action: ActEscape, Help: i18n.InputHelpEscape, Ctx: CtxAll, Modes: ModesNormal | ModeOverlay.Bit()},
	}
}

func Bootstrap() *Table { return NewTable(bootstrapBindings()) }
