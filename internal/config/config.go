// Package config loads the dconv configuration file and exposes its values
// as a structured Config.
//
// Search order (first file found wins):
//
//  1. Explicit path passed to Load (set via --config flag)
//  2. $XDG_CONFIG_HOME/dconv/config.yaml
//  3. ~/.config/dconv/config.yaml
//  4. ~/.dconv.yaml
//
// A missing config file is not an error; only parse errors are.
package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// Config holds the persistent defaults read from a config file.
// Every field is optional; a zero/empty value means "fall back to the
// built-in application default".
type Config struct {
	// DefaultOutput is applied when -o / --output is not given on the CLI.
	DefaultOutput string `yaml:"default_output"`

	// Indent overrides the default indentation size (2).  0 means "unset".
	Indent int `yaml:"indent"`

	// Booleans: true overrides the built-in false default when the
	// corresponding CLI flag was not explicitly passed.
	SortKeys bool `yaml:"sort_keys"`
	NoColor  bool `yaml:"no_color"`

	// Format-specific policy strings (values mirror the CLI flags).
	NullPolicy     string `yaml:"null_policy"`      // skip | empty | error
	JSONLStyle     string `yaml:"jsonl_style"`      // array | multi-doc
	HCLExpressions string `yaml:"hcl_expressions"`  // keep | error

	// FlattenSeparator overrides the per-format default separator
	// when --flatten is used.
	FlattenSeparator string `yaml:"flatten_separator"`

	// Theme is the Chroma syntax-highlighting theme name.
	Theme string `yaml:"theme"`

	// EditorMode sets the default TUI key-binding style.
	// Accepted values: "vi", "emacs", "default" (or "").
	// Overridden by --vi / --emacs on the command line.
	EditorMode string `yaml:"editor_mode"`
}

// Load reads the first config file that exists in the search path.
// If explicit is non-empty it is used directly (the --config flag value);
// otherwise the XDG / home locations are searched in order.
//
// Returns a zero-value Config (no error) when no file is found.
func Load(explicit string) (Config, error) {
	var cfg Config

	for _, p := range searchPaths(explicit) {
		data, err := os.ReadFile(p)
		if errors.Is(err, os.ErrNotExist) {
			if explicit != "" {
				// Explicit --config path must exist; it's almost certainly a typo if not.
				return cfg, fmt.Errorf("config: %s: file not found", p)
			}
			continue
		}
		if err != nil {
			return cfg, fmt.Errorf("config: read %s: %w", p, err)
		}
		if err := yaml.Unmarshal(data, &cfg); err != nil {
			return cfg, fmt.Errorf("config: parse %s: %w", p, err)
		}
		return cfg, nil
	}
	return cfg, nil
}

// searchPaths returns the ordered list of candidate config file paths.
func searchPaths(explicit string) []string {
	if explicit != "" {
		return []string{explicit}
	}

	var paths []string

	// $XDG_CONFIG_HOME/dconv/config.yaml
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
		paths = append(paths, filepath.Join(xdg, "dconv", "config.yaml"))
	}

	// ~/.config/dconv/config.yaml  and  ~/.dconv.yaml
	if home, err := os.UserHomeDir(); err == nil {
		paths = append(paths,
			filepath.Join(home, ".config", "dconv", "config.yaml"),
			filepath.Join(home, ".dconv.yaml"),
		)
	}

	return paths
}
