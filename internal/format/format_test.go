package format_test

import (
	"testing"

	"github.com/PolskiGlizda/dconv/internal/format"
)

// ── String ────────────────────────────────────────────────────────────────────

func TestFormat_String(t *testing.T) {
	cases := []struct {
		f    format.Format
		want string
	}{
		{format.FormatJSON, "json"},
		{format.FormatYAML, "yaml"},
		{format.FormatTOML, "toml"},
		{format.FormatCSV, "csv"},
		{format.FormatXML, "xml"},
		{format.FormatINI, "ini"},
		{format.FormatHCL, "hcl"},
		{format.FormatJSONL, "jsonl"},
		{format.FormatDotenv, "dotenv"},
		{format.FormatUnknown, "unknown"},
	}
	for _, tc := range cases {
		if got := tc.f.String(); got != tc.want {
			t.Errorf("%v.String() = %q, want %q", tc.f, got, tc.want)
		}
	}
}

// ── All ───────────────────────────────────────────────────────────────────────

func TestAll_ReturnNineFormats(t *testing.T) {
	all := format.All()
	if len(all) != 9 {
		t.Errorf("All() returned %d formats, want 9", len(all))
	}
	for _, f := range all {
		if f == format.FormatUnknown {
			t.Error("All() must not include FormatUnknown")
		}
	}
}

// ── Parse ─────────────────────────────────────────────────────────────────────

func TestParse_AllFormats(t *testing.T) {
	cases := []struct {
		input string
		want  format.Format
	}{
		{"json", format.FormatJSON},
		{"JSON", format.FormatJSON},
		{"yaml", format.FormatYAML},
		{"yml", format.FormatYAML},
		{"YAML", format.FormatYAML},
		{"toml", format.FormatTOML},
		{"csv", format.FormatCSV},
		{"xml", format.FormatXML},
		{"ini", format.FormatINI},
		{"cfg", format.FormatINI},
		{"hcl", format.FormatHCL},
		{"tf", format.FormatHCL},
		{"jsonl", format.FormatJSONL},
		{"ndjson", format.FormatJSONL},
		{"dotenv", format.FormatDotenv},
		{"env", format.FormatDotenv},
	}
	for _, tc := range cases {
		got, err := format.Parse(tc.input)
		if err != nil {
			t.Errorf("Parse(%q) error: %v", tc.input, err)
			continue
		}
		if got != tc.want {
			t.Errorf("Parse(%q) = %v, want %v", tc.input, got, tc.want)
		}
	}
}

func TestParse_Unknown_Error(t *testing.T) {
	_, err := format.Parse("xlsx")
	if err == nil {
		t.Error("Parse(unknown) should return error")
	}
}

func TestParse_EmptyString_Error(t *testing.T) {
	_, err := format.Parse("")
	if err == nil {
		t.Error("Parse empty string should return error")
	}
}

func TestParse_Whitespace_Trimmed(t *testing.T) {
	f, err := format.Parse("  json  ")
	if err != nil {
		t.Fatalf("Parse with surrounding spaces: %v", err)
	}
	if f != format.FormatJSON {
		t.Errorf("got %v, want FormatJSON", f)
	}
}

// ── FromExtension ─────────────────────────────────────────────────────────────

func TestFromExtension_KnownExtensions(t *testing.T) {
	cases := []struct {
		ext  string
		want format.Format
	}{
		{".json", format.FormatJSON},
		{".yaml", format.FormatYAML},
		{".yml", format.FormatYAML},
		{".toml", format.FormatTOML},
		{".csv", format.FormatCSV},
		{".xml", format.FormatXML},
		{".ini", format.FormatINI},
		{".cfg", format.FormatINI},
		{".hcl", format.FormatHCL},
		{".tf", format.FormatHCL},
		{".jsonl", format.FormatJSONL},
		{".ndjson", format.FormatJSONL},
		{".env", format.FormatDotenv},
	}
	for _, tc := range cases {
		got := format.FromExtension(tc.ext)
		if got != tc.want {
			t.Errorf("FromExtension(%q) = %v, want %v", tc.ext, got, tc.want)
		}
	}
}

func TestFromExtension_CaseInsensitive(t *testing.T) {
	if format.FromExtension(".JSON") != format.FormatJSON {
		t.Error("FromExtension should be case-insensitive")
	}
	if format.FromExtension(".YAML") != format.FormatYAML {
		t.Error("FromExtension should be case-insensitive")
	}
}

func TestFromExtension_Unknown(t *testing.T) {
	if got := format.FromExtension(".txt"); got != format.FormatUnknown {
		t.Errorf("FromExtension(.txt) = %v, want FormatUnknown", got)
	}
}

// ── FromPath ──────────────────────────────────────────────────────────────────

func TestFromPath(t *testing.T) {
	cases := []struct {
		path string
		want format.Format
	}{
		{"data.json", format.FormatJSON},
		{"/tmp/config.yaml", format.FormatYAML},
		{"./settings.toml", format.FormatTOML},
		{"records.csv", format.FormatCSV},
		{"document.xml", format.FormatXML},
		{"config.ini", format.FormatINI},
		{"infra.hcl", format.FormatHCL},
		{"events.jsonl", format.FormatJSONL},
		{".env", format.FormatDotenv},
		{"no_extension", format.FormatUnknown},
		{"file.unknown", format.FormatUnknown},
	}
	for _, tc := range cases {
		got := format.FromPath(tc.path)
		if got != tc.want {
			t.Errorf("FromPath(%q) = %v, want %v", tc.path, got, tc.want)
		}
	}
}

