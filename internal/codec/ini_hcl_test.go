package codec_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/PolskiGlizda/dconv/internal/codec"
	"github.com/PolskiGlizda/dconv/internal/node"
)

// ── INI ───────────────────────────────────────────────────────────────────────

func TestINI_Decode_Sections(t *testing.T) {
	src := "[server]\nhost = localhost\nport = 8080\n\n[database]\nurl = postgres://localhost/db\n"
	n, err := codec.INICodec{}.Decode(strings.NewReader(src), codec.DecodeOptions{})
	if err != nil {
		t.Fatalf("decode: %v", err)
	}

	srv := n.Fields["server"]
	if srv == nil {
		t.Fatal("expected 'server' section")
	}
	if srv.Fields["host"] == nil || srv.Fields["host"].Str != "localhost" {
		t.Errorf("server.host: got %v", srv.Fields["host"])
	}
	if srv.Fields["port"] == nil || srv.Fields["port"].Str != "8080" {
		t.Errorf("server.port: got %v", srv.Fields["port"])
	}

	db := n.Fields["database"]
	if db == nil {
		t.Fatal("expected 'database' section")
	}
	if db.Fields["url"] == nil || !strings.HasPrefix(db.Fields["url"].Str, "postgres://") {
		t.Errorf("database.url: got %v", db.Fields["url"])
	}
}

func TestINI_Decode_DefaultSection_TopLevel(t *testing.T) {
	src := "global = true\nversion = 2\n\n[section]\nkey = val\n"
	n, err := codec.INICodec{}.Decode(strings.NewReader(src), codec.DecodeOptions{})
	if err != nil {
		t.Fatalf("decode: %v", err)
	}

	// Keys without a section → top-level.
	if n.Fields["global"] == nil || n.Fields["global"].Str != "true" {
		t.Errorf("global key missing or wrong: %v", n.Fields["global"])
	}
	if n.Fields["version"] == nil || n.Fields["version"].Str != "2" {
		t.Errorf("version key missing or wrong: %v", n.Fields["version"])
	}
	// Named section still present.
	if n.Fields["section"] == nil {
		t.Error("expected 'section' key")
	}
}

func TestINI_Decode_DottedSectionName(t *testing.T) {
	src := "[server.http]\nport = 80\n"
	n, err := codec.INICodec{}.Decode(strings.NewReader(src), codec.DecodeOptions{})
	if err != nil {
		t.Fatalf("decode: %v", err)
	}

	srv := n.Fields["server"]
	if srv == nil {
		t.Fatal("expected 'server' key from dotted section")
	}
	http := srv.Fields["http"]
	if http == nil {
		t.Fatal("expected 'server.http' nested object")
	}
	if http.Fields["port"] == nil || http.Fields["port"].Str != "80" {
		t.Errorf("server.http.port: got %v", http.Fields["port"])
	}
}

