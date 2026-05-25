// Package cmd_test contains end-to-end integration tests that build the dconv
// binary and exercise it as a real subprocess.  Every test isolates HOME and
// XDG_CONFIG_HOME to a fresh temp directory so the user's personal config never
// leaks in.
package cmd_test

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// ── TestMain: build the binary once for the whole test run ────────────────────

var binaryPath string

func TestMain(m *testing.M) {
	os.Exit(buildAndRun(m))
}

func buildAndRun(m *testing.M) int {
	tmpDir, err := os.MkdirTemp("", "dconv-inttest-*")
	if err != nil {
		fmt.Fprintln(os.Stderr, "mktemp:", err)
		return 1
	}
	defer os.RemoveAll(tmpDir)

	binaryPath = filepath.Join(tmpDir, "dconv")

	// go build .. — tests run with cwd = cmd/, so ".." is the module root.
	cmd := exec.Command("go", "build", "-o", binaryPath, "..")
	if out, err := cmd.CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "build failed: %v\n%s\n", err, out)
		return 1
	}

	return m.Run()
}

// ── runCmd: execute the binary in an isolated environment ─────────────────────

// runResult bundles the outputs of a single dconv invocation.
type runResult struct {
	Stdout, Stderr string
	Code           int
}

// runCmd executes the dconv binary with args.
//
//   - stdin is piped as standard input when non-empty.
//   - extraEnv is merged on top of the isolated environment (KEY=VALUE pairs).
//
// HOME and XDG_CONFIG_HOME are always overridden to fresh temp directories so
// the caller's personal config cannot affect the test.
func runCmd(t *testing.T, stdin string, extraEnv []string, args ...string) runResult {
	t.Helper()

	isolatedHome := t.TempDir()

	// Build isolated env: strip HOME and XDG, then re-add clean versions.
	var env []string
	for _, e := range os.Environ() {
		k := strings.SplitN(e, "=", 2)[0]
		if k == "HOME" || k == "XDG_CONFIG_HOME" {
			continue
		}
		env = append(env, e)
	}
	env = append(env, "HOME="+isolatedHome, "XDG_CONFIG_HOME=")
	env = append(env, extraEnv...)

	cmd := exec.Command(binaryPath, args...)
	cmd.Env = env

	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}

	var outBuf, errBuf strings.Builder
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf

	exitCode := 0
	if err := cmd.Run(); err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			exitCode = ee.ExitCode()
		} else {
			t.Fatalf("exec: %v", err)
		}
	}

	return runResult{
		Stdout: outBuf.String(),
		Stderr: errBuf.String(),
		Code:   exitCode,
	}
}

// writeFile writes content to dir/name and returns the full path.
func writeFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatalf("write %s: %v", p, err)
	}
	return p
}

// ── Core conversion ───────────────────────────────────────────────────────────

func TestCmd_InlineJSON_to_YAML(t *testing.T) {
	r := runCmd(t, "", nil, `{"name":"alice","age":30}`, "-o", "yaml", "--no-color")
	if r.Code != 0 {
		t.Fatalf("exit %d, stderr: %s", r.Code, r.Stderr)
	}
	got := strings.TrimSpace(r.Stdout)
	if !strings.Contains(got, "name: alice") || !strings.Contains(got, "age: 30") {
		t.Errorf("unexpected output:\n%s", got)
	}
}

func TestCmd_Stdin_to_TOML(t *testing.T) {
	r := runCmd(t, `{"host":"localhost","port":5432}`, nil, "-o", "toml", "--no-color")
	if r.Code != 0 {
		t.Fatalf("exit %d, stderr: %s", r.Code, r.Stderr)
	}
	if !strings.Contains(r.Stdout, `host = 'localhost'`) {
		t.Errorf("expected TOML host key; got:\n%s", r.Stdout)
	}
	if !strings.Contains(r.Stdout, "port = 5432") {
		t.Errorf("expected TOML port key; got:\n%s", r.Stdout)
	}
}

func TestCmd_FileInput_to_YAML(t *testing.T) {
	dir := t.TempDir()
	p := writeFile(t, dir, "input.json", `{"x":1,"y":2}`)

	r := runCmd(t, "", nil, p, "-o", "yaml", "--no-color")
	if r.Code != 0 {
		t.Fatalf("exit %d, stderr: %s", r.Code, r.Stderr)
	}
	if !strings.Contains(r.Stdout, "x: 1") || !strings.Contains(r.Stdout, "y: 2") {
		t.Errorf("unexpected output:\n%s", r.Stdout)
	}
}

