package convert_test

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/PolskiGlizda/dconv/internal/codec"
	"github.com/PolskiGlizda/dconv/internal/convert"
	"github.com/PolskiGlizda/dconv/internal/format"
)

// convert runs input through the Converter and returns the output string.
func doConvert(t *testing.T, input string, opts convert.Options) (string, error) {
	t.Helper()
	var buf bytes.Buffer
	err := convert.New().Convert(strings.NewReader(input), &buf, opts)
	return buf.String(), err
}

// opts is a convenience builder for Options.
func opts(in, out format.Format) convert.Options {
	return convert.Options{
		InputFormat:  in,
		OutputFormat: out,
		EncodeOpts:   codec.EncodeOptions{Indent: 2},
	}
}

// ── Cross-format conversions ──────────────────────────────────────────────────

func TestConvert_JSON_to_YAML(t *testing.T) {
	out, err := doConvert(t, `{"name":"alice","age":30}`, opts(format.FormatJSON, format.FormatYAML))
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if !strings.Contains(out, "name: alice") || !strings.Contains(out, "age: 30") {
		t.Errorf("unexpected output:\n%s", out)
	}
}

func TestConvert_YAML_to_JSON(t *testing.T) {
	src := "name: alice\nage: 30\n"
	out, err := doConvert(t, src, opts(format.FormatYAML, format.FormatJSON))
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if !strings.Contains(out, `"name"`) || !strings.Contains(out, `"alice"`) {
		t.Errorf("unexpected output:\n%s", out)
	}
}

func TestConvert_JSON_to_TOML(t *testing.T) {
	out, err := doConvert(t, `{"host":"localhost","port":5432}`, opts(format.FormatJSON, format.FormatTOML))
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if !strings.Contains(out, "host") || !strings.Contains(out, "localhost") {
		t.Errorf("unexpected output:\n%s", out)
	}
}

func TestConvert_TOML_to_JSON(t *testing.T) {
	src := "host = \"localhost\"\nport = 5432\n"
	out, err := doConvert(t, src, opts(format.FormatTOML, format.FormatJSON))
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if !strings.Contains(out, `"host"`) {
		t.Errorf("unexpected output:\n%s", out)
	}
}

func TestConvert_JSON_to_XML(t *testing.T) {
	out, err := doConvert(t, `{"root":{"name":"alice"}}`, opts(format.FormatJSON, format.FormatXML))
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if !strings.Contains(out, "<root>") || !strings.Contains(out, "alice") {
		t.Errorf("unexpected XML output:\n%s", out)
	}
}

func TestConvert_XML_to_JSON(t *testing.T) {
	src := `<person id="1"><name>alice</name></person>`
	out, err := doConvert(t, src, opts(format.FormatXML, format.FormatJSON))
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	// Attribute becomes @id key.
	if !strings.Contains(out, `"@id"`) {
		t.Errorf("expected @id attribute in JSON output:\n%s", out)
	}
	if !strings.Contains(out, "alice") {
		t.Errorf("expected alice in output:\n%s", out)
	}
}

func TestConvert_JSON_to_CSV_Flatten(t *testing.T) {
	src := `[{"name":"alice","age":30},{"name":"bob","age":25}]`
	o := opts(format.FormatJSON, format.FormatCSV)
	out, err := doConvert(t, src, o)
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if !strings.Contains(out, "name") || !strings.Contains(out, "alice") {
		t.Errorf("unexpected CSV output:\n%s", out)
	}
}

func TestConvert_JSONL_to_YAML(t *testing.T) {
	src := `{"name":"alice"}` + "\n" + `{"name":"bob"}` + "\n"
	out, err := doConvert(t, src, opts(format.FormatJSONL, format.FormatYAML))
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if !strings.Contains(out, "alice") || !strings.Contains(out, "bob") {
		t.Errorf("unexpected output:\n%s", out)
	}
}

func TestConvert_JSON_to_JSONL(t *testing.T) {
	src := `[{"a":1},{"a":2}]`
	out, err := doConvert(t, src, opts(format.FormatJSON, format.FormatJSONL))
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 2 {
		t.Errorf("expected 2 JSONL lines, got %d:\n%s", len(lines), out)
	}
}

func TestConvert_JSON_to_Dotenv_Flatten(t *testing.T) {
	src := `{"DB":{"HOST":"localhost","PORT":"5432"}}`
	o := opts(format.FormatJSON, format.FormatDotenv)
	o.Flatten = true
	out, err := doConvert(t, src, o)
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if !strings.Contains(out, "DB__HOST=localhost") {
		t.Errorf("expected DB__HOST=localhost:\n%s", out)
	}
}

func TestConvert_JSON_to_INI(t *testing.T) {
	src := `{"server":{"host":"localhost","port":"8080"}}`
	out, err := doConvert(t, src, opts(format.FormatJSON, format.FormatINI))
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if !strings.Contains(out, "[server]") || !strings.Contains(out, "host") {
		t.Errorf("unexpected INI output:\n%s", out)
	}
}

func TestConvert_JSON_to_HCL(t *testing.T) {
	src := `{"host":"localhost","port":8080}`
	out, err := doConvert(t, src, opts(format.FormatJSON, format.FormatHCL))
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if !strings.Contains(out, "host") || !strings.Contains(out, "localhost") {
		t.Errorf("unexpected HCL output:\n%s", out)
	}
}

