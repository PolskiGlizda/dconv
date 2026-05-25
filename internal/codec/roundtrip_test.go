package codec_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/PolskiGlizda/dconv/internal/codec"
	"github.com/PolskiGlizda/dconv/internal/node"
)

// roundTripNode encodes then decodes a node and returns the decoded copy.
func roundTripJSON(t *testing.T, n *node.Node, opts codec.EncodeOptions) *node.Node {
	t.Helper()
	var buf bytes.Buffer
	jsonC := codec.JSONCodec{}
	if err := jsonC.Encode(&buf, n, opts); err != nil {
		t.Fatalf("JSON encode: %v", err)
	}
	out, err := jsonC.Decode(strings.NewReader(buf.String()), codec.DecodeOptions{})
	if err != nil {
		t.Fatalf("JSON decode: %v (encoded: %s)", err, buf.String())
	}
	return out
}

func roundTripYAML(t *testing.T, n *node.Node, opts codec.EncodeOptions) *node.Node {
	t.Helper()
	var buf bytes.Buffer
	yamlC := codec.YAMLCodec{}
	if err := yamlC.Encode(&buf, n, opts); err != nil {
		t.Fatalf("YAML encode: %v", err)
	}
	out, err := yamlC.Decode(strings.NewReader(buf.String()), codec.DecodeOptions{})
	if err != nil {
		t.Fatalf("YAML decode: %v (encoded: %s)", err, buf.String())
	}
	return out
}

func roundTripTOML(t *testing.T, n *node.Node, opts codec.EncodeOptions) *node.Node {
	t.Helper()
	var buf bytes.Buffer
	tomlC := codec.TOMLCodec{}
	if err := tomlC.Encode(&buf, n, opts); err != nil {
		t.Fatalf("TOML encode: %v", err)
	}
	out, err := tomlC.Decode(strings.NewReader(buf.String()), codec.DecodeOptions{})
	if err != nil {
		t.Fatalf("TOML decode: %v (encoded: %s)", err, buf.String())
	}
	return out
}

// assertNodeEqual checks node equality by JSON round-trip (simplest canonical form).
func assertNodeEqual(t *testing.T, label string, want, got *node.Node) {
	t.Helper()
	var wantBuf, gotBuf bytes.Buffer
	opts := codec.EncodeOptions{Compact: true, SortKeys: true}
	jsonC := codec.JSONCodec{}
	if err := jsonC.Encode(&wantBuf, want, opts); err != nil {
		t.Fatalf("%s: encode want: %v", label, err)
	}
	if err := jsonC.Encode(&gotBuf, got, opts); err != nil {
		t.Fatalf("%s: encode got: %v", label, err)
	}
	if wantBuf.String() != gotBuf.String() {
		t.Errorf("%s:\n  want: %s\n   got: %s", label, wantBuf.String(), gotBuf.String())
	}
}

// ── JSON round-trip tests ───────────────────────────────────────────────────

