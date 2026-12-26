package tui

import (
	"image/color"

	"charm.land/lipgloss/v2"
)

// WHY: the nerd-level TUI earns a styling dependency (the user's call, mirroring agentic-office):
// lipgloss gives width-aware styling, borders and joins that raw SGR codes made fragile. The
// palette is the dark one — a developer's terminal is dark, and a light/dark switch is a follow-up
// if it ever matters. One color per layer so the eye finds a layer instantly: the learner's words
// cyan, the practice sentence bold green, guidance plain, the machine's own lines dim, difficulty
// and drops yellow, failures red.

var (
	cCyan   = lipgloss.Color("#56C8F4")
	cGreen  = lipgloss.Color("#3DDC97")
	cYellow = lipgloss.Color("#F4C356")
	cRed    = lipgloss.Color("#FF5F7E")
	cDim    = lipgloss.Color("#7F849C")
	cBorder = lipgloss.Color("#45475A")
	cAccent = lipgloss.Color("#A78BFA")
)

var (
	stLearner    = lipgloss.NewStyle().Foreground(cCyan)
	stLearnerBar = lipgloss.NewStyle().Foreground(cCyan).Bold(true)
	stPractice   = lipgloss.NewStyle().Bold(true).Foreground(cGreen)
	stCue        = lipgloss.NewStyle().Foreground(cYellow)
	stGloss      = lipgloss.NewStyle().Foreground(cDim).Italic(true)
	stTutorBar   = lipgloss.NewStyle().Foreground(cDim)
	stQuiet      = lipgloss.NewStyle().Foreground(cDim)
	stDifficulty = lipgloss.NewStyle().Foreground(cYellow)
	stDropped    = lipgloss.NewStyle().Foreground(cYellow).Faint(true)
	stFailure    = lipgloss.NewStyle().Foreground(cRed)
	stInput      = lipgloss.NewStyle().Bold(true)
	stBorder     = lipgloss.NewStyle().Foreground(cBorder)
	stLabel      = lipgloss.NewStyle().Bold(true).Foreground(cAccent)
	stKey        = lipgloss.NewStyle().Bold(true).Foreground(cAccent)
	stTitle      = lipgloss.NewStyle().Bold(true)
	stFaint      = lipgloss.NewStyle().Foreground(cDim)
	stWord       = lipgloss.NewStyle().Foreground(cGreen)
	stWarn       = lipgloss.NewStyle().Bold(true).Foreground(cYellow)
)

// WHY: a mic chip is a colored tag — the state the learner must see at a glance, standing out from
// the quiet header rather than hiding in it.
func micChip(text string, bg color.Color, fg string) string {
	return lipgloss.NewStyle().Bold(true).Background(bg).Foreground(lipgloss.Color(fg)).Render(" " + text + " ")
}
