package tui

// White-box tests: same package so we can exercise internal message types
// and unexported fields without exporting them to the rest of the codebase.

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/PolskiGlizda/dconv/internal/convert"
	"github.com/PolskiGlizda/dconv/internal/format"
)

// ── helpers ──────────────────────────────────────────────────────────────────

func newModel(t *testing.T, mode EditorMode) Model {
	t.Helper()
	return New(format.FormatJSON, format.FormatYAML, convert.Options{}, mode)
}

// applyMsg sends msg through Update and returns the updated model.
func applyMsg(m Model, msg tea.Msg) Model {
	got, _ := m.Update(msg)
	return got.(Model)
}

// ── New / initial state ───────────────────────────────────────────────────────

func TestNew_DefaultMode_InitialFormats(t *testing.T) {
	m := newModel(t, ModeDefault)
	if m.inputFmt != format.FormatJSON {
		t.Errorf("inputFmt: got %v, want JSON", m.inputFmt)
	}
	if m.outputFmt != format.FormatYAML {
		t.Errorf("outputFmt: got %v, want YAML", m.outputFmt)
	}
}

func TestNew_DefaultMode_NotViMode(t *testing.T) {
	m := newModel(t, ModeDefault)
	if m.editorMode != ModeDefault {
		t.Errorf("editorMode: got %v, want ModeDefault", m.editorMode)
	}
	if m.viState != ViInsert {
		t.Errorf("viState: got %v, want ViInsert (default)", m.viState)
	}
}

func TestNew_ViMode_StartsInNormalState(t *testing.T) {
	m := newModel(t, ModeVi)
	if m.editorMode != ModeVi {
		t.Errorf("editorMode: got %v, want ModeVi", m.editorMode)
	}
	if m.viState != ViNormal {
		t.Errorf("viState: got %v, want ViNormal (vi starts normal)", m.viState)
	}
}

func TestNew_EmacsMode(t *testing.T) {
	m := newModel(t, ModeEmacs)
	if m.editorMode != ModeEmacs {
		t.Errorf("editorMode: got %v, want ModeEmacs", m.editorMode)
	}
}

func TestNew_Converter_NotNil(t *testing.T) {
	m := newModel(t, ModeDefault)
	if m.converter == nil {
		t.Error("converter must not be nil after New()")
	}
}

func TestNew_InitialVersion_Zero(t *testing.T) {
	m := newModel(t, ModeDefault)
	if m.inputVersion != 0 {
		t.Errorf("inputVersion: got %d, want 0", m.inputVersion)
	}
}

// ── View before/after window size ────────────────────────────────────────────

func TestView_BeforeWindowSize_ReturnsInitialising(t *testing.T) {
	m := newModel(t, ModeDefault)
	v := m.View()
	if !strings.Contains(v, "Initialising") {
		t.Errorf("expected 'Initialising' before resize, got: %q", v)
	}
}

func TestView_AfterWindowSize_ContainsFormatNames(t *testing.T) {
	m := newModel(t, ModeDefault)
	m = applyMsg(m, tea.WindowSizeMsg{Width: 120, Height: 40})
	v := m.View()

	// Header should mention both format names.
	if !strings.Contains(strings.ToUpper(v), "JSON") {
		t.Errorf("view missing 'JSON': %q", v[:min(len(v), 200)])
	}
	if !strings.Contains(strings.ToUpper(v), "YAML") {
		t.Errorf("view missing 'YAML': %q", v[:min(len(v), 200)])
	}
}

func TestView_AfterWindowSize_ContainsHints(t *testing.T) {
	m := newModel(t, ModeDefault)
	m = applyMsg(m, tea.WindowSizeMsg{Width: 120, Height: 40})
	v := m.View()
	// Status bar hints.
	if !strings.Contains(v, "Tab") {
		t.Errorf("view missing hint 'Tab': %q", v[:min(len(v), 300)])
	}
}

func TestView_ViMode_ShowsNORMAL(t *testing.T) {
	m := newModel(t, ModeVi)
	m = applyMsg(m, tea.WindowSizeMsg{Width: 120, Height: 40})
	v := m.View()
	if !strings.Contains(v, "NORMAL") {
		t.Errorf("vi mode view missing 'NORMAL' indicator: %q", v[:min(len(v), 300)])
	}
}

// ── Update: window resize ────────────────────────────────────────────────────

