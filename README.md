# dconv — Universal Data Format Converter

Convert between **JSON, YAML, TOML, CSV, XML, INI, HCL, JSONL, and Dotenv** from
the command line. Pipe-friendly, scriptable, and ships an interactive split-screen
TUI where both the input and output panes are syntax-highlighted as you type.

![dconv demo](demo.gif)

## Installation

```bash
# From source (requires Go 1.21+)
git clone https://github.com/PolskiGlizda/dconv
cd dconv
make install          # installs to $GOPATH/bin

# Or directly
go install github.com/PolskiGlizda/dconv@latest
```

---

## Quick start

```bash
# File conversion
dconv input.json -o yaml
dconv config.yaml -o toml

# Pipe
cat data.json | dconv -o toml
echo '{"key":"value"}' | dconv -o yaml

# Inline string
dconv '{"x":1}' -o yaml

# Write to file instead of stdout
dconv data.json -o yaml -w data.yaml

# Replace input file in-place (extension is updated)
dconv config.json -o toml -i

# Validate only — exit 0 on valid, 2 on error
dconv --validate data.json

# Interactive TUI
dconv --tui
dconv --tui --vi      # vi key-bindings
dconv --tui --emacs   # emacs key-bindings
```

---

## Supported formats

| Format | Extensions          | Notes                                                              |
| ------ | ------------------- | ------------------------------------------------------------------ |
| JSON   | `.json`             | Key order preserved, `json.Number` for int/float                   |
| YAML   | `.yaml`, `.yml`     | Key order preserved via `yaml.Node`                                |
| TOML   | `.toml`             | Null policy configurable (see `--null-policy`)                     |
| CSV    | `.csv`              | Requires `--flatten` for nested input                              |
| XML    | `.xml`              | Attributes as `@key`, text body as `#text`                         |
| INI    | `.ini`, `.cfg`      | Sections become nested objects; requires `--flatten` for depth > 2 |
| HCL    | `.hcl`              | Static values only; expression handling configurable               |
| JSONL  | `.jsonl`, `.ndjson` | Each line is one JSON object; decoded as array                     |
| Dotenv | `.env`              | Flat `KEY=VALUE`; requires `--flatten` for nested input            |

---

## Examples

### XML with attributes

```bash
echo '<server id="1" enabled="true"><host>localhost</host></server>' | dconv -f xml -o json
```

```json
{
  "server": {
    "@id": "1",
    "@enabled": "true",
    "host": "localhost"
  }
}
```

`@`-prefixed keys round-trip back to XML attributes.

### JSONL

```bash
# Each line is one JSON document; the whole file decodes as an array
dconv data.jsonl -o yaml

# Multi-doc YAML output (--- separator)
dconv data.jsonl -o yaml --jsonl-style multi-doc
```

### HCL

```bash
# Expressions are preserved as literal strings (default)
dconv config.hcl -o json --hcl-expressions keep

# Fail if the file contains expressions
dconv config.hcl -o json --hcl-expressions error
```

### Flatten nested structures

```bash
# Nested JSON → flat Dotenv
dconv '{"db":{"host":"localhost","port":5432}}' -o dotenv --flatten
# DB__HOST=localhost
# DB__PORT=5432

# Custom separator
dconv nested.json -o dotenv --flatten --flatten-separator=.
# DB.HOST=localhost
```

### Batch conversion

```bash
# Convert all JSON files in a directory to YAML
dconv *.json -o yaml

# Recurse into subdirectories
dconv ./configs -o toml --recursive

# Dry run: show what would be converted without writing
dconv . -o yaml --recursive --dry-run
```

### Formatting options

```bash
dconv input.json -o json --compact           # minify
dconv input.json -o json --sort-keys         # sort keys alphabetically
dconv input.json -o json --indent 4          # 4-space indent
dconv input.json -o yaml --no-color          # disable syntax highlighting
```

---

## All flags

