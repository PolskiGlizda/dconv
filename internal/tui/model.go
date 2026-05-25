// Package tui implements the interactive split-screen TUI for dconv.
//
// Layout:
//
//	┌ header: input-format selector ──────────── output-format selector ─┐
//	│ left: textarea (editable)  │  right: viewport (syntax-highlighted)  │
//	│                             │                                        │
//	└ status bar: errors / hints / vi mode indicator ────────────────────┘
package tui

import (
	"bytes"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/PolskiGlizda/dconv/internal/convert"
	"github.com/PolskiGlizda/dconv/internal/format"
	"github.com/PolskiGlizda/dconv/internal/highlight"
	"github.com/atotto/clipboard"
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// ── messages ────────────────────────────────────────────────────────────────

// debounceMsg is sent 150 ms after the last keystroke.
type debounceMsg struct{ version int }

// convertResultMsg carries the conversion result back to Update.
type convertResultMsg struct {
	output string // ANSI-coloured, ready for viewport
	err    string // "" if success
}

// saveCompleteMsg is sent after a file save attempt.
type saveCompleteMsg struct{ err error }

// ── model ────────────────────────────────────────────────────────────────────

// Model is the root Bubble Tea model for the dconv TUI.
type Model struct {
	width, height int

	// Panes.
	inputPane  textarea.Model
	outputPane viewport.Model

	// Format state.
	inputFmt  format.Format
	outputFmt format.Format

	// Conversion.
	converter    *convert.Converter
	opts         convert.Options
	inputVersion int   // incremented on every keystroke
	outputRaw    string // plain output (for clipboard/save)
	lastErr      string

	// Vi mode.
	editorMode EditorMode
	viState    ViState
	pendingG   bool // true after first 'g' in normal mode

	// Save-file prompt.
	savingFile bool
	saveInput  textinput.Model
}

// allFormats is the ordered list of formats available in the format selector.
var allFormats = format.All()

// New creates a ready-to-use TUI model.
func New(inputFmt, outputFmt format.Format, opts convert.Options, mode EditorMode) Model {
	// Input pane.
	ta := textarea.New()
	ta.Placeholder = "Paste or type input here…"
	ta.ShowLineNumbers = false // we draw our own highlighted line numbers
	ta.CharLimit = 0 // unlimited
	ta.SetWidth(40)
	ta.SetHeight(20)
	ta.Focus()

	// Output pane.
	vp := viewport.New(40, 20)
	vp.SetContent("(output will appear here)")

	// Save-file prompt.
	si := textinput.New()
	si.Placeholder = "output filename"
	si.Width = 40

	m := Model{
		inputPane:   ta,
		outputPane:  vp,
		inputFmt:    inputFmt,
		outputFmt:   outputFmt,
		converter:   convert.New(),
		opts:        opts,
		editorMode:  mode,
		viState:     ViInsert, // start in insert mode even for vi
		saveInput:   si,
	}

	if mode == ModeVi {
		// Start in NORMAL mode for vi.
		m.viState = ViNormal
		m.inputPane.KeyMap = viNormalKeyMap()
	}

	return m
}

// Init implements tea.Model.
func (m Model) Init() tea.Cmd {
	return textarea.Blink
}

// ── Update ───────────────────────────────────────────────────────────────────

// Update implements tea.Model.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {

	// ── window resize ──────────────────────────────────────────────────────
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.updateSizes()
		return m, nil

	// ── debounce tick ──────────────────────────────────────────────────────
	case debounceMsg:
		if msg.version == m.inputVersion {
			res := m.runConversion()
			return m.Update(res)
		}
		return m, nil

	// ── conversion result ──────────────────────────────────────────────────
	case convertResultMsg:
		m.lastErr = msg.err
		if msg.err == "" {
			m.outputRaw = stripANSI(msg.output)
			m.outputPane.SetContent(msg.output)
			m.outputPane.GotoTop()
		} else {
			m.outputPane.SetContent(errorStyle.Render(msg.err))
		}
		return m, nil

	// ── save result ────────────────────────────────────────────────────────
	case saveCompleteMsg:
		if msg.err != nil {
			m.lastErr = "save failed: " + msg.err.Error()
		} else {
			m.lastErr = ""
		}
		m.savingFile = false
		return m, nil

	// ── key events ────────────────────────────────────────────────────────
	case tea.KeyMsg:
		return m.handleKey(msg)
	}

	// Propagate to sub-models.
	var vpCmd tea.Cmd
	m.outputPane, vpCmd = m.outputPane.Update(msg)
	cmds = append(cmds, vpCmd)

	return m, tea.Batch(cmds...)
}

