package i18n

const (
	InputHelpDown Key = AreaInput + iota
	InputHelpUp
	InputHelpFirst
	InputHelpLast
	InputHelpOpen
	InputHelpRight
	InputHelpLeft
	InputHelpCatalogSearch
	InputHelpLyrics
	InputHelpUpNext
	InputHelpPaneRight
	InputHelpCmdline
	InputHelpEscape
	InputHelpQuit
	InputHelpDownUp
	InputHelpFirstLast
	InputHelpPercent
	InputHelpScreenRows
	InputHelpBackInto
	InputHelpWord
	InputHelpRowEnds
	InputHelpParagraph
	InputHelpSection
	InputHelpHalfPage
	InputHelpPage
	InputHelpScrollLine
	InputHelpReposition
	InputHelpFoldToggle
	InputHelpFoldOpenClose
	InputHelpFoldAll
	InputHelpFoldMove
	InputHelpPaneSides
	InputHelpPaneVertical
	InputHelpPaneCycle
	InputHelpPanePrevious
	InputHelpPaneEnds
	InputHelpPaneClose
	InputHelpPaneOnly
	InputHelpPaneWidth
	InputHelpPaneHeight
	InputHelpPaneEqual
	InputHelpHistory
	InputHelpAlternate
	InputHelpPreview
	InputHelpHome
	InputHelpCurrent
	InputHelpSettings
	InputHelpPanels
	InputHelpTabs
	InputHelpRefresh
	InputHelpFind
	InputHelpMatch
	InputHelpStar
	InputHelpInsert
	InputHelpPlayPause
	InputHelpTrack
	InputHelpSeek
	InputHelpSeekLong
	InputHelpVolume
	InputHelpShuffle
	InputHelpRepeat
	InputHelpAutoplay
	InputHelpMute
	InputHelpFollow
	InputHelpPlayNextLater
	InputHelpRemove
	InputHelpUnpin
	InputHelpSuspend
	InputHelpRepeatCmd
	InputHelpZQuit
	InputHelpHelp
	InputHelpInfo
	InputHelpFileInfo
	InputHelpClose
	InputHelpValue
	InputHelpApply
	InputHelpEdit
	InputHelpIncrement
	InputHelpReset
	InputHelpConfirm
	InputHelpTitle
	InputHelpFooter
	InputHelpMore
	InputHelpCommandsTitle
	InputHelpOptionsTitle
	InputHelpJumpsTitle
	InputHelpInfoTitle
	InputCtxGeneral
	InputCtxTree
	InputCtxList
	InputCtxGrid
	InputCtxQueue
	InputCtxHistory
	InputCtxLyrics
	InputCtxNowPlaying
	InputCtxSettings
	InputCtxHelp
	InputGroupMotions
	InputGroupScrolling
	InputGroupFolds
	InputGroupPanes
	InputGroupPages
	InputGroupSearch
	InputGroupPlayback
	InputGroupToggles
	InputGroupQueue
	InputGroupCommands
	InputGroupSettings
	InputGroupConfirm
	InputMsgTypeQuit
	InputMsgGoBack
	InputMsgNoPrevSearch
	InputMsgPatternNotFound
	InputMsgSearchBackwardHint
	InputMsgNoNewerPage
	InputMsgNoOlderPage
	InputMsgCannotCloseLast
	InputMsgRefused
	InputMsgTokenHidden
	InputMsgTokenRefused
	InputMsgUnknownOption
	InputMsgInvalidArgument
	InputMsgArgumentRequired
	InputMsgNoPreviousCommand
	InputMsgConfirmRemove
	InputMsgConfirmClear
	InputMsgLegacyHint
	InputMsgFileInfo
	InputMsgNothingPlaying
	InputMsgNoSuchPage
	InputMsgNoHelp
	InputMsgOptionValue
	InputMsgOptionEnv
	InputMsgPinUnavailable
	InputCmdQuit
	InputCmdQuitForce
	InputCmdWrite
	InputCmdEdit
	InputCmdSearch
	InputCmdSet
	InputCmdOptions
	InputCmdColorscheme
	InputCmdLanguage
	InputCmdHelp
	InputCmdNohlsearch
	InputCmdGoto
	InputCmdLyrics
	InputCmdQueue
	InputCmdSeek
	InputCmdPin
	InputCmdJumps
	InputCmdRedraw
	InputHelpYank
	InputHelpPut
	InputHelpVisual
	InputHelpVisualSwap
	InputHelpVisualReselect
	InputHelpVisualLeave
	InputHelpDot
	InputHelpExchange
	InputHelpPlaySelection
	InputMsgYanked
	InputMsgNothingInRegister
	InputMsgNothingToRepeat
	InputMsgNoVisual
	InputGroupVisual
	InputHelpUndo
	InputMsgOldestChange
	InputMsgNewestChange
	InputMsgUndone
	InputMsgRedone
	InputHelpMark
	InputHelpJumpMark
	InputHelpMarksTitle
	InputMsgMarkNotSet
	InputMsgNoMarks
	InputMsgMarkNeedsPage
	InputCmdMarks
	InputCmdDelMarks
	InputCmdRegisters
	InputHelpRegistersTitle
	InputMsgRegisterItems
)

