package keymap

import (
	"github.com/stiffis/lazycider/internal/caps"
	"github.com/stiffis/lazycider/internal/i18n"
)

const (
	ctxOpenable = CtxListLike&^CtxSet(1<<CtxSettings) | CtxSet(1<<CtxNowPlaying)
	ctxBackInto = CtxListLike&^CtxSet(1<<CtxSettings|1<<CtxHelp) | CtxSet(1<<CtxNowPlaying)
	ctxEnqueue  = CtxSet(1<<CtxList | 1<<CtxGrid | 1<<CtxHero | 1<<CtxHistory | 1<<CtxQueue)
	ctxWords    = CtxSet(1<<CtxGrid | 1<<CtxList)
	ctxParas    = CtxSet(1<<CtxLyrics | 1<<CtxList | 1<<CtxGrid)
	ctxSections = CtxSet(1<<CtxTree | 1<<CtxGrid | 1<<CtxSettings)
	ctxPreview  = CtxSet(1<<CtxTree | 1<<CtxGrid | 1<<CtxList)
	ctxTabs     = CtxSet(1<<CtxQueue | 1<<CtxHistory)
	ctxInfo     = CtxItems | CtxSet(1<<CtxNowPlaying)
	ctxInsert   = CtxSet(1<<CtxTree | 1<<CtxSettings)
	ctxQueue    = CtxSet(1 << CtxQueue)
	ctxTree     = CtxSet(1 << CtxTree)
	ctxSettings = CtxSet(1 << CtxSettings)
	ctxGrid     = CtxSet(1 << CtxGrid)
	ctxHelp     = CtxSet(1 << CtxHelp)
	ctxVisual   = CtxSet(1<<CtxList | 1<<CtxQueue | 1<<CtxHistory)
)

const (
	modesOverlay = ModeSet(1 << ModeOverlay)
	modesConfirm = ModeSet(1 << ModeConfirm)
	modesEscape  = ModesNormal | modesOverlay
	modesVisual  = ModeSet(1 << ModeVisual)
)

type row struct {
	seq    string
	act    Action
	counts CountKind
	help   i18n.Key
	ctx    CtxSet
	modes  ModeSet
	cap    caps.Set
}