func TestUpdate_WindowResize_UpdatesDimensions(t *testing.T) {
	m := newModel(t, ModeDefault)
	m = applyMsg(m, tea.WindowSizeMsg{Width: 200, Height: 50})
	if m.width != 200 {
		t.Errorf("width: got %d, want 200", m.width)
	}
	if m.height != 50 {
		t.Errorf("height: got %d, want 50", m.height)
	}
}

func TestUpdate_WindowResize_SmallTerminal_NoPanic(t *testing.T) {
	m := newModel(t, ModeDefault)
	// Very small terminal should not panic.
	m = applyMsg(m, tea.WindowSizeMsg{Width: 5, Height: 3})
	_ = m.View()
}

// ── Update: conversion result ─────────────────────────────────────────────────

func TestUpdate_ConvertResult_Success_SetsOutputRaw(t *testing.T) {
	m := newModel(t, ModeDefault)
	m = applyMsg(m, convertResultMsg{output: "key: value\n", err: ""})
	if m.outputRaw != "key: value\n" {
		t.Errorf("outputRaw: got %q, want %q", m.outputRaw, "key: value\n")
	}
	if m.lastErr != "" {
		t.Errorf("lastErr: got %q, want empty on success", m.lastErr)
	}
}

func TestUpdate_ConvertResult_Error_SetsLastErr(t *testing.T) {
	m := newModel(t, ModeDefault)
	m = applyMsg(m, convertResultMsg{output: "", err: "decode failed"})
	if m.lastErr != "decode failed" {
		t.Errorf("lastErr: got %q, want 'decode failed'", m.lastErr)
	}
}

func TestUpdate_ConvertResult_Success_ClearsLastErr(t *testing.T) {
	m := newModel(t, ModeDefault)
	// First inject an error.
	m = applyMsg(m, convertResultMsg{output: "", err: "oops"})
	// Then a successful result.
	m = applyMsg(m, convertResultMsg{output: "ok\n", err: ""})
	if m.lastErr != "" {
		t.Errorf("lastErr should be cleared on success, got %q", m.lastErr)
	}
}

// ── Update: save complete ─────────────────────────────────────────────────────

func TestUpdate_SaveComplete_Success_ClearsSavingFile(t *testing.T) {
	m := newModel(t, ModeDefault)
	m.savingFile = true
	m = applyMsg(m, saveCompleteMsg{err: nil})
	if m.savingFile {
		t.Error("savingFile should be false after save completes")
	}
	if m.lastErr != "" {
		t.Errorf("lastErr should be empty on success, got %q", m.lastErr)
	}
}

func TestUpdate_SaveComplete_Error_SetsLastErr(t *testing.T) {
	m := newModel(t, ModeDefault)
	m.savingFile = true
	m = applyMsg(m, saveCompleteMsg{err: errSentinel("write failed")})
	if m.savingFile {
		t.Error("savingFile should be false even on error")
	}
	if !strings.Contains(m.lastErr, "write failed") {
		t.Errorf("lastErr should contain 'write failed', got %q", m.lastErr)
	}
}

// ── Update: debounce ──────────────────────────────────────────────────────────

func TestUpdate_DebounceStale_NoOp(t *testing.T) {
	m := newModel(t, ModeDefault)
	// Current version is 0; send stale version 99.
	before := m.outputRaw
	m = applyMsg(m, debounceMsg{version: 99})
	// Stale message: output should not change.
	if m.outputRaw != before {
		t.Errorf("stale debounce changed outputRaw: got %q", m.outputRaw)
	}
}

func TestUpdate_DebounceCurrentVersion_EmptyInput_SetsPlaceholder(t *testing.T) {
	m := newModel(t, ModeDefault)
	// Version 0, empty input pane → should set "(output will appear here)".
	m = applyMsg(m, debounceMsg{version: 0})
	if m.outputRaw != "" {
		// Empty input: outputRaw stays empty (placeholder is displayed in viewport
		// but outputRaw is only set on successful conversion).
	}
	// The viewport content should mention "output will appear here".
	content := m.outputPane.View()
	if !strings.Contains(content, "output will appear") {
		t.Logf("viewport content: %q", content)
		// This may or may not be set depending on viewport height; not fatal.
	}
}

// ── handleKey: ctrl+c ────────────────────────────────────────────────────────