// ── Sniff ─────────────────────────────────────────────────────────────────────

func TestSniff_JSON(t *testing.T) {
	cases := []string{
		`{"key":"value"}`,
		`[1,2,3]`,
		`{"nested":{"a":1}}`,
	}
	for _, c := range cases {
		if got := format.Sniff([]byte(c)); got != format.FormatJSON {
			t.Errorf("Sniff(%q) = %v, want JSON", c, got)
		}
	}
}

func TestSniff_JSONL(t *testing.T) {
	src := `{"a":1}` + "\n" + `{"b":2}` + "\n" + `{"c":3}`
	if got := format.Sniff([]byte(src)); got != format.FormatJSONL {
		t.Errorf("Sniff(JSONL) = %v, want JSONL", got)
	}
}

func TestSniff_XML(t *testing.T) {
	cases := []string{
		`<root><item>1</item></root>`,
		`<?xml version="1.0"?><data/>`,
	}
	for _, c := range cases {
		if got := format.Sniff([]byte(c)); got != format.FormatXML {
			t.Errorf("Sniff(%q) = %v, want XML", c, got)
		}
	}
}

func TestSniff_YAML(t *testing.T) {
	src := "name: alice\nage: 30\nactive: true\n"
	if got := format.Sniff([]byte(src)); got != format.FormatYAML {
		t.Errorf("Sniff(YAML) = %v, want YAML", got)
	}
}

func TestSniff_TOML(t *testing.T) {
	src := "[server]\nhost = \"localhost\"\nport = 8080\n"
	if got := format.Sniff([]byte(src)); got != format.FormatTOML {
		t.Errorf("Sniff(TOML) = %v, want TOML (got %v)", got, got)
	}
}

func TestSniff_Dotenv(t *testing.T) {
	src := "DB_HOST=localhost\nDB_PORT=5432\nAPP_ENV=production\n"
	if got := format.Sniff([]byte(src)); got != format.FormatDotenv {
		t.Errorf("Sniff(Dotenv) = %v, want Dotenv", got)
	}
}

func TestSniff_INI(t *testing.T) {
	src := "[section]\nkey = value\nother = 42\n"
	got := format.Sniff([]byte(src))
	// INI and TOML have similar syntax; either is acceptable for basic [section]\nkey = value
	if got != format.FormatINI && got != format.FormatTOML {
		t.Errorf("Sniff(INI-like) = %v, want INI or TOML", got)
	}
}

func TestSniff_Empty_Unknown(t *testing.T) {
	if got := format.Sniff([]byte{}); got != format.FormatUnknown {
		t.Errorf("Sniff(empty) = %v, want FormatUnknown", got)
	}
	if got := format.Sniff([]byte("   \n\t  ")); got != format.FormatUnknown {
		t.Errorf("Sniff(whitespace) = %v, want FormatUnknown", got)
	}
}

// ── Detect ────────────────────────────────────────────────────────────────────

func TestDetect_ExtensionWinsOverContent(t *testing.T) {
	// File has .json extension but YAML content: extension wins.
	yamlContent := []byte("name: alice\nage: 30\n")
	got := format.Detect("data.json", yamlContent)
	if got != format.FormatJSON {
		t.Errorf("Detect: extension should win over sniff; got %v", got)
	}
}

func TestDetect_FallsBackToSniff(t *testing.T) {
	// No extension: sniff kicks in.
	jsonContent := []byte(`{"x":1}`)
	got := format.Detect("no_extension", jsonContent)
	if got != format.FormatJSON {
		t.Errorf("Detect with no extension: got %v, want JSON", got)
	}
}

// ── ReplaceExtension ─────────────────────────────────────────────────────────

func TestReplaceExtension(t *testing.T) {
	cases := []struct {
		path string
		f    format.Format
		want string
	}{
		{"data.json", format.FormatYAML, "data.yaml"},
		{"config.toml", format.FormatJSON, "config.json"},
		{"/tmp/file.csv", format.FormatXML, "/tmp/file.xml"},
		{"input.yaml", format.FormatTOML, "input.toml"},
		{"data.json", format.FormatDotenv, "data.env"},
	}
	for _, tc := range cases {
		got := format.ReplaceExtension(tc.path, tc.f)
		if got != tc.want {
			t.Errorf("ReplaceExtension(%q, %v) = %q, want %q", tc.path, tc.f, got, tc.want)
		}
	}
}

// ── Extensions ────────────────────────────────────────────────────────────────

func TestExtensions_NonEmpty(t *testing.T) {
	for _, f := range format.All() {
		if len(f.Extensions()) == 0 {
			t.Errorf("%v.Extensions() is empty", f)
		}
	}
}

func TestExtensions_HasLeadingDot(t *testing.T) {
	for _, f := range format.All() {
		for _, ext := range f.Extensions() {
			if len(ext) == 0 || ext[0] != '.' {
				t.Errorf("%v extension %q does not start with '.'", f, ext)
			}
		}
	}
}