func inputNames() []string {
	return []string{
		InputHelpDown & areaMask:              "input.help.down",
		InputHelpUp & areaMask:                "input.help.up",
		InputHelpFirst & areaMask:             "input.help.first",
		InputHelpLast & areaMask:              "input.help.last",
		InputHelpOpen & areaMask:              "input.help.open",
		InputHelpRight & areaMask:             "input.help.right",
		InputHelpLeft & areaMask:              "input.help.left",
		InputHelpCatalogSearch & areaMask:     "input.help.catalog_search",
		InputHelpLyrics & areaMask:            "input.help.lyrics",
		InputHelpUpNext & areaMask:            "input.help.up_next",
		InputHelpPaneRight & areaMask:         "input.help.pane_right",
		InputHelpCmdline & areaMask:           "input.help.cmdline",
		InputHelpEscape & areaMask:            "input.help.escape",
		InputHelpQuit & areaMask:              "input.help.quit",
		InputHelpDownUp & areaMask:            "input.help.down_up",
		InputHelpFirstLast & areaMask:         "input.help.first_last",
		InputHelpPercent & areaMask:           "input.help.percent",
		InputHelpScreenRows & areaMask:        "input.help.screen_rows",
		InputHelpBackInto & areaMask:          "input.help.back_into",
		InputHelpWord & areaMask:              "input.help.word",
		InputHelpRowEnds & areaMask:           "input.help.row_ends",
		InputHelpParagraph & areaMask:         "input.help.paragraph",
		InputHelpSection & areaMask:           "input.help.section",
		InputHelpHalfPage & areaMask:          "input.help.half_page",
		InputHelpPage & areaMask:              "input.help.page",
		InputHelpScrollLine & areaMask:        "input.help.scroll_line",
		InputHelpReposition & areaMask:        "input.help.reposition",
		InputHelpFoldToggle & areaMask:        "input.help.fold_toggle",
		InputHelpFoldOpenClose & areaMask:     "input.help.fold_open_close",
		InputHelpFoldAll & areaMask:           "input.help.fold_all",
		InputHelpFoldMove & areaMask:          "input.help.fold_move",
		InputHelpPaneSides & areaMask:         "input.help.pane_sides",
		InputHelpPaneVertical & areaMask:      "input.help.pane_vertical",
		InputHelpPaneCycle & areaMask:         "input.help.pane_cycle",
		InputHelpPanePrevious & areaMask:      "input.help.pane_previous",
		InputHelpPaneEnds & areaMask:          "input.help.pane_ends",
		InputHelpPaneClose & areaMask:         "input.help.pane_close",
		InputHelpPaneOnly & areaMask:          "input.help.pane_only",
		InputHelpPaneWidth & areaMask:         "input.help.pane_width",
		InputHelpPaneHeight & areaMask:        "input.help.pane_height",
		InputHelpPaneEqual & areaMask:         "input.help.pane_equal",
		InputHelpHistory & areaMask:           "input.help.history",
		InputHelpAlternate & areaMask:         "input.help.alternate",
		InputHelpPreview & areaMask:           "input.help.preview",
		InputHelpHome & areaMask:              "input.help.home",
		InputHelpCurrent & areaMask:           "input.help.current",
		InputHelpSettings & areaMask:          "input.help.settings",
		InputHelpPanels & areaMask:            "input.help.panels",
		InputHelpTabs & areaMask:              "input.help.tabs",
		InputHelpRefresh & areaMask:           "input.help.refresh",
		InputHelpFind & areaMask:              "input.help.find",
		InputHelpMatch & areaMask:             "input.help.match",
		InputHelpStar & areaMask:              "input.help.star",
		InputHelpInsert & areaMask:            "input.help.insert",
		InputHelpPlayPause & areaMask:         "input.help.play_pause",
		InputHelpTrack & areaMask:             "input.help.track",
		InputHelpSeek & areaMask:              "input.help.seek",
		InputHelpSeekLong & areaMask:          "input.help.seek_long",
		InputHelpVolume & areaMask:            "input.help.volume",
		InputHelpShuffle & areaMask:           "input.help.shuffle",
		InputHelpRepeat & areaMask:            "input.help.repeat",
		InputHelpAutoplay & areaMask:          "input.help.autoplay",
		InputHelpMute & areaMask:              "input.help.mute",
		InputHelpFollow & areaMask:            "input.help.follow",
		InputHelpPlayNextLater & areaMask:     "input.help.play_next_later",
		InputHelpRemove & areaMask:            "input.help.remove",
		InputHelpUnpin & areaMask:             "input.help.unpin",
		InputHelpSuspend & areaMask:           "input.help.suspend",
		InputHelpRepeatCmd & areaMask:         "input.help.repeat_cmd",
		InputHelpZQuit & areaMask:             "input.help.z_quit",
		InputHelpHelp & areaMask:              "input.help.help",
		InputHelpInfo & areaMask:              "input.help.info",
		InputHelpFileInfo & areaMask:          "input.help.file_info",
		InputHelpClose & areaMask:             "input.help.close",
		InputHelpValue & areaMask:             "input.help.value",
		InputHelpApply & areaMask:             "input.help.apply",
		InputHelpEdit & areaMask:              "input.help.edit",
		InputHelpIncrement & areaMask:         "input.help.increment",
		InputHelpReset & areaMask:             "input.help.reset",
		InputHelpConfirm & areaMask:           "input.help.confirm",
		InputHelpTitle & areaMask:             "input.help.title",
		InputHelpFooter & areaMask:            "input.help.footer",
		InputHelpMore & areaMask:              "input.help.more",
		InputHelpCommandsTitle & areaMask:     "input.help.commands_title",
		InputHelpOptionsTitle & areaMask:      "input.help.options_title",
		InputHelpJumpsTitle & areaMask:        "input.help.jumps_title",
		InputHelpInfoTitle & areaMask:         "input.help.info_title",
		InputCtxGeneral & areaMask:            "input.ctx.general",
		InputCtxTree & areaMask:               "input.ctx.tree",
		InputCtxList & areaMask:               "input.ctx.list",
		InputCtxGrid & areaMask:               "input.ctx.grid",
		InputCtxQueue & areaMask:              "input.ctx.queue",
		InputCtxHistory & areaMask:            "input.ctx.history",
		InputCtxLyrics & areaMask:             "input.ctx.lyrics",
		InputCtxNowPlaying & areaMask:         "input.ctx.now_playing",
		InputCtxSettings & areaMask:           "input.ctx.settings",
		InputCtxHelp & areaMask:               "input.ctx.help",
		InputGroupMotions & areaMask:          "input.group.motions",
		InputGroupScrolling & areaMask:        "input.group.scrolling",
		InputGroupFolds & areaMask:            "input.group.folds",
		InputGroupPanes & areaMask:            "input.group.panes",
		InputGroupPages & areaMask:            "input.group.pages",
		InputGroupSearch & areaMask:           "input.group.search",
		InputGroupPlayback & areaMask:         "input.group.playback",
		InputGroupToggles & areaMask:          "input.group.toggles",
		InputGroupQueue & areaMask:            "input.group.queue",
		InputGroupCommands & areaMask:         "input.group.commands",
		InputGroupSettings & areaMask:         "input.group.settings",
		InputGroupConfirm & areaMask:          "input.group.confirm",
		InputMsgTypeQuit & areaMask:           "input.msg.type_quit",
		InputMsgGoBack & areaMask:             "input.msg.go_back",
		InputMsgNoPrevSearch & areaMask:       "input.msg.no_prev_search",
		InputMsgPatternNotFound & areaMask:    "input.msg.pattern_not_found",
		InputMsgSearchBackwardHint & areaMask: "input.msg.search_backward_hint",
		InputMsgNoNewerPage & areaMask:        "input.msg.no_newer_page",
		InputMsgNoOlderPage & areaMask:        "input.msg.no_older_page",
		InputMsgCannotCloseLast & areaMask:    "input.msg.cannot_close_last",
		InputMsgRefused & areaMask:            "input.msg.refused",
		InputMsgTokenHidden & areaMask:        "input.msg.token_hidden",
		InputMsgTokenRefused & areaMask:       "input.msg.token_refused",
		InputMsgUnknownOption & areaMask:      "input.msg.unknown_option",
		InputMsgInvalidArgument & areaMask:    "input.msg.invalid_argument",
		InputMsgArgumentRequired & areaMask:   "input.msg.argument_required",
		InputMsgNoPreviousCommand & areaMask:  "input.msg.no_previous_command",
		InputMsgConfirmRemove & areaMask:      "input.msg.confirm_remove",
		InputMsgConfirmClear & areaMask:       "input.msg.confirm_clear",
		InputMsgLegacyHint & areaMask:         "input.msg.legacy_hint",
		InputMsgFileInfo & areaMask:           "input.msg.file_info",
		InputMsgNothingPlaying & areaMask:     "input.msg.nothing_playing",
		InputMsgNoSuchPage & areaMask:         "input.msg.no_such_page",
		InputMsgNoHelp & areaMask:             "input.msg.no_help",
		InputMsgOptionValue & areaMask:        "input.msg.option_value",
		InputMsgOptionEnv & areaMask:          "input.msg.option_env",
		InputMsgPinUnavailable & areaMask:     "input.msg.pin_unavailable",
		InputCmdQuit & areaMask:               "input.cmd.quit",
		InputCmdQuitForce & areaMask:          "input.cmd.quit_force",
		InputCmdWrite & areaMask:              "input.cmd.write",
		InputCmdEdit & areaMask:               "input.cmd.edit",
		InputCmdSearch & areaMask:             "input.cmd.search",
		InputCmdSet & areaMask:                "input.cmd.set",
		InputCmdOptions & areaMask:            "input.cmd.options",
		InputCmdColorscheme & areaMask:        "input.cmd.colorscheme",
		InputCmdLanguage & areaMask:           "input.cmd.language",
		InputCmdHelp & areaMask:               "input.cmd.help",
		InputCmdNohlsearch & areaMask:         "input.cmd.nohlsearch",
		InputCmdGoto & areaMask:               "input.cmd.goto",
		InputCmdLyrics & areaMask:             "input.cmd.lyrics",
		InputCmdQueue & areaMask:              "input.cmd.queue",
		InputCmdSeek & areaMask:               "input.cmd.seek",
		InputCmdPin & areaMask:                "input.cmd.pin",
		InputCmdJumps & areaMask:              "input.cmd.jumps",
		InputCmdRedraw & areaMask:             "input.cmd.redraw",
		InputHelpYank & areaMask:              "input.help.yank",
		InputHelpPut & areaMask:               "input.help.put",
		InputHelpVisual & areaMask:            "input.help.visual",
		InputHelpVisualSwap & areaMask:        "input.help.visual_swap",
		InputHelpVisualReselect & areaMask:    "input.help.visual_reselect",
		InputHelpVisualLeave & areaMask:       "input.help.visual_leave",
		InputHelpDot & areaMask:               "input.help.dot",
		InputHelpExchange & areaMask:          "input.help.exchange",
		InputHelpPlaySelection & areaMask:     "input.help.play_selection",
		InputMsgYanked & areaMask:             "input.msg.yanked",
		InputMsgNothingInRegister & areaMask:  "input.msg.nothing_in_register",
		InputMsgNothingToRepeat & areaMask:    "input.msg.nothing_to_repeat",
		InputHelpUndo & areaMask:              "input.help.undo",
		InputMsgOldestChange & areaMask:       "input.msg.oldest_change",
		InputMsgNewestChange & areaMask:       "input.msg.newest_change",
		InputMsgUndone & areaMask:             "input.msg.undone",
		InputMsgRedone & areaMask:             "input.msg.redone",
		InputHelpMark & areaMask:              "input.help.mark",
		InputHelpJumpMark & areaMask:          "input.help.jump_mark",
		InputHelpMarksTitle & areaMask:        "input.help.marks_title",
		InputMsgMarkNotSet & areaMask:         "input.msg.mark_not_set",
		InputMsgNoMarks & areaMask:            "input.msg.no_marks",
		InputMsgMarkNeedsPage & areaMask:      "input.msg.mark_needs_page",
		InputCmdMarks & areaMask:              "input.cmd.marks",
		InputCmdDelMarks & areaMask:           "input.cmd.delmarks",
		InputCmdRegisters & areaMask:          "input.cmd.registers",
		InputHelpRegistersTitle & areaMask:    "input.help.registers_title",
		InputMsgRegisterItems & areaMask:      "input.msg.register_items",
		InputGroupVisual & areaMask:           "input.group.visual",
		InputMsgNoVisual & areaMask:           "input.msg.no_visual",
	}
}