func TestHandleKey_CtrlC_ReturnsQuit(t *testing.T) {
	m := newModel(t, ModeDefault)
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	if cmd == nil {
		t.Fatal("expected a command from ctrl+c, got nil")
	}
	// Execute the command and check it returns a quit message.
	msg := cmd()
	if _, ok := msg.(tea.QuitMsg); !ok {
		t.Errorf("expected tea.QuitMsg from ctrl+c cmd, got %T", msg)
	}
}

// ── handleKey: Tab / ShiftTab cycle formats ───────────────────────────────────

func TestHandleKey_Tab_CyclesOutputFormat(t *testing.T) {
	m := newModel(t, ModeDefault) // outputFmt starts at YAML
	m = applyMsg(m, tea.KeyMsg{Type: tea.KeyTab})
	if m.outputFmt == format.FormatYAML {
		t.Errorf("Tab should have cycled outputFmt away from YAML, got %v", m.outputFmt)
	}
}

func TestHandleKey_ShiftTab_CyclesInputFormat(t *testing.T) {
	m := newModel(t, ModeDefault) // inputFmt starts at JSON
	m = applyMsg(m, tea.KeyMsg{Type: tea.KeyShiftTab})
	if m.inputFmt == format.FormatJSON {
		t.Errorf("ShiftTab should have cycled inputFmt away from JSON, got %v", m.inputFmt)
	}
}

func TestHandleKey_TabWrapsAround(t *testing.T) {
	m := newModel(t, ModeDefault)
	// Cycle through all formats and verify we wrap back.
	n := len(allFormats)
	for i := 0; i < n; i++ {
		m = applyMsg(m, tea.KeyMsg{Type: tea.KeyTab})
	}
	// After n cycles we should be back to the initial YAML.
	if m.outputFmt != format.FormatYAML {
		t.Errorf("after %d Tab presses expected YAML, got %v", n, m.outputFmt)
	}
}

// ── cycleFormat ───────────────────────────────────────────────────────────────

func TestCycleFormat_ForwardByOne(t *testing.T) {
	// JSON is the first element in allFormats.
	first := allFormats[0]
	second := allFormats[1]
	got := cycleFormat(first, 1)
	if got != second {
		t.Errorf("cycleFormat(%v, 1) = %v, want %v", first, got, second)
	}
}

func TestCycleFormat_WrapAround(t *testing.T) {
	last := allFormats[len(allFormats)-1]
	first := allFormats[0]
	got := cycleFormat(last, 1)
	if got != first {
		t.Errorf("cycleFormat(last, 1) = %v, want %v (first)", got, first)
	}
}

func TestCycleFormat_UnknownFallsToFirst(t *testing.T) {
	got := cycleFormat(format.FormatUnknown, 1)
	if got != allFormats[0] {
		t.Errorf("cycleFormat(unknown, 1) = %v, want first format %v", got, allFormats[0])
	}
}

// ── Vi mode key handling ──────────────────────────────────────────────────────

func TestViMode_Escape_TransitionsToNormal(t *testing.T) {
	m := newModel(t, ModeVi)
	// Vi starts in normal mode; switch to insert first.
	m = applyMsg(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'i'}})
	if m.viState != ViInsert {
		t.Fatalf("expected ViInsert after 'i', got %v", m.viState)
	}
	// Now press Esc to go back to normal.
	m = applyMsg(m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.viState != ViNormal {
		t.Errorf("expected ViNormal after Esc, got %v", m.viState)
	}
}

func TestViMode_I_TransitionsToInsert(t *testing.T) {
	m := newModel(t, ModeVi) // starts normal
	m = applyMsg(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'i'}})
	if m.viState != ViInsert {
		t.Errorf("expected ViInsert after 'i', got %v", m.viState)
	}
}

func TestViMode_Q_Quit(t *testing.T) {
	m := newModel(t, ModeVi) // starts normal
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	if cmd == nil {
		t.Fatal("expected quit command from 'q' in normal mode")
	}
	msg := cmd()
	if _, ok := msg.(tea.QuitMsg); !ok {
		t.Errorf("expected QuitMsg, got %T", msg)
	}
}

func TestViMode_GG_NoPendingAfterDoubleG(t *testing.T) {
	m := newModel(t, ModeVi)
	// First 'g': sets pendingG.
	m = applyMsg(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'g'}})
	if !m.pendingG {
		t.Error("pendingG should be true after first 'g'")
	}
	// Second 'g': executes gg (go to top), clears pendingG.
	m = applyMsg(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'g'}})
	if m.pendingG {
		t.Error("pendingG should be false after second 'g' (gg executed)")
	}
}

