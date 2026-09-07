package tui

import "github.com/charmbracelet/lipgloss"

var (
	// ANSI slots deliberately inherit the active terminal palette. With a
	// Gruvbox terminal theme these resolve to its own bg, fg and accent tones.
	gruvBg         = lipgloss.Color("0")
	gruvSurface    = lipgloss.Color("0")
	gruvRaised     = lipgloss.Color("8")
	gruvFg         = lipgloss.Color("7")
	gruvBright     = lipgloss.Color("15")
	gruvYellow     = lipgloss.Color("9")
	gruvAqua       = lipgloss.Color("6")
	gruvGray       = lipgloss.Color("8")
	gruvOrange     = lipgloss.Color("3")
	gruvGreen      = lipgloss.Color("2")
	gruvPanelFocus = lipgloss.Color("9")
	gruvDivider    = lipgloss.Color("8")
	gruvSearchBg   = lipgloss.Color("8")
)