// handleKey routes key events to the right handler.
func (m Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	// Save-file prompt is open: route all keys to the textinput.
	if m.savingFile {
		return m.handleSaveKey(msg)
	}

	// Global shortcuts (work in all modes).
	switch msg.Type {
	case tea.KeyCtrlC:
		return m, tea.Quit

	case tea.KeyPgUp:
		m.outputPane.ScrollUp(m.outputPane.Height / 2)
		return m, nil

	case tea.KeyPgDown:
		m.outputPane.ScrollDown(m.outputPane.Height / 2)
		return m, nil

	case tea.KeyTab:
		m.outputFmt = cycleFormat(m.outputFmt, 1)
		return m.triggerConversion()

	case tea.KeyShiftTab:
		m.inputFmt = cycleFormat(m.inputFmt, 1)
		return m.triggerConversion()
	}

	// Ctrl combos handled before mode dispatch.
	switch msg.String() {
	case "ctrl+y":
		if m.outputRaw != "" {
			_ = clipboard.WriteAll(m.outputRaw)
			m.lastErr = "" // clear any previous error
		}
		return m, nil

	case "ctrl+s":
		return m.openSavePrompt()
	}

	// Vi mode dispatch.
	if m.editorMode == ModeVi {
		if m.viState == ViNormal {
			return m.handleViNormal(msg)
		}
		// Vi insert: check for Esc.
		if msg.Type == tea.KeyEsc {
			m.viState = ViNormal
			m.inputPane.KeyMap = viNormalKeyMap()
			return m, nil
		}
	}

	// Default / Emacs / Vi-insert: pass to textarea.
	return m.passToTextarea(msg)
}

// passToTextarea forwards a key to the textarea and schedules a debounced
// conversion if the text value changed.
func (m Model) passToTextarea(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	before := m.inputPane.Value()
	var taCmd tea.Cmd
	m.inputPane, taCmd = m.inputPane.Update(msg)
	after := m.inputPane.Value()

	var cmds []tea.Cmd
	cmds = append(cmds, taCmd)

	if after != before {
		return m.triggerConversionWith(cmds...)
	}
	return m, tea.Batch(cmds...)
}

