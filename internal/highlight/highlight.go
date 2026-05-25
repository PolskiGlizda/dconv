// Package highlight provides terminal syntax highlighting via Chroma.
package highlight

import (
	"bytes"
	"io"
	"os"
	"strings"

	"github.com/PolskiGlizda/dconv/internal/format"
	"github.com/alecthomas/chroma/v2/quick"
	"github.com/mattn/go-isatty"
)

// Highlight writes syntax-highlighted output to w using the given Chroma theme.
// If w is not a terminal, or if the format has no lexer, the raw text is written as-is.
func Highlight(w io.Writer, source string, f format.Format, theme string) error {
	if !isTerminal(w) {
		_, err := io.WriteString(w, source)
		return err
	}

	lang := chromaLang(f)
	if lang == "" {
		_, err := io.WriteString(w, source)
		return err
	}

	if theme == "" {
		theme = "monokai"
	}

	if err := quick.Highlight(w, source, lang, "terminal16m", theme); err != nil {
		// Graceful fallback: write plain on highlight failure.
		_, err2 := io.WriteString(w, source)
		return err2
	}
	return nil
}

// chromaLang maps a Format to its Chroma lexer name.
func chromaLang(f format.Format) string {
	switch f {
	case format.FormatJSON, format.FormatJSONL:
		return "json"
	case format.FormatYAML:
		return "yaml"
	case format.FormatTOML:
		return "toml"
	case format.FormatXML:
		return "xml"
	case format.FormatINI:
		return "ini"
	case format.FormatHCL:
		return "hcl"
	case format.FormatCSV:
		return "text" // Chroma has no CSV lexer; plain text
	case format.FormatDotenv:
		return "bash" // close enough for KEY=VALUE
	default:
		return ""
	}
}

// isTerminal reports whether w writes to an interactive terminal.
func isTerminal(w io.Writer) bool {
	if f, ok := w.(*os.File); ok {
		return isatty.IsTerminal(f.Fd()) || isatty.IsCygwinTerminal(f.Fd())
	}
	return false
}

// HighlightString always applies syntax highlighting (for use in TUI panes
// where the writer is a bytes.Buffer, not a terminal).
// Returns the highlighted string, falling back to the plain source on error.
func HighlightString(source string, f format.Format, theme string) (string, error) {
	lang := chromaLang(f)
	if lang == "" {
		return source, nil
	}
	if theme == "" {
		theme = "monokai"
	}
	var buf bytes.Buffer
	if err := quick.Highlight(&buf, source, lang, "terminal16m", theme); err != nil {
		return source, err
	}
	return buf.String(), nil
}

// StripANSI is a helper for tests and TUI panes that need plain text.
func StripANSI(s string) string {
	// Very simple ANSI escape stripper — handles \x1b[...m sequences.
	var b strings.Builder
	i := 0
	for i < len(s) {
		if s[i] == '\x1b' && i+1 < len(s) && s[i+1] == '[' {
			i += 2
			for i < len(s) && s[i] != 'm' {
				i++
			}
			i++ // skip 'm'
			continue
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}