// ── Exit codes ────────────────────────────────────────────────────────────────

func TestCmd_MissingOutput_ExitCode1(t *testing.T) {
	r := runCmd(t, "", nil, `{"x":1}`)
	if r.Code != 1 {
		t.Errorf("expected exit 1, got %d", r.Code)
	}
	if !strings.Contains(r.Stderr, "output format required") {
		t.Errorf("expected 'output format required' in stderr; got: %s", r.Stderr)
	}
}

func TestCmd_FileNotFound_ExitCode3(t *testing.T) {
	r := runCmd(t, "", nil, "/nonexistent-path/missing.json", "-o", "yaml")
	if r.Code != 3 {
		t.Errorf("expected exit 3, got %d (stderr: %s)", r.Code, r.Stderr)
	}
}

func TestCmd_Validate_Valid_ExitCode0(t *testing.T) {
	r := runCmd(t, `{"ok":true}`, nil, "--validate", "-f", "json")
	if r.Code != 0 {
		t.Errorf("expected exit 0 for valid JSON; got %d (stderr: %s)", r.Code, r.Stderr)
	}
}

func TestCmd_Validate_Invalid_ExitCode2(t *testing.T) {
	r := runCmd(t, "not valid json", nil, "--validate", "-f", "json")
	if r.Code != 2 {
		t.Errorf("expected exit 2 for invalid JSON; got %d", r.Code)
	}
}

// ── Formatting flags ──────────────────────────────────────────────────────────

func TestCmd_SortKeys(t *testing.T) {
	r := runCmd(t, "", nil, `{"z":1,"a":2,"m":3}`, "-o", "json", "--sort-keys", "--compact", "--no-color")
	if r.Code != 0 {
		t.Fatalf("exit %d, stderr: %s", r.Code, r.Stderr)
	}
	want := `{"a":2,"m":3,"z":1}`
	if strings.TrimSpace(r.Stdout) != want {
		t.Errorf("got %q, want %q", strings.TrimSpace(r.Stdout), want)
	}
}

func TestCmd_Compact(t *testing.T) {
	r := runCmd(t, "", nil, `{"x":1}`, "-o", "json", "--compact", "--no-color")
	if r.Code != 0 {
		t.Fatalf("exit %d", r.Code)
	}
	if strings.TrimSpace(r.Stdout) != `{"x":1}` {
		t.Errorf("got %q, want {\"x\":1}", strings.TrimSpace(r.Stdout))
	}
}

func TestCmd_Indent(t *testing.T) {
	r := runCmd(t, "", nil, `{"x":1}`, "-o", "json", "--indent", "4", "--no-color")
	if r.Code != 0 {
		t.Fatalf("exit %d", r.Code)
	}
	// 4-space indent: the "x" key should be indented with 4 spaces.
	if !strings.Contains(r.Stdout, "    \"x\"") {
		t.Errorf("expected 4-space indent; got:\n%s", r.Stdout)
	}
}

// ── -w / -i output flags ──────────────────────────────────────────────────────

func TestCmd_WriteToFile(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "output.yaml")

	r := runCmd(t, "", nil, `{"x":1}`, "-o", "yaml", "-w", outPath, "--no-color")
	if r.Code != 0 {
		t.Fatalf("exit %d, stderr: %s", r.Code, r.Stderr)
	}
	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("output file not created: %v", err)
	}
	if !strings.Contains(string(data), "x: 1") {
		t.Errorf("unexpected file content:\n%s", data)
	}
}

func TestCmd_InPlace(t *testing.T) {
	dir := t.TempDir()
	src := writeFile(t, dir, "data.json", `{"key":"value"}`)

	r := runCmd(t, "", nil, src, "-o", "yaml", "--in-place", "--no-color")
	if r.Code != 0 {
		t.Fatalf("exit %d, stderr: %s", r.Code, r.Stderr)
	}
	outPath := filepath.Join(dir, "data.yaml")
	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("expected data.yaml to be created: %v", err)
	}
	if !strings.Contains(string(data), "key: value") {
		t.Errorf("unexpected content: %s", data)
	}
}

// ── Config file integration ───────────────────────────────────────────────────

