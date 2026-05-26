package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// ── helpers ──────────────────────────────────────────────────────────────────

// writeFile writes content to dir/name and returns the full path.
func writeFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatalf("write %s: %v", p, err)
	}
	return p
}

// fullConfigYAML exercises every field of Config.
const fullConfigYAML = `
default_output: toml
indent: 4
sort_keys: true
no_color: true
null_policy: error
jsonl_style: multi-doc
hcl_expressions: error
flatten_separator: "."
theme: dracula
editor_mode: vi
`

// ── searchPaths ───────────────────────────────────────────────────────────────

func TestSearchPaths_Explicit(t *testing.T) {
	paths := searchPaths("foo.yaml")
	if len(paths) != 1 || paths[0] != "foo.yaml" {
		t.Errorf("got %v, want [foo.yaml]", paths)
	}
}

func TestSearchPaths_ExplicitEmpty_IncludesHomeAndXDG(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "/tmp/xdg")
	paths := searchPaths("")
	if len(paths) < 2 {
		t.Fatalf("expected at least 2 search paths, got %v", paths)
	}
}

func TestSearchPaths_XDGFirst(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "/tmp/myxdg")
	paths := searchPaths("")
	if len(paths) == 0 || paths[0] != "/tmp/myxdg/dconv/config.yaml" {
		t.Errorf("XDG path should be first; got %v", paths)
	}
}

func TestSearchPaths_NoXDG_IncludesHomeConfig(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "")
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("cannot determine HOME:", err)
	}
	paths := searchPaths("")
	want0 := filepath.Join(home, ".config", "dconv", "config.yaml")
	want1 := filepath.Join(home, ".dconv.yaml")
	if len(paths) < 2 || paths[0] != want0 || paths[1] != want1 {
		t.Errorf("got %v\nwant [%s, %s]", paths, want0, want1)
	}
}

// ── Load: explicit path ───────────────────────────────────────────────────────

func TestLoad_ExplicitPath_AllFields(t *testing.T) {
	dir := t.TempDir()
	p := writeFile(t, dir, "config.yaml", fullConfigYAML)

	cfg, err := Load(p)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	checks := []struct {
		name string
		got  any
		want any
	}{
		{"DefaultOutput", cfg.DefaultOutput, "toml"},
		{"Indent", cfg.Indent, 4},
		{"SortKeys", cfg.SortKeys, true},
		{"NoColor", cfg.NoColor, true},
		{"NullPolicy", cfg.NullPolicy, "error"},
		{"JSONLStyle", cfg.JSONLStyle, "multi-doc"},
		{"HCLExpressions", cfg.HCLExpressions, "error"},
		{"FlattenSeparator", cfg.FlattenSeparator, "."},
		{"Theme", cfg.Theme, "dracula"},
		{"EditorMode", cfg.EditorMode, "vi"},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, c.got, c.want)
		}
	}
}

func TestLoad_ExplicitPath_PartialFields(t *testing.T) {
	dir := t.TempDir()
	p := writeFile(t, dir, "config.yaml", "indent: 6\ntheme: monokai\n")

	cfg, err := Load(p)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Indent != 6 {
		t.Errorf("Indent: got %d, want 6", cfg.Indent)
	}
	if cfg.Theme != "monokai" {
		t.Errorf("Theme: got %q, want monokai", cfg.Theme)
	}
	// Unprovided fields must be zero / empty.
	if cfg.DefaultOutput != "" {
		t.Errorf("DefaultOutput: expected empty, got %q", cfg.DefaultOutput)
	}
	if cfg.SortKeys {
		t.Error("SortKeys: expected false")
	}
}

func TestLoad_ExplicitPath_Missing_ReturnsError(t *testing.T) {
	_, err := Load("/nonexistent-dir-dconv-test/config.yaml")
	if err == nil {
		t.Fatal("expected error for explicit missing path, got nil")
	}
	if !strings.Contains(err.Error(), "file not found") {
		t.Errorf("error should mention 'file not found'; got: %v", err)
	}
}

func TestLoad_ExplicitPath_ParseError(t *testing.T) {
	dir := t.TempDir()
	// Deliberately malformed YAML.
	p := writeFile(t, dir, "config.yaml", "key: {unclosed\n")

	_, err := Load(p)
	if err == nil {
		t.Fatal("expected parse error, got nil")
	}
	if !strings.Contains(err.Error(), "config: parse") {
		t.Errorf("error should contain 'config: parse'; got: %v", err)
	}
}