```
Core:
  -f, --from <fmt>          Input format override (json|yaml|toml|csv|xml|ini|hcl|jsonl|dotenv)
  -o, --output <fmt>        Output format (required unless --validate or --tui)
  -w, --write <file>        Write output to file instead of stdout
  -i, --in-place            Replace input file (extension is updated to output format)
      --validate            Validate input only; exit 0 on valid, 2 on invalid
      --strict              Fail on any data loss (duplicate keys, nulls in TOML, etc.)

Formatting:
      --indent <n>          Indentation size (default 2)
      --compact             Minify output (no whitespace)
      --sort-keys           Sort object keys alphabetically
      --no-color            Disable syntax highlighting
      --theme <name>        Chroma syntax-highlighting theme (default monokai)

Format-specific:
      --null-policy         TOML null handling: skip|empty|error  (default skip)
      --flatten             Flatten nested structures for CSV / INI / Dotenv output
      --flatten-separator   Separator for flattened keys (default __ for dotenv, . for others)
      --jsonl-style         JSONL output: array|multi-doc  (default array)
      --hcl-expressions     HCL expression handling: keep|error  (default keep)

Batch:
      --recursive           Walk subdirectories
      --dry-run             Print what would be converted without writing files

TUI:
      --tui                 Launch interactive split-screen TUI (both panes syntax-highlighted)
      --vi                  Vi key-bindings (TUI)
      --emacs               Emacs key-bindings (TUI)

Other:
      --completions         Print shell completion script: bash|zsh|fish
      --config <path>       Path to config file
      --version             Print version
```

---

## TUI keyboard reference

The left pane is a syntax-highlighted editor (Chroma, same theme as CLI output).
The right pane shows the converted result, also highlighted, updating within 150 ms.
Switching the input or output format with `Tab` / `Shift+Tab` re-highlights both panes instantly.

| Key             | Action                   |
| --------------- | ------------------------ |
| `Tab`           | Cycle output format      |
| `Shift+Tab`     | Cycle input format       |
| `PgUp` / `PgDn` | Scroll output pane       |
| `Ctrl+Y`        | Copy output to clipboard |
| `Ctrl+S`        | Save output to file      |
| `Ctrl+C`        | Quit                     |

**Vi mode** (`--vi`):

| Key                         | Action                |
| --------------------------- | --------------------- |
| `i` / `a` / `A` / `o` / `O` | Enter insert mode     |
| `Esc`                       | Return to normal mode |
| `h` / `l`                   | Left / right          |
| `j` / `k`                   | Down / up             |
| `w` / `b`                   | Word forward / back   |
| `0` / `$`                   | Line start / end      |
| `gg` / `G`                  | Document start / end  |
| `x`                         | Delete character      |
| `q`                         | Quit                  |

---

## Config file

`dconv` looks for a config file in this order:

1. `--config <path>` (explicit)
2. `$XDG_CONFIG_HOME/dconv/config.yaml`
3. `~/.config/dconv/config.yaml`
4. `~/.dconv.yaml`

Example `~/.config/dconv/config.yaml`:

```yaml
default_output: yaml # applied when -o is not given
indent: 2
sort_keys: false
no_color: false
null_policy: skip # skip | empty | error
jsonl_style: array # array | multi-doc
hcl_expressions: keep # keep | error
flatten_separator: "__" # default separator for --flatten
theme: monokai # chroma syntax-highlighting theme
editor_mode: default # default | vi | vim | emacs  (TUI key-bindings)
```

Command-line flags always take precedence over config file values.

---

## Exit codes

| Code | Meaning                              |
| ---- | ------------------------------------ |
| 0    | Success                              |
| 1    | Conversion error                     |
| 2    | Validation error (`--validate` mode) |
| 3    | File not found                       |

---

## Shell completions

```bash
# Bash
source <(dconv --completions bash)

# Zsh
dconv --completions zsh > "${fpath[1]}/_dconv"

# Fish
dconv --completions fish > ~/.config/fish/completions/dconv.fish
```

Or use the Makefile:

```bash
make completions    # writes to ./completions/
```

---

## License

[MIT](LICENSE) © 2026 Filip Gliszczyński