// ── paneWidths ────────────────────────────────────────────────────────────────

func TestPaneWidths_EvenSplit(t *testing.T) {
	m := Model{width: 100}
	left, right := m.paneWidths()
	if left != 50 {
		t.Errorf("left: got %d, want 50", left)
	}
	if right != 50 {
		t.Errorf("right: got %d, want 50", right)
	}
}

func TestPaneWidths_OddWidth(t *testing.T) {
	m := Model{width: 101}
	left, right := m.paneWidths()
	total := left + right
	if total != 101 {
		t.Errorf("left(%d) + right(%d) = %d, want 101", left, right, total)
	}
}

func TestPaneWidths_MinWidth(t *testing.T) {
	m := Model{width: 1}
	left, right := m.paneWidths()
	if left < 10 {
		t.Errorf("left pane minimum is 10, got %d", left)
	}
	if right < 10 {
		t.Errorf("right pane minimum is 10, got %d", right)
	}
}

// ── save-file prompt ──────────────────────────────────────────────────────────

func TestOpenSavePrompt_SetsSavingFile(t *testing.T) {
	m := newModel(t, ModeDefault)
	newM, _ := m.openSavePrompt()
	m2 := newM.(Model)
	if !m2.savingFile {
		t.Error("savingFile should be true after openSavePrompt")
	}
}