func TestINI_Encode_Sections(t *testing.T) {
	obj := node.ObjectNode(2)
	srv := node.ObjectNode(2)
	srv.Set("host", node.StringNode("localhost"))
	srv.Set("port", node.StringNode("8080"))
	obj.Set("server", srv)

	var buf bytes.Buffer
	iniC := codec.INICodec{}
	if err := iniC.Encode(&buf, obj, codec.EncodeOptions{}); err != nil {
		t.Fatalf("encode: %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, "[server]") {
		t.Errorf("expected [server] section; got:\n%s", out)
	}
	if !strings.Contains(out, "host") || !strings.Contains(out, "localhost") {
		t.Errorf("expected host=localhost; got:\n%s", out)
	}
}

func TestINI_Encode_ScalarTopLevel(t *testing.T) {
	obj := node.ObjectNode(2)
	obj.Set("debug", node.BoolNode(true))
	obj.Set("level", node.IntNode(3))

	var buf bytes.Buffer
	iniC2 := codec.INICodec{}
	if err := iniC2.Encode(&buf, obj, codec.EncodeOptions{}); err != nil {
		t.Fatalf("encode: %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, "debug") || !strings.Contains(out, "true") {
		t.Errorf("expected debug=true; got:\n%s", out)
	}
}

func TestINI_Encode_DeepNesting_Error(t *testing.T) {
	// 3 levels deep without flatten → error.
	obj := node.ObjectNode(1)
	lvl1 := node.ObjectNode(1)
	lvl2 := node.ObjectNode(1)
	lvl2.Set("key", node.StringNode("val"))
	lvl1.Set("sub", lvl2)
	obj.Set("section", lvl1)

	var buf bytes.Buffer
	err := codec.INICodec{}.Encode(&buf, obj, codec.EncodeOptions{})
	if err == nil {
		t.Error("expected error for depth>2 without flatten")
	}
}

func TestINI_Encode_Flatten(t *testing.T) {
	obj := node.ObjectNode(1)
	db := node.ObjectNode(2)
	db2 := node.ObjectNode(1)
	db2.Set("host", node.StringNode("localhost"))
	db.Set("primary", db2)
	obj.Set("database", db)

	var buf bytes.Buffer
	iniC3 := codec.INICodec{}
	if err := iniC3.EncodeWithFlatten(&buf, obj, codec.EncodeOptions{}, true, "."); err != nil {
		t.Fatalf("flatten encode: %v", err)
	}
	out := buf.String()
	// After flattening, "database.primary.host" becomes a flat key.
	if !strings.Contains(out, "database.primary.host") {
		t.Errorf("expected flattened key; got:\n%s", out)
	}
}

func TestINI_Decode_ParseError(t *testing.T) {
	// Not valid INI — gopkg.in/ini.v1 is fairly permissive, but a bare { should error.
	// We just verify the codec doesn't panic on unexpected input.
	src := "{{not ini content}}"
	// ini.v1 may or may not error on this; the test just ensures no panic.
	_, _ = codec.INICodec{}.Decode(strings.NewReader(src), codec.DecodeOptions{})
}

// ── HCL ───────────────────────────────────────────────────────────────────────

func TestHCL_Decode_BasicAttributes(t *testing.T) {
	src := "name = \"alice\"\nage  = 30\nenabled = true\nscore = 9.5\n"
	n, err := codec.HCLCodec{}.Decode(strings.NewReader(src), codec.DecodeOptions{})
	if err != nil {
		t.Fatalf("decode: %v", err)
	}

	if n.Fields["name"] == nil || n.Fields["name"].Str != "alice" {
		t.Errorf("name: got %v", n.Fields["name"])
	}
	if n.Fields["age"] == nil || n.Fields["age"].Kind != node.KindInt || n.Fields["age"].Int != 30 {
		t.Errorf("age: got %v", n.Fields["age"])
	}
	if n.Fields["enabled"] == nil || n.Fields["enabled"].Kind != node.KindBool || !n.Fields["enabled"].Bool {
		t.Errorf("enabled: got %v", n.Fields["enabled"])
	}
}

func TestHCL_Decode_Block(t *testing.T) {
	src := "server {\n  host = \"localhost\"\n  port = 8080\n}\n"
	n, err := codec.HCLCodec{}.Decode(strings.NewReader(src), codec.DecodeOptions{})
	if err != nil {
		t.Fatalf("decode: %v", err)
	}

	srv := n.Fields["server"]
	if srv == nil {
		t.Fatal("expected 'server' block")
	}
	if srv.Fields["host"] == nil || srv.Fields["host"].Str != "localhost" {
		t.Errorf("server.host: got %v", srv.Fields["host"])
	}
	if srv.Fields["port"] == nil || srv.Fields["port"].Int != 8080 {
		t.Errorf("server.port: got %v", srv.Fields["port"])
	}
}

func TestHCL_Decode_NestedBlocks(t *testing.T) {
	src := "resource \"aws_instance\" \"web\" {\n  ami = \"ami-abc123\"\n}\n"
	n, err := codec.HCLCodec{}.Decode(strings.NewReader(src), codec.DecodeOptions{})
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	// resource → aws_instance → web → { ami = "ami-abc123" }
	res := n.Fields["resource"]
	if res == nil {
		t.Fatal("expected 'resource' key")
	}
}

func TestHCL_Decode_ExprKeep_StoresAsString(t *testing.T) {
	// var.name is a variable reference — requires eval context.
	src := "region = var.region\n"
	n, err := codec.HCLCodec{ExprPolicy: codec.HCLExprKeep}.Decode(strings.NewReader(src), codec.DecodeOptions{})
	if err != nil {
		t.Fatalf("ExprKeep decode: %v", err)
	}
	region := n.Fields["region"]
	if region == nil {
		t.Fatal("expected 'region' key")
	}
	// Must be stored as a string (not fail).
	if region.Kind != node.KindString {
		t.Errorf("expected KindString for expression with ExprKeep; got %s", region.Kind)
	}
}

func TestHCL_Decode_ExprError_ReturnsError(t *testing.T) {
	src := "region = var.region\n"
	_, err := codec.HCLCodec{ExprPolicy: codec.HCLExprError}.Decode(strings.NewReader(src), codec.DecodeOptions{})
	if err == nil {
		t.Error("ExprError should return error for variable reference")
	}
}

func TestHCL_Decode_ParseError(t *testing.T) {
	src := "this is not hcl @@@@\n"
	_, err := codec.HCLCodec{}.Decode(strings.NewReader(src), codec.DecodeOptions{})
	if err == nil {
		t.Error("expected parse error for invalid HCL")
	}
}

func TestHCL_Encode_BasicAttributes(t *testing.T) {
	obj := node.ObjectNode(3)
	obj.Set("name", node.StringNode("alice"))
	obj.Set("age", node.IntNode(30))
	obj.Set("enabled", node.BoolNode(true))

	var buf bytes.Buffer
	if err := (codec.HCLCodec{}).Encode(&buf, obj, codec.EncodeOptions{}); err != nil {
		t.Fatalf("encode: %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, "name") || !strings.Contains(out, "alice") {
		t.Errorf("expected name attribute; got:\n%s", out)
	}
	if !strings.Contains(out, "age") {
		t.Errorf("expected age attribute; got:\n%s", out)
	}
}

func TestHCL_Encode_NestedObjectBecomesBlock(t *testing.T) {
	obj := node.ObjectNode(1)
	srv := node.ObjectNode(1)
	srv.Set("port", node.IntNode(8080))
	obj.Set("server", srv)

	var buf bytes.Buffer
	if err := (codec.HCLCodec{}).Encode(&buf, obj, codec.EncodeOptions{}); err != nil {
		t.Fatalf("encode: %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, "server") {
		t.Errorf("expected server block; got:\n%s", out)
	}
	if !strings.Contains(out, "port") {
		t.Errorf("expected port attribute; got:\n%s", out)
	}
}

func TestHCL_RoundTrip(t *testing.T) {
	src := "host = \"localhost\"\nport = 5432\nenabled = true\n"
	orig, err := codec.HCLCodec{}.Decode(strings.NewReader(src), codec.DecodeOptions{})
	if err != nil {
		t.Fatalf("decode: %v", err)
	}

	var buf bytes.Buffer
	if err := (codec.HCLCodec{}).Encode(&buf, orig, codec.EncodeOptions{}); err != nil {
		t.Fatalf("encode: %v", err)
	}

	roundtripped, err := codec.HCLCodec{}.Decode(strings.NewReader(buf.String()), codec.DecodeOptions{})
	if err != nil {
		t.Fatalf("re-decode: %v", err)
	}

	assertNodeEqual(t, "hcl roundtrip", orig, roundtripped)
}
