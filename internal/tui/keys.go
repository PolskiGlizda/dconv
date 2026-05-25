package tui

import (
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/key"
)

// EditorMode selects which key-binding style the input pane uses.
type EditorMode int

const (
	ModeDefault EditorMode = iota
	ModeVi
	ModeEmacs
)

// ViState tracks whether vi is in insert or normal mode.
type ViState int

const (
	ViInsert ViState = iota
	ViNormal
)

// defaultKeyMap returns a clean textarea KeyMap — used in non-vi modes and vi
// insert mode.  It is identical to the global default but we get our own copy
// so we can mutate it safely.
func defaultKeyMap() textarea.KeyMap {
	return textarea.DefaultKeyMap
}

// viNormalKeyMap returns a KeyMap where every text-insertion binding is
// disabled.  Movement is NOT set here — we handle it ourselves in model.Update
// so we can call textarea methods directly (CursorUp, CursorDown, etc.) without
// going through the key dispatcher.  The only thing we keep is the standard
// arrow / home / end / pgup / pgdn so that injected synthetic key messages
// still work when we forward them to textarea.Update.
func viNormalKeyMap() textarea.KeyMap {
	km := textarea.DefaultKeyMap

	// Disable all text-mutation bindings so pressing keys in normal mode
	// never inserts or deletes characters.
	disabled := key.NewBinding(key.WithKeys()) // no keys → never matches
	km.InsertNewline = disabled
	km.DeleteCharacterBackward = disabled
	km.DeleteCharacterForward = disabled
	km.DeleteWordBackward = disabled
	km.DeleteWordForward = disabled
	km.DeleteBeforeCursor = disabled
	km.DeleteAfterCursor = disabled
	km.Paste = disabled
	km.UppercaseWordForward = disabled
	km.LowercaseWordForward = disabled
	km.CapitalizeWordForward = disabled
	km.TransposeCharacterBackward = disabled

	return km
}

// emacsKeyMap returns the default map — the bubbletea textarea already uses
// Emacs-style bindings (ctrl+f/b/n/p/a/e).  We just document this here so
// the intent is explicit.
func emacsKeyMap() textarea.KeyMap {
	return textarea.DefaultKeyMap
}