func TestCmd_Config_DefaultOutput(t *testing.T) {
	dir := t.TempDir()
	cfgPath := writeFile(t, dir, "config.yaml", "default_output: toml\n")

	r := runCmd(t, "", nil, `{"x":1}`, "--config", cfgPath, "--no-color")
	if r.Code != 0 {
		t.Fatalf("exit %d, stderr: %s", r.Code, r.Stderr)
	}
	// TOML uses "=" assignments.
	if !strings.Contains(r.Stdout, "x = 1") {
		t.Errorf("expected TOML output from config default_output; got:\n%s", r.Stdout)
	}
}

func TestCmd_Config_SortKeys(t *testing.T) {
	dir := t.TempDir()
	cfgPath := writeFile(t, dir, "config.yaml", "sort_keys: true\n")

	r := runCmd(t, "", nil, `{"z":9,"a":1}`, "-o", "json", "--compact", "--config", cfgPath, "--no-color")
	if r.Code != 0 {
		t.Fatalf("exit %d", r.Code)
	}
	want := `{"a":1,"z":9}`
	if strings.TrimSpace(r.Stdout) != want {
		t.Errorf("sort_keys from config: got %q, want %q", strings.TrimSpace(r.Stdout), want)
	}
}

func TestCmd_Config_Indent(t *testing.T) {
	dir := t.TempDir()
	cfgPath := writeFile(t, dir, "config.yaml", "indent: 4\n")

	r := runCmd(t, "", nil, `{"x":1}`, "-o", "json", "--config", cfgPath, "--no-color")
	if r.Code != 0 {
		t.Fatalf("exit %d", r.Code)
	}
	if !strings.Contains(r.Stdout, "    \"x\"") {
		t.Errorf("expected 4-space indent from config; got:\n%s", r.Stdout)
	}
}

func TestCmd_Config_NullPolicy(t *testing.T) {
	dir := t.TempDir()
	cfgPath := writeFile(t, dir, "config.yaml", "null_policy: skip\n")

	// null value in JSON → TOML: with null_policy=skip the key should be absent.
	r := runCmd(t, "", nil, `{"name":"alice","middle":null}`, "-o", "toml", "--config", cfgPath, "--no-color")
	if r.Code != 0 {
		t.Fatalf("exit %d, stderr: %s", r.Code, r.Stderr)
	}
	if strings.Contains(r.Stdout, "middle") {
		t.Errorf("null key 'middle' should be skipped; got:\n%s", r.Stdout)
	}
}

// ── CLI flag overrides config ──────────────────────────────────────────────────

func TestCmd_Flag_Overrides_Config_Output(t *testing.T) {
	dir := t.TempDir()
	cfgPath := writeFile(t, dir, "config.yaml", "default_output: toml\n")

	// Explicit -o yaml must win over config's default_output: toml.
	r := runCmd(t, "", nil, `{"x":1}`, "-o", "yaml", "--config", cfgPath, "--no-color")
	if r.Code != 0 {
		t.Fatalf("exit %d", r.Code)
	}
	if strings.Contains(r.Stdout, "=") {
		t.Errorf("expected YAML (no '='), got TOML-looking output:\n%s", r.Stdout)
	}
	if !strings.Contains(r.Stdout, "x: 1") {
		t.Errorf("expected YAML 'x: 1'; got:\n%s", r.Stdout)
	}
}

func TestCmd_Flag_Overrides_Config_Indent(t *testing.T) {
	dir := t.TempDir()
	cfgPath := writeFile(t, dir, "config.yaml", "indent: 4\n")

	// --indent 2 must override config's indent: 4.
	r := runCmd(t, "", nil, `{"x":1}`, "-o", "json", "--indent", "2", "--config", cfgPath, "--no-color")
	if r.Code != 0 {
		t.Fatalf("exit %d", r.Code)
	}
	if strings.Contains(r.Stdout, "    \"x\"") { // 4-space pattern
		t.Errorf("--indent 2 should override config indent 4; got:\n%s", r.Stdout)
	}
	if !strings.Contains(r.Stdout, "  \"x\"") { // 2-space pattern
		t.Errorf("expected 2-space indent; got:\n%s", r.Stdout)
	}
}

func TestCmd_Flag_Overrides_Config_SortKeys(t *testing.T) {
	dir := t.TempDir()
	cfgPath := writeFile(t, dir, "config.yaml", "sort_keys: true\n")

	// --sort-keys is already the same value from config; but the KEY ORDER test:
	// without any flag override the keys should be sorted (from config).
	// Now test that passing --sort-keys explicitly still works.
	r := runCmd(t, "", nil, `{"z":9,"a":1}`, "-o", "json", "--compact", "--sort-keys", "--config", cfgPath, "--no-color")
	if r.Code != 0 {
		t.Fatalf("exit %d", r.Code)
	}
	if strings.TrimSpace(r.Stdout) != `{"a":1,"z":9}` {
		t.Errorf("got %q", strings.TrimSpace(r.Stdout))
	}
}