func TestJSON_RoundTrip_Scalars(t *testing.T) {
	cases := []struct {
		name string
		src  string
	}{
		{"null", `null`},
		{"true", `true`},
		{"false", `false`},
		{"int", `42`},
		{"negative int", `-7`},
		{"float", `3.14`},
		{"string", `"hello world"`},
		{"empty string", `""`},
		{"unicode", `"こんにちは"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			n, err := codec.JSONCodec{}.Decode(strings.NewReader(tc.src), codec.DecodeOptions{})
			if err != nil {
				t.Fatalf("decode: %v", err)
			}
			got := roundTripJSON(t, n, codec.EncodeOptions{Compact: true})
			assertNodeEqual(t, tc.name, n, got)
		})
	}
}

func TestJSON_IntFloat_Distinction(t *testing.T) {
	src := `{"count":10,"ratio":0.5,"large":1000000}`
	n, err := codec.JSONCodec{}.Decode(strings.NewReader(src), codec.DecodeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if n.Fields["count"].Kind != node.KindInt {
		t.Errorf("count: expected KindInt, got %s", n.Fields["count"].Kind)
	}
	if n.Fields["ratio"].Kind != node.KindFloat {
		t.Errorf("ratio: expected KindFloat, got %s", n.Fields["ratio"].Kind)
	}
	if n.Fields["large"].Kind != node.KindInt {
		t.Errorf("large: expected KindInt, got %s", n.Fields["large"].Kind)
	}
}

func TestJSON_KeyOrder_Preserved(t *testing.T) {
	src := `{"z":1,"a":2,"m":3}`
	n, err := codec.JSONCodec{}.Decode(strings.NewReader(src), codec.DecodeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"z", "a", "m"}
	for i, k := range n.Keys {
		if k != want[i] {
			t.Errorf("key[%d]: want %q, got %q", i, want[i], k)
		}
	}
}

func TestJSON_Nested_RoundTrip(t *testing.T) {
	src := `{"name":"alice","address":{"city":"Warsaw","zip":"00-001"},"tags":["go","cli"]}`
	n, err := codec.JSONCodec{}.Decode(strings.NewReader(src), codec.DecodeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	got := roundTripJSON(t, n, codec.EncodeOptions{Indent: 2})
	assertNodeEqual(t, "nested", n, got)
}

func TestJSON_DuplicateKey_Strict(t *testing.T) {
	src := `{"a":1,"a":2}`
	_, err := codec.JSONCodec{}.Decode(strings.NewReader(src), codec.DecodeOptions{Strict: true})
	if err == nil {
		t.Error("expected error on duplicate key with strict mode")
	}
}

func TestJSON_DuplicateKey_LastWins(t *testing.T) {
	src := `{"a":1,"a":2}`
	n, err := codec.JSONCodec{}.Decode(strings.NewReader(src), codec.DecodeOptions{Strict: false})
	if err != nil {
		t.Fatal(err)
	}
	if n.Fields["a"].Int != 2 {
		t.Errorf("expected last value 2, got %d", n.Fields["a"].Int)
	}
}

// ── YAML round-trip tests ───────────────────────────────────────────────────

func TestYAML_RoundTrip_Basic(t *testing.T) {
	src := "name: alice\nage: 30\nactive: true\nscore: 9.5\n"
	n, err := codec.YAMLCodec{}.Decode(strings.NewReader(src), codec.DecodeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if n.Fields["name"].Str != "alice" {
		t.Errorf("name: want alice, got %q", n.Fields["name"].Str)
	}
	if n.Fields["age"].Kind != node.KindInt {
		t.Errorf("age: want KindInt, got %s", n.Fields["age"].Kind)
	}
	if n.Fields["active"].Kind != node.KindBool || !n.Fields["active"].Bool {
		t.Errorf("active: expected true bool")
	}
	got := roundTripYAML(t, n, codec.EncodeOptions{Indent: 2})
	assertNodeEqual(t, "yaml basic", n, got)
}

func TestYAML_Null(t *testing.T) {
	src := "key: null\n"
	n, err := codec.YAMLCodec{}.Decode(strings.NewReader(src), codec.DecodeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if n.Fields["key"].Kind != node.KindNull {
		t.Errorf("expected KindNull, got %s", n.Fields["key"].Kind)
	}
}

// ── TOML round-trip tests ───────────────────────────────────────────────────

func TestTOML_RoundTrip_Basic(t *testing.T) {
	src := `name = "alice"` + "\nage = 30\nactive = true\n"
	n, err := codec.TOMLCodec{}.Decode(strings.NewReader(src), codec.DecodeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	got := roundTripTOML(t, n, codec.EncodeOptions{})
	assertNodeEqual(t, "toml basic", n, got)
}

func TestTOML_NullPolicy_Skip(t *testing.T) {
	obj := node.ObjectNode(3)
	obj.Set("name", node.StringNode("alice"))
	obj.Set("middle", node.Null)
	obj.Set("age", node.IntNode(30))

	result, err := codec.ApplyNullPolicy(obj, codec.NullPolicySkip)
	if err != nil {
		t.Fatal(err)
	}
	if _, exists := result.Fields["middle"]; exists {
		t.Error("expected null key 'middle' to be removed with NullPolicySkip")
	}
	if len(result.Keys) != 2 {
		t.Errorf("expected 2 keys after skip, got %d", len(result.Keys))
	}
}

func TestTOML_NullPolicy_Empty(t *testing.T) {
	obj := node.ObjectNode(2)
	obj.Set("name", node.StringNode("alice"))
	obj.Set("middle", node.Null)

	result, err := codec.ApplyNullPolicy(obj, codec.NullPolicyEmpty)
	if err != nil {
		t.Fatal(err)
	}
	if result.Fields["middle"].Kind != node.KindString || result.Fields["middle"].Str != "" {
		t.Errorf("expected empty string for null with NullPolicyEmpty")
	}
}

func TestTOML_NullPolicy_Error(t *testing.T) {
	obj := node.ObjectNode(1)
	obj.Set("key", node.Null)

	_, err := codec.ApplyNullPolicy(obj, codec.NullPolicyError)
	if err == nil {
		t.Error("expected error with NullPolicyError")
	}
}

// ── CSV round-trip tests ────────────────────────────────────────────────────

func TestCSV_Decode_Basic(t *testing.T) {
	src := "name,age,city\nalice,30,Warsaw\nbob,25,Krakow\n"
	n, err := codec.CSVCodec{}.Decode(strings.NewReader(src), codec.DecodeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if n.Kind != node.KindArray {
		t.Fatalf("expected KindArray, got %s", n.Kind)
	}
	if len(n.Items) != 2 {
		t.Fatalf("expected 2 rows, got %d", len(n.Items))
	}
	if n.Items[0].Fields["name"].Str != "alice" {
		t.Errorf("row 0 name: want alice, got %q", n.Items[0].Fields["name"].Str)
	}
}

func TestCSV_Encode_Nested_Error(t *testing.T) {
	obj := node.ObjectNode(1)
	nested := node.ObjectNode(1)
	nested.Set("city", node.StringNode("Warsaw"))
	obj.Set("address", nested)
	arr := node.ArrayNode(1)
	arr.Append(obj)

	var buf bytes.Buffer
	err := codec.CSVCodec{}.Encode(&buf, arr, codec.EncodeOptions{})
	if err == nil {
		t.Error("expected error on nested structure without --flatten")
	}
}

func TestCSV_Flatten(t *testing.T) {
	obj := node.ObjectNode(2)
	addr := node.ObjectNode(2)
	addr.Set("city", node.StringNode("Warsaw"))
	addr.Set("zip", node.StringNode("00-001"))
	obj.Set("name", node.StringNode("alice"))
	obj.Set("address", addr)
	arr := node.ArrayNode(1)
	arr.Append(obj)

	var buf bytes.Buffer
	err := codec.CSVCodec{}.EncodeWithFlatten(&buf, arr, codec.EncodeOptions{}, true, ".")
	if err != nil {
		t.Fatalf("flatten encode: %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, "address.city") {
		t.Errorf("expected flattened key 'address.city' in: %s", out)
	}
}

// ── XML round-trip tests ────────────────────────────────────────────────────

func TestXML_Decode_Attributes(t *testing.T) {
	src := `<db id="1" enabled="true"><host>localhost</host></db>`
	n, err := codec.XMLCodec{}.Decode(strings.NewReader(src), codec.DecodeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	db := n.Fields["db"]
	if db == nil {
		t.Fatal("expected 'db' key")
	}
	if db.Fields["@id"] == nil || db.Fields["@id"].Str != "1" {
		t.Errorf("expected @id=1, got %v", db.Fields["@id"])
	}
	if db.Fields["@enabled"] == nil || db.Fields["@enabled"].Str != "true" {
		t.Errorf("expected @enabled=true, got %v", db.Fields["@enabled"])
	}
	if db.Fields["host"] == nil || db.Fields["host"].Str != "localhost" {
		t.Errorf("expected host=localhost, got %v", db.Fields["host"])
	}
}

// ── JSONL round-trip tests ──────────────────────────────────────────────────

func TestJSONL_Decode(t *testing.T) {
	src := `{"name":"alice","age":30}` + "\n" + `{"name":"bob","age":25}` + "\n"
	n, err := codec.JSONLCodec{}.Decode(strings.NewReader(src), codec.DecodeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if n.Kind != node.KindArray {
		t.Fatalf("expected KindArray, got %s", n.Kind)
	}
	if len(n.Items) != 2 {
		t.Fatalf("expected 2 items, got %d", len(n.Items))
	}
}

func TestJSONL_Encode(t *testing.T) {
	arr := node.ArrayNode(2)
	r1 := node.ObjectNode(1)
	r1.Set("name", node.StringNode("alice"))
	r2 := node.ObjectNode(1)
	r2.Set("name", node.StringNode("bob"))
	arr.Append(r1)
	arr.Append(r2)

	var buf bytes.Buffer
	jsonlC := codec.JSONLCodec{}
	if err := jsonlC.Encode(&buf, arr, codec.EncodeOptions{}); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimRight(buf.String(), "\n"), "\n")
	if len(lines) != 2 {
		t.Errorf("expected 2 lines, got %d: %q", len(lines), buf.String())
	}
}

// ── Dotenv tests ────────────────────────────────────────────────────────────

func TestDotenv_RoundTrip(t *testing.T) {
	src := "NAME=alice\nPORT=5432\nDEBUG=false\n"
	n, err := codec.DotenvCodec{}.Decode(strings.NewReader(src), codec.DecodeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if n.Fields["NAME"] == nil || n.Fields["NAME"].Str != "alice" {
		t.Errorf("NAME: want alice, got %v", n.Fields["NAME"])
	}
}

func TestDotenv_Encode_Nested_Error(t *testing.T) {
	obj := node.ObjectNode(1)
	nested := node.ObjectNode(1)
	nested.Set("host", node.StringNode("localhost"))
	obj.Set("db", nested)

	var buf bytes.Buffer
	err := codec.DotenvCodec{}.Encode(&buf, obj, codec.EncodeOptions{})
	if err == nil {
		t.Error("expected error on nested structure without --flatten")
	}
}

func TestDotenv_Flatten(t *testing.T) {
	obj := node.ObjectNode(1)
	db := node.ObjectNode(1)
	db.Set("HOST", node.StringNode("localhost"))
	obj.Set("DATABASE", db)

	var buf bytes.Buffer
	err := codec.DotenvCodec{}.EncodeWithFlatten(&buf, obj, codec.EncodeOptions{}, true, "__")
	if err != nil {
		t.Fatalf("flatten: %v", err)
	}
	if !strings.Contains(buf.String(), "DATABASE__HOST=localhost") {
		t.Errorf("expected DATABASE__HOST=localhost in:\n%s", buf.String())
	}
}