// handleViNormal processes a single key press while vi is in normal mode.
func (m Model) handleViNormal(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	k := msg.String()

	// Quit.
	if k == "q" || k == "ctrl+c" {
		return m, tea.Quit
	}

	switch k {
	// ── mode switch ──────────────────────────────────────────────────────
	case "i":
		m.viState = ViInsert
		m.inputPane.KeyMap = defaultKeyMap()
	case "a":
		m.viState = ViInsert
		m.inputPane.KeyMap = defaultKeyMap()
		m.inputPane, _ = m.inputPane.Update(tea.KeyMsg{Type: tea.KeyRight})
	case "A":
		m.viState = ViInsert
		m.inputPane.KeyMap = defaultKeyMap()
		m.inputPane.CursorEnd()
	case "o":
		m.viState = ViInsert
		m.inputPane.KeyMap = defaultKeyMap()
		m.inputPane.CursorEnd()
		m.inputPane, _ = m.inputPane.Update(tea.KeyMsg{Type: tea.KeyEnter})
	case "O":
		m.viState = ViInsert
		m.inputPane.KeyMap = defaultKeyMap()
		m.inputPane.CursorStart()
		m.inputPane, _ = m.inputPane.Update(tea.KeyMsg{Type: tea.KeyEnter})
		m.inputPane, _ = m.inputPane.Update(tea.KeyMsg{Type: tea.KeyUp})

	// ── character movement ───────────────────────────────────────────────
	case "h", "left":
		m.inputPane, _ = m.inputPane.Update(tea.KeyMsg{Type: tea.KeyLeft})
	case "l", "right":
		m.inputPane, _ = m.inputPane.Update(tea.KeyMsg{Type: tea.KeyRight})

	// ── line movement ────────────────────────────────────────────────────
	case "j", "down":
		m.inputPane.CursorDown()
	case "k", "up":
		m.inputPane.CursorUp()

	// ── word movement ────────────────────────────────────────────────────
	case "w":
		m.inputPane, _ = m.inputPane.Update(tea.KeyMsg{Type: tea.KeyRight, Alt: true})
	case "b":
		m.inputPane, _ = m.inputPane.Update(tea.KeyMsg{Type: tea.KeyLeft, Alt: true})

	// ── line start / end ─────────────────────────────────────────────────
	case "0", "home":
		m.inputPane.CursorStart()
	case "$", "end":
		m.inputPane.CursorEnd()

	// ── document start / end (gg / G) ────────────────────────────────────
	case "g":
		if m.pendingG {
			m.pendingG = false
			for m.inputPane.Line() > 0 {
				m.inputPane.CursorUp()
			}
			m.inputPane.CursorStart()
		} else {
			m.pendingG = true
		}
		return m, nil // early return — don't reset pendingG yet

	case "G":
		m.pendingG = false
		lineCount := m.inputPane.LineCount()
		for m.inputPane.Line() < lineCount-1 {
			m.inputPane.CursorDown()
		}
		m.inputPane.CursorEnd()

	// ── deletion ─────────────────────────────────────────────────────────
	case "x":
		before := m.inputPane.Value()
		m.inputPane, _ = m.inputPane.Update(tea.KeyMsg{Type: tea.KeyDelete})
		if m.inputPane.Value() != before {
			return m.triggerConversion()
		}

	// ── escape (already in normal — no-op) ───────────────────────────────
	case "esc":
		// no-op

	default:
		// Unknown key in normal mode — ignored (no text insertion).
	}

	m.pendingG = false
	return m, nil
}

// ── Save-file prompt ─────────────────────────────────────────────────────────

func (m Model) openSavePrompt() (tea.Model, tea.Cmd) {
	m.savingFile = true
	m.saveInput.SetValue("")
	cmd := m.saveInput.Focus()
	return m, cmd
}

func (m Model) handleSaveKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyEsc, tea.KeyCtrlC:
		m.savingFile = false
		m.saveInput.Blur()
		return m, nil

	case tea.KeyEnter:
		path := strings.TrimSpace(m.saveInput.Value())
		m.savingFile = false
		m.saveInput.Blur()
		if path == "" {
			return m, nil
		}
		content := m.outputRaw
		return m, func() tea.Msg {
			err := os.WriteFile(path, []byte(content), 0o644)
			return saveCompleteMsg{err: err}
		}
	}

	var tiCmd tea.Cmd
	m.saveInput, tiCmd = m.saveInput.Update(msg)
	return m, tiCmd
}

// ── Conversion helpers ────────────────────────────────────────────────────────

// triggerConversion increments the version counter and schedules a debounced
// conversion.
func (m Model) triggerConversion() (tea.Model, tea.Cmd) {
	return m.triggerConversionWith()
}

func (m Model) triggerConversionWith(extra ...tea.Cmd) (tea.Model, tea.Cmd) {
	m.inputVersion++
	v := m.inputVersion
	cmds := append(extra, debounce(v))
	return m, tea.Batch(cmds...)
}

