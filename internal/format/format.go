// Package format defines the Format enum and auto-detection logic.
package format

import (
	"bytes"
	"fmt"
	"path/filepath"
	"strings"
)

// Format identifies a supported data format.
type Format uint8

const (
	FormatUnknown Format = iota
	FormatJSON
	FormatYAML
	FormatTOML
	FormatCSV
	FormatXML
	FormatINI
	FormatHCL
	FormatJSONL
	FormatDotenv
)

// String returns the canonical lowercase name for the format.
func (f Format) String() string {
	switch f {
	case FormatJSON:
		return "json"
	case FormatYAML:
		return "yaml"
	case FormatTOML:
		return "toml"
	case FormatCSV:
		return "csv"
	case FormatXML:
		return "xml"
	case FormatINI:
		return "ini"
	case FormatHCL:
		return "hcl"
	case FormatJSONL:
		return "jsonl"
	case FormatDotenv:
		return "dotenv"
	default:
		return "unknown"
	}
}

// Extensions returns the file extensions associated with this format.
func (f Format) Extensions() []string {
	switch f {
	case FormatJSON:
		return []string{".json"}
	case FormatYAML:
		return []string{".yaml", ".yml"}
	case FormatTOML:
		return []string{".toml"}
	case FormatCSV:
		return []string{".csv"}
	case FormatXML:
		return []string{".xml"}
	case FormatINI:
		return []string{".ini", ".cfg"}
	case FormatHCL:
		return []string{".hcl", ".tf"}
	case FormatJSONL:
		return []string{".jsonl", ".ndjson"}
	case FormatDotenv:
		return []string{".env"}
	default:
		return nil
	}
}

// All returns all known (non-unknown) formats.
func All() []Format {
	return []Format{
		FormatJSON, FormatYAML, FormatTOML, FormatCSV,
		FormatXML, FormatINI, FormatHCL, FormatJSONL, FormatDotenv,
	}
}

// Parse converts a string name to a Format. Case-insensitive.
func Parse(s string) (Format, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "json":
		return FormatJSON, nil
	case "yaml", "yml":
		return FormatYAML, nil
	case "toml":
		return FormatTOML, nil
	case "csv":
		return FormatCSV, nil
	case "xml":
		return FormatXML, nil
	case "ini", "cfg":
		return FormatINI, nil
	case "hcl", "tf":
		return FormatHCL, nil
	case "jsonl", "ndjson":
		return FormatJSONL, nil
	case "dotenv", "env":
		return FormatDotenv, nil
	default:
		return FormatUnknown, fmt.Errorf(
			"unknown format %q (supported: json, yaml, toml, csv, xml, ini, hcl, jsonl, dotenv)", s,
		)
	}
}

// FromExtension returns the format associated with a file extension (including leading dot).
// Returns FormatUnknown if unrecognised.
func FromExtension(ext string) Format {
	switch strings.ToLower(ext) {
	case ".json":
		return FormatJSON
	case ".yaml", ".yml":
		return FormatYAML
	case ".toml":
		return FormatTOML
	case ".csv":
		return FormatCSV
	case ".xml":
		return FormatXML
	case ".ini", ".cfg":
		return FormatINI
	case ".hcl", ".tf":
		return FormatHCL
	case ".jsonl", ".ndjson":
		return FormatJSONL
	case ".env":
		return FormatDotenv
	default:
		return FormatUnknown
	}
}

// FromPath derives the format from the file extension in a path.
func FromPath(path string) Format {
	return FromExtension(filepath.Ext(path))
}