func vimRows() []row {
	n, r, req := CountIgnore, CountRepeat, CountRequired
	all, ll := CtxAll, CtxListLike
	nm := ModesNormal
	return []row{
		{"<C-c>", ActQuit, n, i18n.InputHelpQuit, all, ModesAll, 0},
		{"j", ActDown, r, i18n.InputHelpDownUp, ll, nm, 0},
		{"k", ActUp, r, i18n.InputHelpDownUp, ll, nm, 0},
		{"<C-n>", ActDown, r, i18n.InputHelpDownUp, ll, nm, 0},
		{"<C-p>", ActUp, r, i18n.InputHelpDownUp, ll, nm, 0},
		{"gg", ActFirst, r, i18n.InputHelpFirstLast, ll, nm, 0},
		{"G", ActLast, r, i18n.InputHelpFirstLast, ll, nm, 0},
		{"<CR>", ActOpen, n, i18n.InputHelpOpen, ctxOpenable, nm, 0},
		{"l", ActRight, r, i18n.InputHelpBackInto, ctxBackInto, nm, 0},
		{"h", ActLeft, r, i18n.InputHelpBackInto, ctxBackInto, nm, 0},
		{"g/", ActCatalogSearch, n, i18n.InputHelpCatalogSearch, all, nm, 0},
		{"gl", ActLyrics, n, i18n.InputHelpPanels, all, nm, 0},
		{"gq", ActUpNext, n, i18n.InputHelpPanels, all, nm, 0},
		{"<C-w>l", ActPaneRight, r, i18n.InputHelpPaneSides, all, nm, 0},
		{"<C-l>", ActPaneRight, r, i18n.InputHelpPaneSides, all, nm, 0},
		{":", ActCmdline, n, i18n.InputHelpCmdline, all, nm, 0},
		{"<Esc>", ActEscape, n, i18n.InputHelpEscape, all, modesEscape, 0},

		{"%", ActPercent, req, i18n.InputHelpPercent, ll, nm, 0},
		{"H", ActScreenTop, r, i18n.InputHelpScreenRows, ll, nm, 0},
		{"M", ActScreenMiddle, n, i18n.InputHelpScreenRows, ll, nm, 0},
		{"L", ActScreenBottom, r, i18n.InputHelpScreenRows, ll, nm, 0},
		{"w", ActWordNext, r, i18n.InputHelpWord, ctxWords, nm, 0},
		{"b", ActWordPrev, r, i18n.InputHelpWord, ctxWords, nm, 0},
		{"0", ActRowStart, n, i18n.InputHelpRowEnds, ctxGrid, nm, 0},
		{"^", ActRowStart, n, i18n.InputHelpRowEnds, ctxGrid, nm, 0},
		{"$", ActRowEnd, n, i18n.InputHelpRowEnds, ctxGrid, nm, 0},
		{"{", ActParagraphPrev, r, i18n.InputHelpParagraph, ctxParas, nm, 0},
		{"}", ActParagraphNext, r, i18n.InputHelpParagraph, ctxParas, nm, 0},
		{"[[", ActSectionPrev, r, i18n.InputHelpSection, ctxSections, nm, 0},
		{"]]", ActSectionNext, r, i18n.InputHelpSection, ctxSections, nm, 0},

		{"<C-d>", ActHalfDown, r, i18n.InputHelpHalfPage, ll, nm, 0},
		{"<C-u>", ActHalfUp, r, i18n.InputHelpHalfPage, ll, nm, 0},
		{"<C-f>", ActPageDown, r, i18n.InputHelpPage, ll, nm, 0},
		{"<C-b>", ActPageUp, r, i18n.InputHelpPage, ll, nm, 0},
		{"<C-e>", ActScrollDown, r, i18n.InputHelpScrollLine, ll, nm, 0},
		{"<C-y>", ActScrollUp, r, i18n.InputHelpScrollLine, ll, nm, 0},
		{"zz", ActCenter, r, i18n.InputHelpReposition, ll, nm, 0},
		{"z.", ActCenter, r, i18n.InputHelpReposition, ll, nm, 0},
		{"zt", ActToTop, r, i18n.InputHelpReposition, ll, nm, 0},
		{"z<CR>", ActToTop, r, i18n.InputHelpReposition, ll, nm, 0},
		{"zb", ActToBottom, r, i18n.InputHelpReposition, ll, nm, 0},
		{"z-", ActToBottom, r, i18n.InputHelpReposition, ll, nm, 0},

		{"za", ActFoldToggle, n, i18n.InputHelpFoldToggle, CtxFolds, nm, 0},
		{"zo", ActFoldOpen, n, i18n.InputHelpFoldOpenClose, CtxFolds, nm, 0},
		{"zO", ActFoldOpen, n, i18n.InputHelpFoldOpenClose, CtxFolds, nm, 0},
		{"zc", ActFoldClose, n, i18n.InputHelpFoldOpenClose, CtxFolds, nm, 0},
		{"zC", ActFoldClose, n, i18n.InputHelpFoldOpenClose, CtxFolds, nm, 0},
		{"zR", ActFoldOpenAll, n, i18n.InputHelpFoldAll, CtxFolds, nm, 0},
		{"zM", ActFoldCloseAll, n, i18n.InputHelpFoldAll, CtxFolds, nm, 0},
		{"zj", ActFoldNext, r, i18n.InputHelpFoldMove, CtxFolds, nm, 0},
		{"zk", ActFoldPrev, r, i18n.InputHelpFoldMove, CtxFolds, nm, 0},

		{"<C-w>h", ActPaneLeft, r, i18n.InputHelpPaneSides, all, nm, 0},
		{"<C-h>", ActPaneLeft, r, i18n.InputHelpPaneSides, all, nm, 0},
		{"<C-w>j", ActPaneDown, r, i18n.InputHelpPaneVertical, all, nm, 0},
		{"<C-j>", ActPaneDown, r, i18n.InputHelpPaneVertical, all, nm, 0},
		{"<C-w>k", ActPaneUp, r, i18n.InputHelpPaneVertical, all, nm, 0},
		{"<C-k>", ActPaneUp, r, i18n.InputHelpPaneVertical, all, nm, 0},
		{"<C-w>w", ActPaneNext, r, i18n.InputHelpPaneCycle, all, nm, 0},
		{"<C-w><C-w>", ActPaneNext, r, i18n.InputHelpPaneCycle, all, nm, 0},
		{"<C-w>W", ActPanePrev, r, i18n.InputHelpPaneCycle, all, nm, 0},
		{"<C-w>p", ActPaneLast, n, i18n.InputHelpPanePrevious, all, nm, 0},
		{"<C-w>t", ActPaneTop, n, i18n.InputHelpPaneEnds, all, nm, 0},
		{"<C-w>b", ActPaneBottom, n, i18n.InputHelpPaneEnds, all, nm, 0},
		{"<C-w>c", ActPaneClose, n, i18n.InputHelpPaneClose, all, nm, 0},
		{"<C-w>q", ActPaneClose, n, i18n.InputHelpPaneClose, all, nm, 0},
		{"<C-w>o", ActPaneOnly, n, i18n.InputHelpPaneOnly, all, nm, 0},
		{"<C-w><lt>", ActPaneNarrower, r, i18n.InputHelpPaneWidth, all, nm, 0},
		{"<C-w>>", ActPaneWider, r, i18n.InputHelpPaneWidth, all, nm, 0},
		{"<C-w>=", ActPaneEqual, n, i18n.InputHelpPaneEqual, all, nm, 0},

		{"<C-o>", ActBack, r, i18n.InputHelpHistory, all, nm, 0},
		{"<BS>", ActBack, r, i18n.InputHelpHistory, all, nm, 0},
		{"<C-i>", ActForward, r, i18n.InputHelpHistory, all, nm, 0},
		{"<C-^>", ActAlternate, n, i18n.InputHelpAlternate, all, nm, 0},
		{"go", ActPreview, n, i18n.InputHelpPreview, ctxPreview, nm, 0},
		{"gh", ActHome, n, i18n.InputHelpHome, all, nm, 0},
		{"gc", ActCurrent, n, i18n.InputHelpCurrent, all, nm, 0},
		{"gs", ActSettings, n, i18n.InputHelpSettings, all, nm, 0},
		{"gt", ActTabNext, r, i18n.InputHelpTabs, ctxTabs, nm, 0},
		{"gT", ActTabPrev, r, i18n.InputHelpTabs, ctxTabs, nm, 0},
		{"R", ActRefresh, n, i18n.InputHelpRefresh, all, nm, 0},

		{"/", ActSearchForward, n, i18n.InputHelpFind, ll, nm, 0},
		{"?", ActSearchBackward, n, i18n.InputHelpFind, ll, nm, 0},
		{"n", ActMatchNext, r, i18n.InputHelpMatch, ll, nm, 0},
		{"N", ActMatchPrev, r, i18n.InputHelpMatch, ll, nm, 0},
		{"*", ActStarForward, r, i18n.InputHelpStar, CtxItems, nm, 0},
		{"#", ActStarBackward, r, i18n.InputHelpStar, CtxItems, nm, 0},
		{"i", ActInsert, n, i18n.InputHelpInsert, ctxInsert, nm, 0},

		{"<Space>", ActPlayPause, n, i18n.InputHelpPlayPause, all, nm, 0},
		{">", ActNextTrack, r, i18n.InputHelpTrack, all, nm, 0},
		{"<lt>", ActPrevTrack, r, i18n.InputHelpTrack, all, nm, 0},
		{"]s", ActSeekForward, r, i18n.InputHelpSeek, all, nm, caps.Seek},
		{"[s", ActSeekBack, r, i18n.InputHelpSeek, all, nm, caps.Seek},
		{"]S", ActSeekForwardLong, r, i18n.InputHelpSeekLong, all, nm, caps.Seek},
		{"[S", ActSeekBackLong, r, i18n.InputHelpSeekLong, all, nm, caps.Seek},
		{"+", ActVolumeUp, r, i18n.InputHelpVolume, all, nm, caps.Volume},
		{"=", ActVolumeUp, r, i18n.InputHelpVolume, all, nm, caps.Volume},
		{"-", ActVolumeDown, r, i18n.InputHelpVolume, all, nm, caps.Volume},
		{"_", ActVolumeDown, r, i18n.InputHelpVolume, all, nm, caps.Volume},

		{"yos", ActToggleShuffle, n, i18n.InputHelpShuffle, all, nm, caps.Shuffle},
		{"[os", ActShuffleOn, n, i18n.InputHelpShuffle, all, nm, caps.Shuffle},
		{"]os", ActShuffleOff, n, i18n.InputHelpShuffle, all, nm, caps.Shuffle},
		{"yor", ActCycleRepeat, n, i18n.InputHelpRepeat, all, nm, caps.Repeat},
		{"[or", ActRepeatAll, n, i18n.InputHelpRepeat, all, nm, caps.Repeat},
		{"]or", ActRepeatOff, n, i18n.InputHelpRepeat, all, nm, caps.Repeat},
		{"yoa", ActToggleAutoplay, n, i18n.InputHelpAutoplay, all, nm, caps.Autoplay},
		{"[oa", ActAutoplayOn, n, i18n.InputHelpAutoplay, all, nm, caps.Autoplay},
		{"]oa", ActAutoplayOff, n, i18n.InputHelpAutoplay, all, nm, caps.Autoplay},
		{"yom", ActToggleMute, n, i18n.InputHelpMute, all, nm, caps.Volume},
		{"[om", ActMuteOn, n, i18n.InputHelpMute, all, nm, caps.Volume},
		{"]om", ActMuteOff, n, i18n.InputHelpMute, all, nm, caps.Volume},
		{"yof", ActToggleFollow, n, i18n.InputHelpFollow, all, nm, 0},
		{"[of", ActFollowOn, n, i18n.InputHelpFollow, all, nm, 0},
		{"]of", ActFollowOff, n, i18n.InputHelpFollow, all, nm, 0},

		{"a", ActPlayNext, r, i18n.InputHelpPlayNextLater, ctxEnqueue, nm, caps.Enqueue},
		{"A", ActPlayLater, r, i18n.InputHelpPlayNextLater, ctxEnqueue, nm, caps.Enqueue},
		{"dd", ActRemove, r, i18n.InputHelpRemove, ctxQueue, nm, caps.QueueEdit},
		{"x", ActRemove, r, i18n.InputHelpRemove, ctxQueue, nm, caps.QueueEdit},
		{"dd", ActRemove, n, i18n.InputHelpUnpin, ctxTree, nm, 0},
		{"yy", ActYank, r, i18n.InputHelpYank, ctxVisual, nm, 0},
		{"Y", ActYank, r, i18n.InputHelpYank, ctxVisual, nm, 0},
		{"p", ActPut, r, i18n.InputHelpPut, ctxEnqueue, nm, caps.Enqueue},
		{"P", ActPutBefore, r, i18n.InputHelpPut, ctxEnqueue, nm, caps.Enqueue},
		{"]e", ActExchangeDown, r, i18n.InputHelpExchange, ctxQueue, nm, caps.QueueEdit},
		{"[e", ActExchangeUp, r, i18n.InputHelpExchange, ctxQueue, nm, caps.QueueEdit},
		{".", ActDot, r, i18n.InputHelpDot, all, nm, 0},
		{"u", ActUndo, r, i18n.InputHelpUndo, all, nm, 0},
		{"<C-r>", ActRedo, r, i18n.InputHelpUndo, all, nm, 0},
		{"V", ActVisual, n, i18n.InputHelpVisual, ctxVisual, nm, 0},
		{"v", ActVisual, n, i18n.InputHelpVisual, ctxVisual, nm, 0},
		{"gv", ActVisualReselect, n, i18n.InputHelpVisualReselect, ctxVisual, nm, 0},

		{"j", ActDown, r, i18n.InputHelpDownUp, ctxVisual, modesVisual, 0},
		{"k", ActUp, r, i18n.InputHelpDownUp, ctxVisual, modesVisual, 0},
		{"<C-n>", ActDown, r, i18n.InputHelpDownUp, ctxVisual, modesVisual, 0},
		{"<C-p>", ActUp, r, i18n.InputHelpDownUp, ctxVisual, modesVisual, 0},
		{"gg", ActFirst, r, i18n.InputHelpFirstLast, ctxVisual, modesVisual, 0},
		{"G", ActLast, r, i18n.InputHelpFirstLast, ctxVisual, modesVisual, 0},
		{"%", ActPercent, req, i18n.InputHelpPercent, ctxVisual, modesVisual, 0},
		{"H", ActScreenTop, r, i18n.InputHelpScreenRows, ctxVisual, modesVisual, 0},
		{"M", ActScreenMiddle, n, i18n.InputHelpScreenRows, ctxVisual, modesVisual, 0},
		{"L", ActScreenBottom, r, i18n.InputHelpScreenRows, ctxVisual, modesVisual, 0},
		{"<C-d>", ActHalfDown, r, i18n.InputHelpHalfPage, ctxVisual, modesVisual, 0},
		{"<C-u>", ActHalfUp, r, i18n.InputHelpHalfPage, ctxVisual, modesVisual, 0},
		{"<C-f>", ActPageDown, r, i18n.InputHelpPage, ctxVisual, modesVisual, 0},
		{"<C-b>", ActPageUp, r, i18n.InputHelpPage, ctxVisual, modesVisual, 0},
		{"zz", ActCenter, r, i18n.InputHelpReposition, ctxVisual, modesVisual, 0},
		{"zt", ActToTop, r, i18n.InputHelpReposition, ctxVisual, modesVisual, 0},
		{"zb", ActToBottom, r, i18n.InputHelpReposition, ctxVisual, modesVisual, 0},
		{"o", ActVisualSwap, n, i18n.InputHelpVisualSwap, ctxVisual, modesVisual, 0},
		{"y", ActYank, n, i18n.InputHelpYank, ctxVisual, modesVisual, 0},
		{"Y", ActYank, n, i18n.InputHelpYank, ctxVisual, modesVisual, 0},
		{"d", ActRemove, n, i18n.InputHelpRemove, ctxQueue, modesVisual, caps.QueueEdit},
		{"x", ActRemove, n, i18n.InputHelpRemove, ctxQueue, modesVisual, caps.QueueEdit},
		{"a", ActPlayNext, n, i18n.InputHelpPlayNextLater, ctxVisual, modesVisual, caps.Enqueue},
		{"A", ActPlayLater, n, i18n.InputHelpPlayNextLater, ctxVisual, modesVisual, caps.Enqueue},
		{"<CR>", ActOpen, n, i18n.InputHelpPlaySelection, ctxVisual, modesVisual, 0},
		{"<Esc>", ActEscape, n, i18n.InputHelpVisualLeave, ctxVisual, modesVisual, 0},
		{"V", ActEscape, n, i18n.InputHelpVisualLeave, ctxVisual, modesVisual, 0},
		{"v", ActEscape, n, i18n.InputHelpVisualLeave, ctxVisual, modesVisual, 0},

		{"<C-z>", ActSuspend, n, i18n.InputHelpSuspend, all, nm, 0},
		{"@:", ActRepeatCmdline, n, i18n.InputHelpRepeatCmd, all, nm, 0},
		{"@@", ActRepeatLast, n, i18n.InputHelpRepeatCmd, all, nm, 0},
		{"ZZ", ActSaveQuit, n, i18n.InputHelpZQuit, all, nm, 0},
		{"ZQ", ActQuitNoSave, n, i18n.InputHelpZQuit, all, nm, 0},
		{"g?", ActHelp, n, i18n.InputHelpHelp, all, nm, 0},
		{"<F1>", ActHelp, n, i18n.InputHelpHelp, all, nm, 0},
		{"K", ActInfo, n, i18n.InputHelpInfo, ctxInfo, nm, 0},
		{"<C-g>", ActFileInfo, n, i18n.InputHelpFileInfo, all, nm, 0},
		{"q", ActClose, n, i18n.InputHelpClose, all, nm, 0},

		{"h", ActValuePrev, r, i18n.InputHelpValue, ctxSettings, nm, 0},
		{"l", ActValueNext, r, i18n.InputHelpValue, ctxSettings, nm, 0},
		{"<CR>", ActApply, n, i18n.InputHelpApply, ctxSettings, nm, 0},
		{"cc", ActEdit, n, i18n.InputHelpEdit, ctxSettings, nm, 0},
		{"<C-a>", ActIncrement, r, i18n.InputHelpIncrement, ctxSettings, nm, 0},
		{"<C-x>", ActDecrement, r, i18n.InputHelpIncrement, ctxSettings, nm, 0},
		{"dd", ActReset, n, i18n.InputHelpReset, ctxSettings, nm, 0},

		{"j", ActDown, r, i18n.InputHelpDownUp, ctxHelp, modesOverlay, 0},
		{"k", ActUp, r, i18n.InputHelpDownUp, ctxHelp, modesOverlay, 0},
		{"<C-d>", ActHalfDown, r, i18n.InputHelpHalfPage, ctxHelp, modesOverlay, 0},
		{"<C-u>", ActHalfUp, r, i18n.InputHelpHalfPage, ctxHelp, modesOverlay, 0},
		{"<C-f>", ActPageDown, r, i18n.InputHelpPage, ctxHelp, modesOverlay, 0},
		{"<C-b>", ActPageUp, r, i18n.InputHelpPage, ctxHelp, modesOverlay, 0},
		{"gg", ActFirst, r, i18n.InputHelpFirstLast, ctxHelp, modesOverlay, 0},
		{"G", ActLast, r, i18n.InputHelpFirstLast, ctxHelp, modesOverlay, 0},
		{"/", ActSearchForward, n, i18n.InputHelpFind, ctxHelp, modesOverlay, 0},
		{"?", ActSearchBackward, n, i18n.InputHelpFind, ctxHelp, modesOverlay, 0},
		{"n", ActMatchNext, r, i18n.InputHelpMatch, ctxHelp, modesOverlay, 0},
		{"N", ActMatchPrev, r, i18n.InputHelpMatch, ctxHelp, modesOverlay, 0},
		{"q", ActClose, n, i18n.InputHelpClose, ctxHelp, modesOverlay, 0},
		{"g?", ActClose, n, i18n.InputHelpClose, ctxHelp, modesOverlay, 0},
		{"<F1>", ActClose, n, i18n.InputHelpClose, ctxHelp, modesOverlay, 0},

		{"y", ActConfirmYes, n, i18n.InputHelpConfirm, all, modesConfirm, 0},
	}
}