// runConversion performs the actual format conversion and returns a
// convertResultMsg.  Called from a goroutine (tea.Cmd).
func (m Model) runConversion() tea.Msg {
	input := m.inputPane.Value()
	if strings.TrimSpace(input) == "" {
		return convertResultMsg{output: "(output will appear here)"}
	}

	opts := m.opts
	opts.InputFormat = m.inputFmt
	opts.OutputFormat = m.outputFmt
	opts.Color = false // we apply highlighting ourselves below

	// If input format is still unknown, try to sniff from content.
	if opts.InputFormat == format.FormatUnknown {
		opts.InputFormat = format.Sniff([]byte(input))
	}
	if opts.InputFormat == format.FormatUnknown {
		return convertResultMsg{err: "cannot detect input format"}
	}

	var buf bytes.Buffer
	if err := m.converter.Convert(strings.NewReader(input), &buf, opts); err != nil {
		return convertResultMsg{err: err.Error()}
	}

	// Apply syntax highlighting (force-mode for TUI pane).
	plain := buf.String()
	coloured, _ := highlight.HighlightString(plain, m.outputFmt, m.opts.ColorTheme)
	return convertResultMsg{output: coloured}
}

// debounce returns a Cmd that waits 150 ms then delivers a debounceMsg.
func debounce(version int) tea.Cmd {
	return func() tea.Msg {
		time.Sleep(150 * time.Millisecond)
		return debounceMsg{version: version}
	}
}

// ── View ──────────────────────────────────────────────────────────────────────

// View implements tea.Model.
func (m Model) View() string {
	if m.width == 0 || m.height == 0 {
		return "Initialising…"
	}

	header := m.renderHeader()
	statusBar := m.renderStatusBar()

	// Available height for panes: total minus header (1 line) and status bar (1 line).
	paneH := m.height - lipgloss.Height(header) - lipgloss.Height(statusBar)
	if paneH < 3 {
		paneH = 3
	}

	leftW, rightW := m.paneWidths()

	// Left pane: syntax-highlighted input with cursor.
	// We keep the textarea for event handling but render content ourselves.
	m.inputPane.SetWidth(leftW - 4) // tells textarea its wrapping width for cursor maths
	m.inputPane.SetHeight(paneH - 2)

	leftContent := m.renderHighlightedInput(leftW, paneH)
	// Height() sets the INNER content height; border adds 2, so outer = (paneH-2)+2 = paneH.
	leftBorder := paneStyle.Width(leftW).Height(paneH - 2).Render(leftContent)
	if m.editorMode != ModeVi || m.viState == ViInsert {
		leftBorder = activePaneStyle.Width(leftW).Height(paneH - 2).Render(leftContent)
	}

	// Right pane: viewport.
	m.outputPane.Width = rightW - 4
	m.outputPane.Height = paneH - 2

	rightContent := m.outputPane.View()
	rightBorder := paneStyle.Width(rightW).Height(paneH - 2).Render(rightContent)

	body := lipgloss.JoinHorizontal(lipgloss.Top, leftBorder, rightBorder)

	// Save-file prompt overlaid on status bar.
	if m.savingFile {
		prompt := promptStyle.Render("Save output to: " + m.saveInput.View())
		return lipgloss.JoinVertical(lipgloss.Left, header, body, prompt)
	}

	return lipgloss.JoinVertical(lipgloss.Left, header, body, statusBar)
}

// renderHeader builds the top bar with format selectors.
func (m Model) renderHeader() string {
	inLabel := labelStyle.Render("Input:")
	inFmt := fmtBadgeActive.Render(" ▶ " + strings.ToUpper(m.inputFmt.String()) + " ")

	outLabel := labelStyle.Render("Output:")
	outFmt := fmtBadgeActive.Render(" ▶ " + strings.ToUpper(m.outputFmt.String()) + " ")

	left := lipgloss.JoinHorizontal(lipgloss.Center, inLabel, inFmt)
	right := lipgloss.JoinHorizontal(lipgloss.Center, outLabel, outFmt)

	sep := labelStyle.Render("  │  ")
	content := lipgloss.JoinHorizontal(lipgloss.Center, left, sep, right)

	return headerStyle.Width(m.width).Render(content)
}