// ── XDG auto-discovery ─────────────────────────────────────────────────────────

func TestCmd_XDGConfig_Discovered(t *testing.T) {
	xdg := t.TempDir()
	cfgDir := filepath.Join(xdg, "dconv")
	if err := os.MkdirAll(cfgDir, 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, cfgDir, "config.yaml", "default_output: toml\n")

	// Pass XDG_CONFIG_HOME via extraEnv; don't pass --config.
	r := runCmd(t, "", []string{"XDG_CONFIG_HOME=" + xdg}, `{"x":1}`, "--no-color")
	if r.Code != 0 {
		t.Fatalf("exit %d, stderr: %s", r.Code, r.Stderr)
	}
	if !strings.Contains(r.Stdout, "x = 1") {
		t.Errorf("expected TOML from XDG config; got:\n%s", r.Stdout)
	}
}

// ── Missing --config path ─────────────────────────────────────────────────────

func TestCmd_Config_Missing_ExplicitPath_Error(t *testing.T) {
	r := runCmd(t, "", nil, `{"x":1}`, "-o", "yaml", "--config", "/nonexistent/dconv-config.yaml")
	if r.Code == 0 {
		t.Errorf("expected non-zero exit for missing --config file")
	}
	if !strings.Contains(r.Stderr, "file not found") {
		t.Errorf("expected 'file not found' in stderr; got: %s", r.Stderr)
	}
}

// ── Format-specific flags ─────────────────────────────────────────────────────

func TestCmd_NullPolicy_Skip(t *testing.T) {
	r := runCmd(t, "", nil,
		`{"name":"alice","middle":null,"age":30}`,
		"-f", "json", "-o", "toml", "--null-policy", "skip", "--no-color",
	)
	if r.Code != 0 {
		t.Fatalf("exit %d, stderr: %s", r.Code, r.Stderr)
	}
	if strings.Contains(r.Stdout, "middle") {
		t.Errorf("null key 'middle' should be absent with --null-policy skip; got:\n%s", r.Stdout)
	}
}

func TestCmd_Flatten_Dotenv(t *testing.T) {
	r := runCmd(t, "", nil,
		`{"DB":{"HOST":"localhost","PORT":"5432"}}`,
		"-f", "json", "-o", "dotenv", "--flatten", "--no-color",
	)
	if r.Code != 0 {
		t.Fatalf("exit %d, stderr: %s", r.Code, r.Stderr)
	}
	if !strings.Contains(r.Stdout, "DB__HOST=localhost") {
		t.Errorf("expected DB__HOST=localhost; got:\n%s", r.Stdout)
	}
	if !strings.Contains(r.Stdout, "DB__PORT=5432") {
		t.Errorf("expected DB__PORT=5432; got:\n%s", r.Stdout)
	}
}

func TestCmd_FlattenSeparator(t *testing.T) {
	r := runCmd(t, "", nil,
		`{"db":{"host":"localhost"}}`,
		"-f", "json", "-o", "dotenv", "--flatten", "--flatten-separator", ".", "--no-color",
	)
	if r.Code != 0 {
		t.Fatalf("exit %d, stderr: %s", r.Code, r.Stderr)
	}
	if !strings.Contains(r.Stdout, "db.host=localhost") {
		t.Errorf("expected db.host=localhost with custom separator; got:\n%s", r.Stdout)
	}
}

// ── Batch mode ────────────────────────────────────────────────────────────────

func TestCmd_Batch_WritesFiles(t *testing.T) {
	dir := t.TempDir()
	for i := 1; i <= 3; i++ {
		writeFile(t, dir, fmt.Sprintf("file%d.json", i), fmt.Sprintf(`{"id":%d}`, i))
	}

	args := []string{
		filepath.Join(dir, "file1.json"),
		filepath.Join(dir, "file2.json"),
		filepath.Join(dir, "file3.json"),
		"-o", "yaml", "--no-color",
	}
	r := runCmd(t, "", nil, args...)
	if r.Code != 0 {
		t.Fatalf("exit %d, stderr: %s stdout: %s", r.Code, r.Stderr, r.Stdout)
	}

	for i := 1; i <= 3; i++ {
		outPath := filepath.Join(dir, fmt.Sprintf("file%d.yaml", i))
		data, err := os.ReadFile(outPath)
		if err != nil {
			t.Errorf("file%d.yaml not created: %v", i, err)
			continue
		}
		want := fmt.Sprintf("id: %d", i)
		if !strings.Contains(string(data), want) {
			t.Errorf("file%d.yaml: expected %q; got:\n%s", i, want, data)
		}
	}
}