// ── Transforms ────────────────────────────────────────────────────────────────

func TestConvert_SortKeys(t *testing.T) {
	src := `{"z":1,"a":2,"m":3}`
	o := opts(format.FormatJSON, format.FormatJSON)
	o.EncodeOpts = codec.EncodeOptions{Compact: true, SortKeys: true}
	out, err := doConvert(t, src, o)
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if out != `{"a":2,"m":3,"z":1}` {
		t.Errorf("sort-keys: got %q", out)
	}
}

func TestConvert_Compact(t *testing.T) {
	src := `{"x":1,"y":2}`
	o := opts(format.FormatJSON, format.FormatJSON)
	o.EncodeOpts = codec.EncodeOptions{Compact: true}
	out, err := doConvert(t, src, o)
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if strings.Contains(out, "\n") || strings.Contains(out, "  ") {
		t.Errorf("compact output should have no whitespace: %q", out)
	}
}

func TestConvert_NullPolicy_Skip(t *testing.T) {
	src := `{"name":"alice","missing":null}`
	o := opts(format.FormatJSON, format.FormatTOML)
	o.NullPolicy = convert.NullPolicySkip
	out, err := doConvert(t, src, o)
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if strings.Contains(out, "missing") {
		t.Errorf("null key should be skipped; got:\n%s", out)
	}
}

func TestConvert_NullPolicy_Empty(t *testing.T) {
	src := `{"name":"alice","tag":null}`
	o := opts(format.FormatJSON, format.FormatTOML)
	o.NullPolicy = convert.NullPolicyEmpty
	out, err := doConvert(t, src, o)
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	// tag should appear as empty string in TOML.
	if !strings.Contains(out, "tag") {
		t.Errorf("null key should be kept as empty; got:\n%s", out)
	}
}

func TestConvert_NullPolicy_Error(t *testing.T) {
	src := `{"name":"alice","tag":null}`
	o := opts(format.FormatJSON, format.FormatTOML)
	o.NullPolicy = convert.NullPolicyError
	_, err := doConvert(t, src, o)
	if err == nil {
		t.Error("NullPolicyError should return error when null is present")
	}
	var ce *convert.ConvertError
	if !errors.As(err, &ce) {
		t.Errorf("expected ConvertError, got %T: %v", err, err)
	}
}

// ── Validate mode ─────────────────────────────────────────────────────────────

func TestConvert_Validate_ValidInput(t *testing.T) {
	o := opts(format.FormatJSON, format.FormatYAML)
	o.Validate = true
	_, err := doConvert(t, `{"ok":true}`, o)
	if err != nil {
		t.Errorf("valid input should not return error in validate mode: %v", err)
	}
}

func TestConvert_Validate_InvalidInput(t *testing.T) {
	o := opts(format.FormatJSON, format.FormatYAML)
	o.Validate = true
	_, err := doConvert(t, `{invalid json`, o)
	if err == nil {
		t.Error("invalid input should return error in validate mode")
	}
}

func TestConvert_Validate_DoesNotWriteOutput(t *testing.T) {
	o := opts(format.FormatJSON, format.FormatYAML)
	o.Validate = true
	out, err := doConvert(t, `{"x":1}`, o)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out != "" {
		t.Errorf("validate mode should produce no output, got: %q", out)
	}
}

// ── Error cases ───────────────────────────────────────────────────────────────

func TestConvert_UnsupportedInputFormat_Error(t *testing.T) {
	o := opts(format.FormatUnknown, format.FormatJSON)
	_, err := doConvert(t, `{}`, o)
	if err == nil {
		t.Error("unsupported input format should return error")
	}
	var ce *convert.ConvertError
	if !errors.As(err, &ce) {
		t.Errorf("expected ConvertError, got %T", err)
	}
	if ce.Phase != convert.PhaseDetect {
		t.Errorf("expected PhaseDetect, got %v", ce.Phase)
	}
}

func TestConvert_DecodeError_WrapsPhase(t *testing.T) {
	o := opts(format.FormatJSON, format.FormatYAML)
	_, err := doConvert(t, `{broken`, o)
	if err == nil {
		t.Error("broken JSON should return error")
	}
	var ce *convert.ConvertError
	if !errors.As(err, &ce) {
		t.Errorf("expected ConvertError, got %T: %v", err, err)
	}
	if ce.Phase != convert.PhaseDecoding {
		t.Errorf("expected PhaseDecoding, got %v", ce.Phase)
	}
}

func TestConvert_ConvertError_Error_IncludesPhase(t *testing.T) {
	o := opts(format.FormatJSON, format.FormatYAML)
	_, err := doConvert(t, `{bad}`, o)
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "decode") {
		t.Errorf("error string should include phase name; got: %v", err)
	}
}

// ── JSONL style ───────────────────────────────────────────────────────────────

func TestConvert_JSONLStyle_Array(t *testing.T) {
	src := `[{"a":1},{"a":2}]`
	o := opts(format.FormatJSON, format.FormatJSONL)
	o.JSONLStyle = convert.JSONLStyleArray
	out, err := doConvert(t, src, o)
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 2 {
		t.Errorf("expected 2 JSONL lines; got %d:\n%s", len(lines), out)
	}
}