// renderStatusBar builds the bottom hint / error line.
func (m Model) renderStatusBar() string {
	var parts []string

	// Vi mode indicator.
	if m.editorMode == ModeVi {
		if m.viState == ViNormal {
			parts = append(parts, viNormalStyle.Render("NORMAL"))
		} else {
			parts = append(parts, viInsertStyle.Render("INSERT"))
		}
	}

	// Error or hints.
	if m.lastErr != "" {
		parts = append(parts, errorStyle.Render(m.lastErr))
	} else {
		hints := buildHints(m.editorMode)
		parts = append(parts, labelStyle.Render(hints))
	}

	content := strings.Join(parts, "  ")
	return statusBarStyle.Width(m.width).Render(content)
}

func buildHints(mode EditorMode) string {
	base := "Tab: cycle output fmt  Shift+Tab: cycle input fmt  Ctrl+Y: copy  Ctrl+S: save"
	if mode == ModeVi {
		return base + "  q: quit  i: insert  Esc: normal"
	}
	return base + "  Ctrl+C: quit"
}

// ── Layout helpers ────────────────────────────────────────────────────────────

func (m *Model) updateSizes() {
	leftW, rightW := m.paneWidths()
	headerH := 1
	statusH := 1
	paneH := m.height - headerH - statusH
	if paneH < 3 {
		paneH = 3
	}

	m.inputPane.SetWidth(leftW - 4)
	m.inputPane.SetHeight(paneH - 2)
	m.outputPane.Width = rightW - 4
	m.outputPane.Height = paneH - 2
}

func (m Model) paneWidths() (left, right int) {
	total := m.width
	left = total / 2
	right = total - left
	if left < 10 {
		left = 10
	}
	if right < 10 {
		right = 10
	}
	return left, right
}

// ── Format cycling ────────────────────────────────────────────────────────────

// cycleFormat returns the next format in the ordered list.
func cycleFormat(f format.Format, delta int) format.Format {
	for i, ff := range allFormats {
		if ff == f {
			idx := (i + delta + len(allFormats)) % len(allFormats)
			return allFormats[idx]
		}
	}
	return allFormats[0]
}

// ── Highlighted input renderer ───────────────────────────────────────────────

// renderHighlightedInput produces a syntax-highlighted, line-numbered view of
// the input textarea content with a visible block cursor.  It replaces the
// plain textarea.View() in the left pane.
func (m Model) renderHighlightedInput(paneW, paneH int) string {
	contentH := paneH - 2 // rows available inside the border

	rawText := m.inputPane.Value()
	rawLines := strings.Split(rawText, "\n")
	numLines := len(rawLines)
	if numLines == 0 {
		numLines = 1
		rawLines = []string{""}
	}

	// Cursor position within the text.
	cursorLine := m.inputPane.Line()
	if cursorLine >= numLines {
		cursorLine = numLines - 1
	}
	cursorCol := m.inputPane.LineInfo().CharOffset // rune offset in the logical line

	// Syntax-highlight the full text.
	hiText, _ := highlight.HighlightString(rawText, m.inputFmt, m.opts.ColorTheme)
	hiText = strings.TrimSuffix(hiText, "\n")
	hiLines := strings.Split(hiText, "\n")
	for len(hiLines) < numLines {
		hiLines = append(hiLines, "")
	}

	// Line-number column width (minimum 2 so single-digit files look balanced).
	lineNumW := len(strconv.Itoa(numLines))
	if lineNumW < 2 {
		lineNumW = 2
	}

	// Vertical scroll: keep cursor vertically centred.
	scrollY := cursorLine - contentH/2
	if scrollY < 0 {
		scrollY = 0
	}
	if maxScroll := numLines - contentH; maxScroll > 0 && scrollY > maxScroll {
		scrollY = maxScroll
	}

	// Render visible rows.
	rows := make([]string, 0, contentH)
	for row := scrollY; row < scrollY+contentH; row++ {
		if row >= numLines {
			// Pad below last line with empty numbered rows.
			rows = append(rows, lineNumStyle.Render(strings.Repeat(" ", lineNumW))+
				lineNumSepStyle.Render(" │ "))
			continue
		}

		lnStr := fmt.Sprintf("%*d", lineNumW, row+1)
		hiLine := hiLines[row]

		if row == cursorLine {
			hiLine = injectCursor(hiLine, rawLines[row], cursorCol)
		}

		rows = append(rows, lineNumStyle.Render(lnStr)+lineNumSepStyle.Render(" │ ")+hiLine)
	}

	return strings.Join(rows, "\n")
}