func TestCmd_Batch_DryRun_PrintsNoWrite(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "a.json", `{"a":1}`)
	writeFile(t, dir, "b.json", `{"b":2}`)

	r := runCmd(t, "", nil,
		filepath.Join(dir, "a.json"),
		filepath.Join(dir, "b.json"),
		"-o", "yaml", "--dry-run",
	)
	if r.Code != 0 {
		t.Fatalf("exit %d", r.Code)
	}
	if !strings.Contains(r.Stdout, "would convert:") {
		t.Errorf("expected 'would convert:' in stdout; got:\n%s", r.Stdout)
	}
	// No output files should have been created.
	for _, name := range []string{"a.yaml", "b.yaml"} {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Errorf("dry-run should not create %s", name)
		}
	}
}

func TestCmd_Batch_Recursive(t *testing.T) {
	dir := t.TempDir()
	subDir := filepath.Join(dir, "sub")
	if err := os.MkdirAll(subDir, 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, dir, "top.json", `{"level":"top"}`)
	writeFile(t, subDir, "deep.json", `{"level":"deep"}`)

	// Without --recursive: only the top-level file is converted.
	r := runCmd(t, "", nil, dir, "-o", "yaml", "--no-color")
	if r.Code != 0 {
		t.Fatalf("exit %d, stderr: %s", r.Code, r.Stderr)
	}
	if _, err := os.Stat(filepath.Join(dir, "top.yaml")); err != nil {
		t.Errorf("top.yaml should have been created: %v", err)
	}
	if _, err := os.Stat(filepath.Join(subDir, "deep.yaml")); !os.IsNotExist(err) {
		t.Error("deep.yaml should NOT be created without --recursive")
	}

	// With --recursive: both files are converted.
	r = runCmd(t, "", nil, dir, "-o", "yaml", "--recursive", "--no-color")
	if r.Code != 0 {
		t.Fatalf("recursive: exit %d", r.Code)
	}
	if _, err := os.Stat(filepath.Join(subDir, "deep.yaml")); err != nil {
		t.Errorf("deep.yaml should be created with --recursive: %v", err)
	}
}

// ── Misc ──────────────────────────────────────────────────────────────────────

func TestCmd_Version(t *testing.T) {
	r := runCmd(t, "", nil, "--version")
	if r.Code != 0 {
		t.Fatalf("exit %d", r.Code)
	}
	if !strings.Contains(r.Stdout, "dconv") {
		t.Errorf("expected 'dconv' in version output; got: %s", r.Stdout)
	}
}

func TestCmd_Completions_Zsh(t *testing.T) {
	r := runCmd(t, "", nil, "--completions", "zsh")
	if r.Code != 0 {
		t.Fatalf("exit %d, stderr: %s", r.Code, r.Stderr)
	}
	if len(r.Stdout) == 0 {
		t.Error("expected non-empty completion script")
	}
}

func TestCmd_Theme_FlagAccepted(t *testing.T) {
	// Just verify the flag is accepted and the conversion still succeeds.
	r := runCmd(t, "", nil, `{"x":1}`, "-o", "yaml", "--theme", "dracula", "--no-color")
	if r.Code != 0 {
		t.Fatalf("--theme dracula: exit %d, stderr: %s", r.Code, r.Stderr)
	}
	if !strings.Contains(r.Stdout, "x: 1") {
		t.Errorf("expected YAML output; got:\n%s", r.Stdout)
	}
}

func TestCmd_XMLAttributes_RoundTrip(t *testing.T) {
	xmlIn := `<server id="1"><host>localhost</host></server>`
	r := runCmd(t, xmlIn, nil, "-f", "xml", "-o", "json", "--no-color", "--compact")
	if r.Code != 0 {
		t.Fatalf("exit %d, stderr: %s", r.Code, r.Stderr)
	}
	// Attribute becomes @id key.
	if !strings.Contains(r.Stdout, `"@id"`) {
		t.Errorf("expected @id attribute in JSON output; got:\n%s", r.Stdout)
	}
}