func TestLoad_ExplicitPath_EmptyFile_ReturnsZero(t *testing.T) {
	dir := t.TempDir()
	p := writeFile(t, dir, "config.yaml", "")

	cfg, err := Load(p)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg != (Config{}) {
		t.Errorf("expected zero Config from empty file, got %+v", cfg)
	}
}

// ── Load: auto-discovery ──────────────────────────────────────────────────────

func TestLoad_NoFiles_ReturnsZeroConfig(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", "")

	cfg, err := Load("")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg != (Config{}) {
		t.Errorf("expected zero Config when no files exist, got %+v", cfg)
	}
}

func TestLoad_XDG_Discovered(t *testing.T) {
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)
	t.Setenv("HOME", t.TempDir()) // ensure home config doesn't interfere

	cfgDir := filepath.Join(xdg, "dconv")
	if err := os.MkdirAll(cfgDir, 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, cfgDir, "config.yaml", "indent: 7\n")

	cfg, err := Load("")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Indent != 7 {
		t.Errorf("expected indent 7 from XDG config, got %d", cfg.Indent)
	}
}

func TestLoad_DotDconvYaml_Discovered(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "") // disable XDG so home fallback is reached

	writeFile(t, home, ".dconv.yaml", "theme: palenight\n")

	cfg, err := Load("")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Theme != "palenight" {
		t.Errorf("expected theme 'palenight' from ~/.dconv.yaml, got %q", cfg.Theme)
	}
}

func TestLoad_XDG_Priority_Over_HomeConfig(t *testing.T) {
	xdg := t.TempDir()
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)
	t.Setenv("HOME", home)

	// XDG config: indent 8; home ~/.config config: indent 9.
	xdgDir := filepath.Join(xdg, "dconv")
	if err := os.MkdirAll(xdgDir, 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, xdgDir, "config.yaml", "indent: 8\n")

	homeDir := filepath.Join(home, ".config", "dconv")
	if err := os.MkdirAll(homeDir, 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, homeDir, "config.yaml", "indent: 9\n")

	cfg, err := Load("")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Indent != 8 {
		t.Errorf("XDG should win: expected indent 8, got %d", cfg.Indent)
	}
}

func TestLoad_FirstFileWins_XDGBeforeDotDconv(t *testing.T) {
	xdg := t.TempDir()
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)
	t.Setenv("HOME", home)

	xdgDir := filepath.Join(xdg, "dconv")
	if err := os.MkdirAll(xdgDir, 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, xdgDir, "config.yaml", "theme: xdg-theme\n")
	writeFile(t, home, ".dconv.yaml", "theme: home-theme\n")

	cfg, err := Load("")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Theme != "xdg-theme" {
		t.Errorf("first file (XDG) should win; got theme %q", cfg.Theme)
	}
}

// ── EditorMode ────────────────────────────────────────────────────────────────

func TestLoad_EditorMode_Vi(t *testing.T) {
	dir := t.TempDir()
	p := writeFile(t, dir, "config.yaml", "editor_mode: vi\n")

	cfg, err := Load(p)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.EditorMode != "vi" {
		t.Errorf("EditorMode: got %q, want \"vi\"", cfg.EditorMode)
	}
}

func TestLoad_EditorMode_Vim_Alias(t *testing.T) {
	dir := t.TempDir()
	p := writeFile(t, dir, "config.yaml", "editor_mode: vim\n")

	cfg, err := Load(p)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.EditorMode != "vim" {
		t.Errorf("EditorMode: got %q, want \"vim\"", cfg.EditorMode)
	}
}

func TestLoad_EditorMode_Emacs(t *testing.T) {
	dir := t.TempDir()
	p := writeFile(t, dir, "config.yaml", "editor_mode: emacs\n")

	cfg, err := Load(p)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.EditorMode != "emacs" {
		t.Errorf("EditorMode: got %q, want \"emacs\"", cfg.EditorMode)
	}
}

func TestLoad_EditorMode_Empty_IsZero(t *testing.T) {
	dir := t.TempDir()
	p := writeFile(t, dir, "config.yaml", "theme: monokai\n") // no editor_mode key

	cfg, err := Load(p)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.EditorMode != "" {
		t.Errorf("EditorMode: expected empty when not set, got %q", cfg.EditorMode)
	}
}