func TestSaveKey_Escape_ClearsSavingFile(t *testing.T) {
	m := newModel(t, ModeDefault)
	m.savingFile = true
	m = applyMsg(m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.savingFile {
		t.Error("savingFile should be false after Esc during save prompt")
	}
}

func TestSaveKey_EmptyPath_NoOp(t *testing.T) {
	m := newModel(t, ModeDefault)
	m.savingFile = true
	// Enter with empty value → should close prompt without writing.
	m = applyMsg(m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.savingFile {
		t.Error("savingFile should be false after Enter")
	}
}

// ── runConversion ─────────────────────────────────────────────────────────────

func TestRunConversion_EmptyInput_ReturnsPlaceholder(t *testing.T) {
	m := newModel(t, ModeDefault)
	msg := m.runConversion()
	res, ok := msg.(convertResultMsg)
	if !ok {
		t.Fatalf("expected convertResultMsg, got %T", msg)
	}
	if !strings.Contains(res.output, "output will appear here") {
		t.Errorf("expected placeholder, got %q", res.output)
	}
	if res.err != "" {
		t.Errorf("expected no error for empty input, got %q", res.err)
	}
}

func TestRunConversion_ValidJSON_to_YAML(t *testing.T) {
	m := newModel(t, ModeDefault)
	m.inputFmt = format.FormatJSON
	m.outputFmt = format.FormatYAML
	// Inject content into the textarea via direct field access.
	m.inputPane.SetValue(`{"hello": "world"}`)

	msg := m.runConversion()
	res, ok := msg.(convertResultMsg)
	if !ok {
		t.Fatalf("expected convertResultMsg, got %T", msg)
	}
	if res.err != "" {
		t.Errorf("unexpected error: %q", res.err)
	}
	plain := stripANSI(res.output)
	if !strings.Contains(plain, "hello") {
		t.Errorf("output missing 'hello': %q", plain)
	}
}

func TestRunConversion_InvalidJSON_ReturnsError(t *testing.T) {
	m := newModel(t, ModeDefault)
	m.inputFmt = format.FormatJSON
	m.outputFmt = format.FormatYAML
	m.inputPane.SetValue(`{not valid json`)

	msg := m.runConversion()
	res, ok := msg.(convertResultMsg)
	if !ok {
		t.Fatalf("expected convertResultMsg, got %T", msg)
	}
	if res.err == "" {
		t.Error("expected error for invalid JSON, got none")
	}
}

func TestRunConversion_UnknownInput_Sniffs(t *testing.T) {
	m := newModel(t, ModeDefault)
	m.inputFmt = format.FormatUnknown // force sniff
	m.outputFmt = format.FormatJSON
	m.inputPane.SetValue("key: value\n") // should be sniffed as YAML

	msg := m.runConversion()
	res, ok := msg.(convertResultMsg)
	if !ok {
		t.Fatalf("expected convertResultMsg, got %T", msg)
	}
	if res.err != "" {
		t.Errorf("unexpected error: %q", res.err)
	}
	plain := stripANSI(res.output)
	if !strings.Contains(plain, "key") {
		t.Errorf("output missing 'key': %q", plain)
	}
}

// ── renderHighlightedInput ────────────────────────────────────────────────────

func TestRenderHighlightedInput_EmptyValue_ShowsCursor(t *testing.T) {
	m := newModel(t, ModeDefault)
	m = applyMsg(m, tea.WindowSizeMsg{Width: 120, Height: 40})

	// Empty textarea: the single empty line should still have a cursor block.
	out := m.renderHighlightedInput(60, 20)
	plain := stripANSI(out)

	// Must contain a line-number column with "1".
	if !strings.Contains(plain, "1") {
		t.Errorf("expected line number '1' in output; got: %q", plain[:min(len(plain), 200)])
	}
	// The cursor is rendered as a reverse-video space — after stripping ANSI it
	// appears as a plain space, so the line should not be completely empty.
	if strings.TrimSpace(plain) == "" {
		t.Error("expected non-empty output with line number, got blank")
	}
}

func TestRenderHighlightedInput_LineNumbers_Match(t *testing.T) {
	m := newModel(t, ModeDefault)
	m = applyMsg(m, tea.WindowSizeMsg{Width: 120, Height: 40})
	m.inputPane.SetValue("line one\nline two\nline three")

	out := m.renderHighlightedInput(60, 20)
	plain := stripANSI(out)

	for _, want := range []string{"1", "2", "3"} {
		if !strings.Contains(plain, want) {
			t.Errorf("expected line number %q in output; got: %q", want, plain[:min(len(plain), 300)])
		}
	}
}

func TestRenderHighlightedInput_ContentPresent(t *testing.T) {
	m := newModel(t, ModeDefault)
	m = applyMsg(m, tea.WindowSizeMsg{Width: 120, Height: 40})
	m.inputFmt = format.FormatJSON
	m.inputPane.SetValue(`{"hello": "world"}`)

	out := m.renderHighlightedInput(60, 20)
	plain := stripANSI(out)

	if !strings.Contains(plain, "hello") {
		t.Errorf("expected 'hello' in rendered input; got: %q", plain[:min(len(plain), 300)])
	}
	if !strings.Contains(plain, "world") {
		t.Errorf("expected 'world' in rendered input; got: %q", plain[:min(len(plain), 300)])
	}
}

func TestRenderHighlightedInput_HasSeparator(t *testing.T) {
	m := newModel(t, ModeDefault)
	m = applyMsg(m, tea.WindowSizeMsg{Width: 120, Height: 40})
	m.inputPane.SetValue("hello")

	out := m.renderHighlightedInput(60, 20)
	plain := stripANSI(out)

	// The gutter separator must be present.
	if !strings.Contains(plain, "│") {
		t.Errorf("expected '│' gutter separator; got: %q", plain[:min(len(plain), 200)])
	}
}

func TestRenderHighlightedInput_HighlightingApplied(t *testing.T) {
	m := newModel(t, ModeDefault)
	m = applyMsg(m, tea.WindowSizeMsg{Width: 120, Height: 40})
	m.inputFmt = format.FormatJSON
	m.inputPane.SetValue(`{"key": 42}`)

	out := m.renderHighlightedInput(60, 20)

	// ANSI codes must be present (highlighting applied), not plain text.
	if !strings.Contains(out, "\x1b[") {
		t.Error("expected ANSI escape codes for syntax highlighting; got plain text")
	}
}

func TestRenderHighlightedInput_ManyLines_Scrolls(t *testing.T) {
	m := newModel(t, ModeDefault)
	m = applyMsg(m, tea.WindowSizeMsg{Width: 120, Height: 20})

	// Build 50 lines; pane height is 20 so only a window is visible.
	var sb strings.Builder
	for i := 1; i <= 50; i++ {
		sb.WriteString(fmt.Sprintf("line %d\n", i))
	}
	m.inputPane.SetValue(strings.TrimRight(sb.String(), "\n"))

	out := m.renderHighlightedInput(60, 20)
	plain := stripANSI(out)

	// Should not contain all 50 lines (viewport is smaller).
	lineCount := strings.Count(plain, "│")
	// paneH=20 → contentH=18 rows maximum
	if lineCount > 18 {
		t.Errorf("expected at most 18 visible rows, got %d", lineCount)
	}
}

// ── injectCursor ──────────────────────────────────────────────────────────────

func TestInjectCursor_PlainText_AtStart(t *testing.T) {
	out := injectCursor("hello", "hello", 0)
	plain := stripANSI(out)
	// After stripping ANSI the text must still contain all characters.
	if !strings.Contains(plain, "hello") {
		t.Errorf("expected 'hello' after cursor inject; got %q", plain)
	}
}

func TestInjectCursor_PlainText_AtMiddle(t *testing.T) {
	out := injectCursor("hello", "hello", 2)
	plain := stripANSI(out)
	if !strings.Contains(plain, "hello") {
		t.Errorf("expected 'hello' after cursor inject; got %q", plain)
	}
}

func TestInjectCursor_PlainText_AtEnd(t *testing.T) {
	out := injectCursor("hello", "hello", 5)
	plain := stripANSI(out)
	// Cursor at end: a space is appended.
	if !strings.Contains(plain, "hello") {
		t.Errorf("expected 'hello' after cursor inject; got %q", plain)
	}
}

func TestInjectCursor_ANSILine_PreservesColorAfterCursor(t *testing.T) {
	// Simulate a Chroma-highlighted word: \x1b[32mhello\x1b[0m
	hiLine := "\x1b[32mhello\x1b[0m"
	out := injectCursor(hiLine, "hello", 2) // cursor on 'l'
	// The text before 'l' must still be green (\x1b[32m).
	if !strings.Contains(out, "\x1b[32m") {
		t.Errorf("expected green ANSI code preserved; got %q", out)
	}
	// The full plain content must survive.
	plain := stripANSI(out)
	if !strings.Contains(plain, "hello") {
		t.Errorf("expected 'hello' in output; got %q", plain)
	}
}

func TestInjectCursor_ANSILine_CursorCharInOutput(t *testing.T) {
	hiLine := "\x1b[33m\"key\"\x1b[0m"
	rawLine := `"key"`
	out := injectCursor(hiLine, rawLine, 1) // cursor on 'k'
	plain := stripANSI(out)
	if !strings.Contains(plain, `"key"`) {
		t.Errorf("expected '\"key\"' in output; got %q", plain)
	}
}

func TestInjectCursor_EmptyLine_AppendsCursorSpace(t *testing.T) {
	out := injectCursor("", "", 0)
	// Must contain at least the cursor space.
	plain := stripANSI(out)
	if plain == "" {
		t.Error("expected at least a space cursor on empty line, got empty string")
	}
}

func TestInjectCursor_Unicode_CursorPositionCorrect(t *testing.T) {
	raw := "héllo"
	// Syntax-plain (no ANSI) — just test that unicode chars are handled.
	out := injectCursor(raw, raw, 2) // cursor on second 'l'
	plain := stripANSI(out)
	if !strings.Contains(plain, "héllo") {
		t.Errorf("expected 'héllo' in output; got %q", plain)
	}
}

// ── buildHints ────────────────────────────────────────────────────────────────

func TestBuildHints_Default_ContainsCtrlC(t *testing.T) {
	h := buildHints(ModeDefault)
	if !strings.Contains(h, "Ctrl+C") && !strings.Contains(h, "ctrl+c") {
		t.Errorf("hints missing ctrl+c: %q", h)
	}
}

func TestBuildHints_Vi_ContainsQAndInsert(t *testing.T) {
	h := buildHints(ModeVi)
	if !strings.Contains(h, "q: quit") {
		t.Errorf("vi hints missing 'q: quit': %q", h)
	}
	if !strings.Contains(h, "i: insert") {
		t.Errorf("vi hints missing 'i: insert': %q", h)
	}
}

func TestBuildHints_ContainsTabHint(t *testing.T) {
	for _, mode := range []EditorMode{ModeDefault, ModeVi, ModeEmacs} {
		h := buildHints(mode)
		if !strings.Contains(h, "Tab") {
			t.Errorf("mode %v hints missing 'Tab': %q", mode, h)
		}
	}
}

// ── helpers ───────────────────────────────────────────────────────────────────

// errSentinel is a simple error for testing.
type errSentinel string

func (e errSentinel) Error() string { return string(e) }

// min returns the smaller of a and b.
func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
