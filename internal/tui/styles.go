package tui

import "github.com/charmbracelet/lipgloss"

// Colour palette — works on both light and dark terminals.
var (
	colAccent  = lipgloss.Color("#38bdf8") // sky-400
	colBorder  = lipgloss.Color("#334155") // slate-700
	colActive  = lipgloss.Color("#0ea5e9") // sky-500
	colError   = lipgloss.Color("#f87171") // red-400
	colMuted   = lipgloss.Color("#64748b") // slate-500
	colBg      = lipgloss.Color("#0f172a") // slate-900
	colHeader  = lipgloss.Color("#1e293b") // slate-800
	colFmt     = lipgloss.Color("#334155") // slate-700 (inactive format badge)
	colFmtText = lipgloss.Color("#cbd5e1") // slate-300
	colFmtAct  = lipgloss.Color("#0ea5e9") // sky-500 (active format badge)
	colWhite   = lipgloss.Color("#f1f5f9") // slate-100
	colViNorm  = lipgloss.Color("#7c3aed") // violet-600
	colViIns   = lipgloss.Color("#059669") // emerald-600
)

// Pane border — dim when not focused.
var (
	paneStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colBorder).
			Padding(0, 1)

	activePaneStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colActive).
			Padding(0, 1)
)

// Header / status bar.
var (
	headerStyle = lipgloss.NewStyle().
			Background(colHeader).
			Foreground(colFmtText).
			Padding(0, 1)

	fmtBadge = lipgloss.NewStyle().
			Background(colFmt).
			Foreground(colFmtText).
			Padding(0, 1).
			Bold(false)

	fmtBadgeActive = lipgloss.NewStyle().
			Background(colFmtAct).
			Foreground(colWhite).
			Padding(0, 1).
			Bold(true)

	labelStyle = lipgloss.NewStyle().
			Foreground(colMuted).
			Padding(0, 1)

	statusBarStyle = lipgloss.NewStyle().
			Background(colHeader).
			Foreground(colMuted).
			Padding(0, 1)

	errorStyle = lipgloss.NewStyle().
			Foreground(colError).
			Underline(true)

	// Vi mode indicators.
	viNormalStyle = lipgloss.NewStyle().
			Background(colViNorm).
			Foreground(colWhite).
			Bold(true).
			Padding(0, 1)

	viInsertStyle = lipgloss.NewStyle().
			Background(colViIns).
			Foreground(colWhite).
			Bold(true).
			Padding(0, 1)

	// Save-file prompt overlay.
	promptStyle = lipgloss.NewStyle().
			Background(colHeader).
			Foreground(colFmtText).
			Padding(0, 1)
)

// Input pane: cursor block and line-number gutter.
var (
	// inputCursorStyle renders the character under the editing cursor as a
	// reverse-video block, matching the conventional terminal cursor look.
	inputCursorStyle = lipgloss.NewStyle().Reverse(true)

	// lineNumStyle styles the numeric line-number in the gutter.
	lineNumStyle = lipgloss.NewStyle().Foreground(colMuted)

	// lineNumSepStyle styles the " │ " separator between gutter and content.
	lineNumSepStyle = lipgloss.NewStyle().Foreground(colBorder)
)

// divider returns a vertical separator character.
func divider() string {
	return lipgloss.NewStyle().Foreground(colBorder).Render("│")
}