// Sniff attempts to detect the format by inspecting the content of the data.
// It is a best-effort heuristic; extension-based detection is preferred.
func Sniff(content []byte) Format {
	trimmed := bytes.TrimSpace(content)
	if len(trimmed) == 0 {
		return FormatUnknown
	}

	// XML: starts with < (element or declaration)
	if trimmed[0] == '<' {
		return FormatXML
	}

	// JSON or JSONL: starts with { or [.
	// Guard against TOML/INI files whose first line is a [section] or [[table]]
	// header — those look like an opening JSON bracket but are not JSON arrays.
	if trimmed[0] == '{' || (trimmed[0] == '[' && !isSectionHeader(trimmed)) {
		// JSONL heuristic: multiple lines each starting with {
		lines := bytes.Split(trimmed, []byte("\n"))
		jsonlLines := 0
		for _, l := range lines {
			l = bytes.TrimSpace(l)
			if len(l) > 0 && l[0] == '{' {
				jsonlLines++
			}
		}
		if jsonlLines > 1 {
			return FormatJSONL
		}
		return FormatJSON
	}

	lines := bytes.Split(trimmed, []byte("\n"))
	tomlScore := 0
	yamlScore := 0
	csvScore := 0
	iniScore := 0
	hclScore := 0
	dotenvScore := 0

	for _, line := range lines {
		line = bytes.TrimSpace(line)
		if len(line) == 0 || line[0] == '#' || line[0] == ';' {
			continue
		}
		// TOML array-of-tables header [[table]] — unique to TOML
		if bytes.HasPrefix(line, []byte("[[")) {
			tomlScore += 3
			continue
		}
		// [section] header — shared by TOML and INI; not present in HCL
		if len(line) >= 2 && line[0] == '[' && bytes.Contains(line, []byte("]")) {
			tomlScore += 2
			iniScore += 2
			continue
		}
		// HCL block: identifier optionally followed by labels then {
		// e.g. "resource "aws_instance" "web" {" — ends with { and has no =
		if bytes.HasSuffix(line, []byte("{")) && !bytes.Contains(line, []byte("=")) {
			hclScore += 3
		}
		// TOML / HCL key = value (both use spaces around =)
		// Dotenv does NOT use spaces around =, so " = " is a strong TOML/HCL signal.
		if bytes.Contains(line, []byte(" = ")) {
			tomlScore++
			hclScore++
		}
		// Dotenv: KEY=value (no spaces around =)
		if idx := bytes.IndexByte(line, '='); idx > 0 {
			before := line[:idx]
			// Only dotenv if there are no spaces before the =
			if !bytes.Contains(before, []byte(" ")) && isEnvKey(bytes.TrimSpace(before)) {
				dotenvScore += 2
			}
		}
		// YAML key: value
		if bytes.Contains(line, []byte(": ")) || (len(line) > 1 && line[len(line)-1] == ':') {
			yamlScore++
		}
		// YAML list item
		if len(line) >= 2 && line[0] == '-' && line[1] == ' ' {
			yamlScore++
		}
		// CSV: comma-separated
		if bytes.Count(line, []byte(",")) >= 1 {
			csvScore++
		}
	}

	// Resolve by highest score.
	best := FormatUnknown
	bestScore := 0
	scores := []struct {
		f Format
		s int
	}{
		{FormatDotenv, dotenvScore},
		{FormatINI, iniScore},
		{FormatTOML, tomlScore}, // TOML before HCL: [section] is shared; prefer TOML on tie
		{FormatHCL, hclScore},
		{FormatYAML, yamlScore},
		{FormatCSV, csvScore},
	}
	for _, entry := range scores {
		if entry.s > bestScore {
			bestScore = entry.s
			best = entry.f
		}
	}
	return best
}

// isSectionHeader returns true when content begins with a TOML/INI section line
// of the form [identifier] or [[identifier]], rather than a JSON array.
// A JSON array element always starts with {, ", ', [, a digit, -, t, f, or n.
func isSectionHeader(content []byte) bool {
	// Grab the first line.
	firstLine := content
	if nl := bytes.IndexByte(content, '\n'); nl >= 0 {
		firstLine = content[:nl]
	}
	firstLine = bytes.TrimSpace(firstLine)

	if len(firstLine) < 3 || firstLine[0] != '[' {
		return false
	}
	// TOML array-of-tables: [[identifier]]
	if len(firstLine) >= 4 && firstLine[1] == '[' {
		return bytes.HasSuffix(firstLine, []byte("]]"))
	}
	// Regular [section]: must end with ] and inner must look like an identifier.
	if firstLine[len(firstLine)-1] != ']' {
		return false
	}
	inner := bytes.TrimSpace(firstLine[1 : len(firstLine)-1])
	if len(inner) == 0 {
		return false
	}
	// JSON array values start with: { " ' [ digit - t(rue) f(alse) n(ull)
	switch inner[0] {
	case '{', '"', '\'', '[', '-', 't', 'f', 'n':
		return false
	}
	if inner[0] >= '0' && inner[0] <= '9' {
		return false
	}
	return true
}

// isEnvKey returns true if b looks like a dotenv/shell variable name (A-Z, 0-9, _).
func isEnvKey(b []byte) bool {
	if len(b) == 0 {
		return false
	}
	for _, c := range b {
		if !((c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '_') {
			return false
		}
	}
	return true
}

// Detect returns the format for the given path and/or content.
// Priority: extension → content sniff.
func Detect(path string, content []byte) Format {
	if f := FromPath(path); f != FormatUnknown {
		return f
	}
	return Sniff(content)
}

// ReplaceExtension returns path with its extension replaced by the canonical
// extension of the given format.
func ReplaceExtension(path string, f Format) string {
	ext := f.Extensions()
	if len(ext) == 0 {
		return path
	}
	base := strings.TrimSuffix(path, filepath.Ext(path))
	return base + ext[0]
}
