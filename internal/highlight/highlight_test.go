package highlight_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/PolskiGlizda/dconv/internal/format"
	"github.com/PolskiGlizda/dconv/internal/highlight"
)

// ── StripANSI ────────────────────────────────────────────────────────────────

func TestStripANSI_PlainPassthrough(t *testing.T) {
	in := "hello world"
	got := highlight.StripANSI(in)
	if got != in {
		t.Errorf("got %q, want %q", got, in)
	}
}

func TestStripANSI_RemovesColorCode(t *testing.T) {
	// "\x1b[32mGREEN\x1b[0m" → "GREEN"
	in := "\x1b[32mGREEN\x1b[0m"
	got := highlight.StripANSI(in)
	if got != "GREEN" {
		t.Errorf("got %q, want %q", got, "GREEN")
	}
}

func TestStripANSI_MultipleSequences(t *testing.T) {
	in := "\x1b[1mBOLD\x1b[0m and \x1b[31mRED\x1b[0m"
	got := highlight.StripANSI(in)
	want := "BOLD and RED"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestStripANSI_Empty(t *testing.T) {
	if got := highlight.StripANSI(""); got != "" {
		t.Errorf("empty input: got %q", got)
	}
}

func TestStripANSI_OnlyEscapeSequences(t *testing.T) {
	in := "\x1b[0m\x1b[1m\x1b[32m"
	got := highlight.StripANSI(in)
	if got != "" {
		t.Errorf("got %q, want empty string", got)
	}
}

// ── Highlight (non-terminal writer → plain passthrough) ──────────────────────

func TestHighlight_NonTerminal_PlainPassthrough(t *testing.T) {
	// bytes.Buffer is not a terminal, so Highlight must return raw text unchanged.
	var buf bytes.Buffer
	src := `{"key": "value"}`
	err := highlight.Highlight(&buf, src, format.FormatJSON, "monokai")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if buf.String() != src {
		t.Errorf("got %q, want %q", buf.String(), src)
	}
}

func TestHighlight_UnknownFormat_PlainPassthrough(t *testing.T) {
	var buf bytes.Buffer
	src := "raw data"
	err := highlight.Highlight(&buf, src, format.FormatUnknown, "monokai")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if buf.String() != src {
		t.Errorf("got %q, want %q", buf.String(), src)
	}
}

func TestHighlight_EmptyTheme_DefaultsToMonokai(t *testing.T) {
	// Should not panic or error with empty theme (falls back to monokai).
	var buf bytes.Buffer
	err := highlight.Highlight(&buf, `key: value`, format.FormatYAML, "")
	if err != nil {
		t.Fatalf("unexpected error with empty theme: %v", err)
	}
	// Still plain since not a terminal.
	if buf.String() != "key: value" {
		t.Errorf("got %q, want plain text", buf.String())
	}
}

// ── HighlightString ───────────────────────────────────────────────────────────

func TestHighlightString_JSONReturnsHighlighted(t *testing.T) {
	src := `{"x": 1}`
	got, err := highlight.HighlightString(src, format.FormatJSON, "monokai")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Highlighted output must contain the original tokens (stripped of ANSI).
	plain := highlight.StripANSI(got)
	if !strings.Contains(plain, "x") {
		t.Errorf("highlighted output missing 'x': %q", plain)
	}
	if !strings.Contains(plain, "1") {
		t.Errorf("highlighted output missing '1': %q", plain)
	}
}

func TestHighlightString_YAMLReturnsHighlighted(t *testing.T) {
	src := "key: value\n"
	got, err := highlight.HighlightString(src, format.FormatYAML, "monokai")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	plain := highlight.StripANSI(got)
	if !strings.Contains(plain, "key") {
		t.Errorf("missing 'key' in stripped output: %q", plain)
	}
}

func TestHighlightString_UnknownFormat_ReturnsSource(t *testing.T) {
	src := "raw data"
	got, err := highlight.HighlightString(src, format.FormatUnknown, "monokai")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != src {
		t.Errorf("got %q, want %q", got, src)
	}
}

func TestHighlightString_EmptyTheme_DefaultsToMonokai(t *testing.T) {
	src := `{"a": 1}`
	got, err := highlight.HighlightString(src, format.FormatJSON, "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Must produce something (not empty).
	if got == "" {
		t.Error("got empty string, expected highlighted output")
	}
}

func TestHighlightString_TOMLFormat(t *testing.T) {
	src := "[section]\nkey = \"value\"\n"
	got, err := highlight.HighlightString(src, format.FormatTOML, "monokai")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	plain := highlight.StripANSI(got)
	if !strings.Contains(plain, "key") {
		t.Errorf("missing 'key' in output: %q", plain)
	}
}

func TestHighlightString_XMLFormat(t *testing.T) {
	src := "<root><item>1</item></root>"
	got, err := highlight.HighlightString(src, format.FormatXML, "monokai")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	plain := highlight.StripANSI(got)
	if !strings.Contains(plain, "root") {
		t.Errorf("missing 'root' in output: %q", plain)
	}
}

func TestHighlightString_INIFormat(t *testing.T) {
	src := "[section]\nkey=value\n"
	got, err := highlight.HighlightString(src, format.FormatINI, "monokai")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	plain := highlight.StripANSI(got)
	if !strings.Contains(plain, "key") {
		t.Errorf("missing 'key' in output: %q", plain)
	}
}

func TestHighlightString_CSVFormat(t *testing.T) {
	// CSV maps to "text" lexer — should not error, and plain text returned with
	// at most trivial ANSI wrapping.
	src := "a,b,c\n1,2,3\n"
	got, err := highlight.HighlightString(src, format.FormatCSV, "monokai")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	plain := highlight.StripANSI(got)
	if !strings.Contains(plain, "a") {
		t.Errorf("missing 'a' in output: %q", plain)
	}
}

func TestHighlightString_DotenvFormat(t *testing.T) {
	src := "KEY=value\n"
	got, err := highlight.HighlightString(src, format.FormatDotenv, "monokai")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	plain := highlight.StripANSI(got)
	if !strings.Contains(plain, "KEY") {
		t.Errorf("missing 'KEY' in output: %q", plain)
	}
}

func TestHighlightString_JSONLFormat(t *testing.T) {
	// JSONL uses the JSON lexer.
	src := `{"a":1}` + "\n" + `{"b":2}` + "\n"
	got, err := highlight.HighlightString(src, format.FormatJSONL, "monokai")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	plain := highlight.StripANSI(got)
	if !strings.Contains(plain, "a") {
		t.Errorf("missing 'a' in output: %q", plain)
	}
}

func TestHighlightString_HCLFormat(t *testing.T) {
	src := "resource \"aws_instance\" \"web\" {\n  ami = \"abc\"\n}\n"
	got, err := highlight.HighlightString(src, format.FormatHCL, "monokai")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	plain := highlight.StripANSI(got)
	if !strings.Contains(plain, "resource") {
		t.Errorf("missing 'resource' in output: %q", plain)
	}
}