type opRow struct {
	op     string
	act    Action
	help   i18n.Key
	ctx    CtxSet
	cap    caps.Set
	motion []string
	acts   []Action
}

func operatorRows() []opRow {
	motions := []string{"j", "k", "gg", "G", "{", "}", "H", "L", "<C-d>", "<C-u>"}
	acts := []Action{ActDown, ActUp, ActFirst, ActLast, ActParagraphPrev, ActParagraphNext, ActScreenTop, ActScreenBottom, ActHalfDown, ActHalfUp}
	return []opRow{
		{"y", ActYank, i18n.InputHelpYank, ctxVisual, 0, motions, acts},
		{"d", ActRemove, i18n.InputHelpRemove, ctxQueue, caps.QueueEdit, motions, acts},
	}
}

func vimBindings() []Binding {
	rows := vimRows()
	out := make([]Binding, 0, len(rows)+20)
	for _, r := range rows {
		out = append(out, Binding{Seq: MustSeq(r.seq), Action: r.act, Counts: r.counts, Help: r.help, Ctx: r.ctx, Modes: r.modes, Cap: r.cap})
	}
	out = append(out,
		Binding{Seq: MustSeq("m"), Action: ActMark, Arg: ArgMark, Help: i18n.InputHelpMark, Ctx: CtxAll, Modes: ModesNormal},
		Binding{Seq: MustSeq("'"), Action: ActJumpMark, Arg: ArgJump, Help: i18n.InputHelpJumpMark, Ctx: CtxAll, Modes: ModesNormal},
		Binding{Seq: MustSeq("`"), Action: ActJumpMark, Arg: ArgJump, Help: i18n.InputHelpJumpMark, Ctx: CtxAll, Modes: ModesNormal},
	)
	for _, o := range operatorRows() {
		for i, m := range o.motion {
			out = append(out, Binding{Seq: MustSeq(o.op + m), Action: o.act, Motion: o.acts[i], Counts: CountRepeat, Help: o.help, Ctx: o.ctx, Modes: ModesNormal, Cap: o.cap})
		}
	}
	return out
}

func DefaultVim() *Table {
	t := NewTable(vimBindings())
	t.full = true
	return t
}

func (t *Table) Full() bool { return t != nil && t.full }
