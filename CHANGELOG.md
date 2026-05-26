# Changelog

All notable changes to **dconv** are documented here.

Format follows [Keep a Changelog](https://keepachangelog.com/en/1.0.0/).
Versions follow [Semantic Versioning](https://semver.org/).

---

## [Unreleased]

### Added
- **9 format codecs**: JSON, YAML, TOML, CSV, XML (`@prefix` Badgerfish attributes),
  INI (sections → nested objects), HCL (static values + `hcl/v2`), JSONL (line-by-line),
  Dotenv (`godotenv`)
- **Format auto-detection** from file extension and content sniffing (`format.Detect`)
- **Cross-format conversion pipeline** (`internal/convert`): decode → transforms → encode → highlight
- **Interactive TUI** (`--tui`): split-screen live converter with syntax highlighting on both panes
  - **Input pane**: fully editable with live Chroma syntax highlighting and a reverse-video
    block cursor; line-number gutter; auto-scrolls to keep the cursor centred
  - **Output pane**: read-only syntax-highlighted conversion result, updates within 150 ms
  - Vi mode (`--vi`): normal/insert states with `h/j/k/l`, `w/b`, `0/$`, `gg/G`
  - Emacs mode (`--emacs`): standard Emacs textarea bindings
  - `Tab` / `Shift+Tab` cycle output / input format selectors; re-highlights both panes instantly
  - `Ctrl+Y` copy output to clipboard
  - `Ctrl+S` save output to file (prompted)
  - Debounced 150 ms live conversion
- **Format-specific flags**:
  - `--null-policy skip|empty|error` — TOML null handling (default `skip`)
  - `--flatten` — auto-flatten for CSV / INI / Dotenv output
  - `--flatten-separator` — separator for flattened keys (default `__` dotenv, `.` others)
  - `--jsonl-style array|multi-doc` — JSONL output style (default `array`)
  - `--hcl-expressions keep|error` — HCL expression handling (default `keep`)
- **Config file** (`internal/config`): auto-discovered from XDG / home paths
  - Search order: `--config` → `$XDG_CONFIG_HOME/dconv/config.yaml` → `~/.config/dconv/config.yaml` → `~/.dconv.yaml`
  - All CLI flags can be persisted; CLI always wins over config
  - `editor_mode: vi|vim|emacs|default` sets the default TUI key-binding style; overridden by `--vi` / `--emacs`
- **Batch conversion**: glob/dir targeting, `--recursive`, `--dry-run`, concurrent workers
  (one goroutine per CPU core) with atomic temp-file writes
- **Syntax highlighting** via [Chroma](https://github.com/alecthomas/chroma): auto-disabled
  for non-TTY output; `--no-color` and `--theme` flags
- **`--validate`** mode: parse input only, exit `0`/`2` without writing output
- **`--strict`** mode: fail on data loss during conversion
- **Shell completions**: `dconv --completions bash|zsh|fish`
- **`--version`** flag: prints version injected at build time via `-ldflags`
- **Makefile**: `build`, `build-all` (5 platforms), `test`, `test-short`, `lint`, `install`,
  `completions`, `clean`, `help`
- **CI**: GitHub Actions workflow (`build`, `lint`, cross-compile matrix)
- **Linting**: `.golangci.yml` with 18 enabled linters
- **Exit codes**: `0` success · `1` conversion error · `2` validation error · `3` file not found
- **XML**: `@`-prefixed keys → XML attributes; `#text` → element text content (Badgerfish);
  fully round-trippable
- **`--from` / `-f` flag**: force input format when sniffing fails
- **`--sort-keys`**: stable alphabetical key ordering in output
- **`--compact`**: minified JSON output; compact single-line YAML scalars
- **`--indent`**: configurable indentation size (default 2)
- **`--write` / `-w`**: write output to a specified file
- **`--in-place` / `-i`**: overwrite input file (with extension change if format changes)

### Fixed
- `Sniff`: `[section]` TOML/INI headers were misclassified as JSON arrays; fixed with
  `isSectionHeader()` guard that distinguishes identifier-inner vs. JSON-value-inner brackets
- `--write` flag was silently ignored when reading from stdin or an inline string argument;
  now correctly routes to the specified output file

---

## [0.1.0] — Initial Release (planned)

- First tagged release (all features listed under **Unreleased**)

---

[Unreleased]: https://github.com/PolskiGlizda/dconv/compare/v0.1.0...HEAD
[0.1.0]: https://github.com/PolskiGlizda/dconv/releases/tag/v0.1.0