// injectCursor inserts a reverse-video cursor block at character column col
// inside an ANSI-coloured string (hiLine), preserving Chroma's colour context.
//
// rawLine is the plain version of the same line; it is used to extract the
// exact rune that sits under the cursor.
func injectCursor(hiLine, rawLine string, col int) string {
	rawRunes := []rune(rawLine)

	// Walk hiLine counting visible runes (skip ANSI CSI sequences).
	// Track the last SGR sequence so we can re-emit it after the cursor to
	// restore the colour state that Chroma had set at that position.
	visCount := 0
	idx := 0
	lastSGRStart := -1
	lastSGREnd := -1

	for idx < len(hiLine) {
		// CSI escape: \x1b[ ... m
		if hiLine[idx] == '\x1b' && idx+1 < len(hiLine) && hiLine[idx+1] == '[' {
			seqStart := idx
			end := idx + 2
			for end < len(hiLine) && hiLine[end] != 'm' {
				end++
			}
			end++ // include 'm'
			lastSGRStart = seqStart
			lastSGREnd = end
			idx = end
			continue
		}

		if visCount == col {
			// Found the cursor position.
			var cursorChar string
			if col < len(rawRunes) {
				cursorChar = string(rawRunes[col])
			} else {
				cursorChar = " "
			}

			// Determine the byte span of this rune in hiLine.
			_, size := utf8.DecodeRuneInString(hiLine[idx:])

			// Re-emit the last SGR sequence after the cursor so the remainder
			// of the line keeps its Chroma colour.
			restoreSGR := ""
			if lastSGRStart >= 0 {
				restoreSGR = hiLine[lastSGRStart:lastSGREnd]
			}

			return hiLine[:idx] +
				inputCursorStyle.Render(cursorChar) +
				restoreSGR +
				hiLine[idx+size:]
		}

		_, size := utf8.DecodeRuneInString(hiLine[idx:])
		idx += size
		visCount++
	}

	// Cursor is past the end of the line (blank line or after last char).
	return hiLine + inputCursorStyle.Render(" ")
}

// ── Misc helpers ──────────────────────────────────────────────────────────────

// stripANSI removes ANSI escape sequences from a string.
func stripANSI(s string) string {
	return highlight.StripANSI(s)
}

// Run starts the TUI program.
func Run(opts convert.Options, mode EditorMode) error {
	inputFmt := opts.InputFormat
	if inputFmt == format.FormatUnknown {
		inputFmt = format.FormatJSON
	}
	outputFmt := opts.OutputFormat
	if outputFmt == format.FormatUnknown {
		outputFmt = format.FormatYAML
	}

	m := New(inputFmt, outputFmt, opts, mode)
	p := tea.NewProgram(
		m,
		tea.WithAltScreen(),
		tea.WithMouseCellMotion(),
	)
	_, err := p.Run()
	return err
}

// formatList returns a comma-separated list of all format names for display.
func formatList() string {
	names := make([]string, len(allFormats))
	for i, f := range allFormats {
		names[i] = f.String()
	}
	return strings.Join(names, " │ ")
}

// renderFormatRow renders a compact format selector row (unused in current
// layout but kept for future use).
func renderFormatRow(current format.Format, label string) string {
	var parts []string
	parts = append(parts, labelStyle.Render(label+":"))
	for _, f := range allFormats {
		if f == current {
			parts = append(parts, fmtBadgeActive.Render(f.String()))
		} else {
			parts = append(parts, fmtBadge.Render(f.String()))
		}
	}
	return lipgloss.JoinHorizontal(lipgloss.Center, parts...)
}

// unused suppresses compiler warnings on helper functions kept for future use.
var _ = formatList
var _ = renderFormatRow
var _ = fmt.Sprintf
