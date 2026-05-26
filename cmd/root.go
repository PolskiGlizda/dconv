// Package cmd defines the dconv CLI.
package cmd

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/PolskiGlizda/dconv/internal/codec"
	"github.com/PolskiGlizda/dconv/internal/config"
	"github.com/PolskiGlizda/dconv/internal/convert"
	"github.com/PolskiGlizda/dconv/internal/format"
	"github.com/PolskiGlizda/dconv/internal/tui"
	"github.com/spf13/cobra"
	"golang.org/x/sync/errgroup"
)

// Version is set at build time via -ldflags.
var Version = "dev"

// Exit codes as per spec.
const (
	exitSuccess         = 0
	exitConversionError = 1
	exitValidationError = 2
	exitFileNotFound    = 3
)

var rootCmd = &cobra.Command{
	Use:   "dconv [input] -o <format> [flags]",
	Short: "Universal data format converter (JSON, YAML, TOML, CSV, XML, INI, HCL, JSONL, Dotenv)",
	Long: `dconv converts data between JSON, YAML, TOML, CSV, XML, INI, HCL, JSONL, and Dotenv.

Input can be a file path, piped stdin, or an inline string:
  dconv input.json -o yaml
  cat file.json | dconv -o toml
  dconv '{"key":"value"}' -o yaml

Use --tui for an interactive split-screen converter.`,
	Version: Version,
	RunE:    run,
}

// flags
var (
	flagInput          string
	flagOutput         string
	flagWrite          string
	flagInPlace        bool
	flagIndent         int
	flagCompact        bool
	flagSortKeys       bool
	flagNoColor        bool
	flagTheme          string
	flagValidate       bool
	flagStrict         bool
	flagNullPolicy     string
	flagFlatten        bool
	flagFlatSep        string
	flagJSONLStyle     string
	flagHCLExpressions string
	flagRecursive      bool
	flagDryRun         bool
	flagTUI            bool
	flagVi             bool
	flagEmacs          bool
	flagCompletions    string
	flagConfig         string
)

func init() {
	f := rootCmd.Flags()

	f.StringVarP(&flagInput, "from", "f", "", "Input format override (json|yaml|toml|csv|xml|ini|hcl|jsonl|dotenv)")
	f.StringVarP(&flagOutput, "output", "o", "", "Output format (json|yaml|toml|csv|xml|ini|hcl|jsonl|dotenv)")
	f.StringVarP(&flagWrite, "write", "w", "", "Write output to file")
	f.BoolVarP(&flagInPlace, "in-place", "i", false, "Replace input file (changes extension)")
	f.IntVar(&flagIndent, "indent", 2, "Indentation size")
	f.BoolVar(&flagCompact, "compact", false, "Minify output (no whitespace)")
	f.BoolVar(&flagSortKeys, "sort-keys", false, "Sort object keys alphabetically")
	f.BoolVar(&flagNoColor, "no-color", false, "Disable syntax highlighting")
	f.StringVar(&flagTheme, "theme", "monokai", "Syntax highlighting theme (chroma theme name)")
	f.BoolVar(&flagValidate, "validate", false, "Validate input only (no conversion), exit 0/1")
	f.BoolVar(&flagStrict, "strict", false, "Fail on any data loss (duplicate keys, nulls in TOML, etc.)")
	f.StringVar(&flagNullPolicy, "null-policy", "skip", "TOML null handling: skip|empty|error")
	f.BoolVar(&flagFlatten, "flatten", false, "Auto-flatten nested structures for CSV/INI/Dotenv output")
	f.StringVar(&flagFlatSep, "flatten-separator", "", "Separator for flattened keys (default: __ for dotenv, . for others)")
	f.StringVar(&flagJSONLStyle, "jsonl-style", "array", "JSONL output representation: array|multi-doc")
	f.StringVar(&flagHCLExpressions, "hcl-expressions", "keep", "HCL expression handling: keep|error")
	f.BoolVar(&flagRecursive, "recursive", false, "Walk subdirectories (batch mode)")
	f.BoolVar(&flagDryRun, "dry-run", false, "Show what would be converted without writing files")
	f.BoolVar(&flagTUI, "tui", false, "Launch interactive split-screen TUI mode")
	f.BoolVar(&flagVi, "vi", false, "Vi editor mode (TUI)")
	f.BoolVar(&flagEmacs, "emacs", false, "Emacs editor mode (TUI)")
	f.StringVar(&flagCompletions, "completions", "", "Print shell completion script: bash|zsh|fish")
	f.StringVar(&flagConfig, "config", "", "Path to config file")
}

// fileNotFoundError is returned when a file path argument cannot be found.
type fileNotFoundError struct{ path string }

func (e *fileNotFoundError) Error() string { return "file not found: " + e.path }

// Execute is the entry point called from main.
func Execute() {
	if err := rootCmd.Execute(); err != nil {
		os.Exit(exitConversionError)
	}
}

func run(cmd *cobra.Command, args []string) error {
	// Load config file and apply defaults for flags not set on the CLI.
	cfg, err := config.Load(flagConfig)
	if err != nil {
		fmt.Fprintln(os.Stderr, "dconv: "+err.Error())
		os.Exit(exitConversionError)
	}
	applyConfig(cmd, cfg)

	// Shell completions.
	if flagCompletions != "" {
		return printCompletions(cmd, flagCompletions)
	}

	// TUI mode.
	if flagTUI {
		return runTUI()
	}

	// Build conversion options.
	opts, err := buildOptions()
	if err != nil {
		fmt.Fprintln(os.Stderr, "dconv: "+err.Error())
		os.Exit(exitConversionError)
	}

	// Determine input source and collect file list for batch mode.
	inputs, inlineInput, err := resolveInputs(args)
	if err != nil {
		var fnf *fileNotFoundError
		if errors.As(err, &fnf) {
			fmt.Fprintln(os.Stderr, "dconv: "+err.Error())
			os.Exit(exitFileNotFound)
		}
		fmt.Fprintln(os.Stderr, "dconv: "+err.Error())
		os.Exit(exitConversionError)
	}

	// Single inline/stdin conversion.
	if inlineInput != "" {
		out := io.Writer(os.Stdout)
		if flagWrite != "" {
			f, err := os.Create(flagWrite)
			if err != nil {
				fmt.Fprintln(os.Stderr, "dconv: "+err.Error())
				os.Exit(exitConversionError)
			}
			defer f.Close()
			out = f
			opts.Color = false
		}
		return runSingle(strings.NewReader(inlineInput), out, opts, "")
	}

	// Single file or batch.
	if len(inputs) == 1 && !isDirectory(inputs[0]) {
		return runFileConversion(inputs[0], opts)
	}

	// Batch mode.
	return runBatch(inputs, opts)
}

// resolveInputs determines the list of input files/dirs and inline content.
func resolveInputs(args []string) (files []string, inline string, err error) {
	// Check for piped stdin.
	stdinStat, _ := os.Stdin.Stat()
	stdinHasData := (stdinStat.Mode() & os.ModeCharDevice) == 0

	if stdinHasData {
		// Read from stdin — input format will be detected from content.
		data, err := io.ReadAll(os.Stdin)
		if err != nil {
			return nil, "", fmt.Errorf("read stdin: %w", err)
		}
		return nil, string(data), nil
	}

	if len(args) == 0 {
		return nil, "", fmt.Errorf("no input provided (pass a file, pipe stdin, or provide an inline string)")
	}

	// Try each argument as a file/glob pattern first, then inline.
	for _, arg := range args {
		// Try glob expansion.
		matches, err := filepath.Glob(arg)
		if err != nil {
			return nil, "", err
		}
		if len(matches) > 0 {
			files = append(files, matches...)
			continue
		}
		// Check if it's an existing file or directory.
		if info, err := os.Stat(arg); err == nil {
			if info.IsDir() || format.FromPath(arg) != format.FormatUnknown {
				files = append(files, arg)
				continue
			}
			// Exists but unknown extension — could be inline or a file.
			files = append(files, arg)
			continue
		}
		// Path doesn't exist. If it has a known extension it must be a missing file.
		if format.FromPath(arg) != format.FormatUnknown {
			return nil, "", &fileNotFoundError{path: arg}
		}
		// Treat as inline string (only valid for single arg).
		if len(args) == 1 {
			return nil, arg, nil
		}
		return nil, "", fmt.Errorf("file not found: %s", arg)
	}

	return files, "", nil
}

func runSingle(r io.Reader, w io.Writer, opts convert.Options, inputPath string) error {
	// Auto-detect input format from content if not specified.
	if opts.InputFormat == format.FormatUnknown {
		if inputPath != "" {
			opts.InputFormat = format.FromPath(inputPath)
		}
		if opts.InputFormat == format.FormatUnknown {
			// Sniff from content (requires buffering).
			data, err := io.ReadAll(r)
			if err != nil {
				return convertErr(exitConversionError, fmt.Errorf("read: %w", err))
			}
			opts.InputFormat = format.Sniff(data)
			if opts.InputFormat == format.FormatUnknown {
				return convertErr(exitConversionError, fmt.Errorf("cannot detect input format; specify with -o or name the file with a known extension"))
			}
			r = strings.NewReader(string(data))
		}
	}

	conv := convert.New()
	err := conv.Convert(r, w, opts)
	if err == nil {
		return nil
	}

	// Map error to exit code.
	var ce *convert.ConvertError
	if errors.As(err, &ce) {
		if opts.Validate {
			fmt.Fprintln(os.Stderr, "dconv: "+err.Error())
			os.Exit(exitValidationError)
		}
		fmt.Fprintln(os.Stderr, "dconv: "+err.Error())
		os.Exit(exitConversionError)
	}
	return err
}

func runFileConversion(path string, opts convert.Options) error {
	// Detect input format from file extension.
	if opts.InputFormat == format.FormatUnknown {
		opts.InputFormat = format.FromPath(path)
	}

	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			fmt.Fprintln(os.Stderr, "dconv: file not found: "+path)
			os.Exit(exitFileNotFound)
		}
		fmt.Fprintln(os.Stderr, "dconv: "+err.Error())
		os.Exit(exitConversionError)
	}
	defer f.Close()

	// Determine output destination.
	var out io.Writer
	var outPath string

	switch {
	case flagInPlace:
		outPath = format.ReplaceExtension(path, opts.OutputFormat)
		tmp, err := os.CreateTemp(filepath.Dir(path), ".dconv-*")
		if err != nil {
			return fmt.Errorf("create temp file: %w", err)
		}
		defer func() {
			tmp.Close()
			if outPath != "" {
				os.Rename(tmp.Name(), outPath)
			}
		}()
		out = tmp

	case flagWrite != "":
		outPath = flagWrite
		outFile, err := os.Create(outPath)
		if err != nil {
			return fmt.Errorf("create output file %s: %w", outPath, err)
		}
		defer outFile.Close()
		out = outFile

	default:
		out = os.Stdout
	}

	// Disable color when writing to a file.
	if out != os.Stdout {
		opts.Color = false
	}

	return runSingle(f, out, opts, path)
}

func runBatch(inputs []string, opts convert.Options) error {
	// Collect all files (expand directories).
	var files []string
	for _, input := range inputs {
		if isDirectory(input) {
			walked, err := walkDir(input, flagRecursive)
			if err != nil {
				return err
			}
			files = append(files, walked...)
		} else {
			files = append(files, input)
		}
	}

	// Filter to files with supported extensions.
	var supported []string
	for _, f := range files {
		if format.FromPath(f) != format.FormatUnknown {
			supported = append(supported, f)
		}
	}

	if len(supported) == 0 {
		fmt.Fprintln(os.Stderr, "dconv: no supported files found")
		return nil
	}

	// Dry run: just print, no I/O.
	if flagDryRun {
		for _, path := range supported {
			outPath := format.ReplaceExtension(path, opts.OutputFormat)
			fmt.Printf("would convert: %s → %s\n", path, outPath)
		}
		return nil
	}

	// Concurrent conversion: one goroutine per file, capped at NumCPU workers.
	// Batch mode always writes to the computed output path (never stdout).
	var (
		mu  sync.Mutex
		eg  errgroup.Group
		sem = make(chan struct{}, runtime.NumCPU())
	)

	for _, path := range supported {
		path := path // capture loop variable
		outPath := format.ReplaceExtension(path, opts.OutputFormat)
		eg.Go(func() error {
			sem <- struct{}{}        // acquire slot
			defer func() { <-sem }() // release slot

			mu.Lock()
			fmt.Printf("converting: %s → %s\n", path, outPath)
			mu.Unlock()

			batchOpts := opts
			batchOpts.Color = false
			if err := runFileTo(path, outPath, batchOpts); err != nil {
				mu.Lock()
				fmt.Fprintf(os.Stderr, "dconv: %s: %s\n", path, err)
				mu.Unlock()
			}
			return nil
		})
	}
	return eg.Wait()
}

// runFileTo converts inputPath and writes the result directly to outputPath.
// Used by batch mode so each file lands in its own output file without relying
// on the global --in-place / --write flags.
func runFileTo(inputPath, outputPath string, opts convert.Options) error {
	if opts.InputFormat == format.FormatUnknown {
		opts.InputFormat = format.FromPath(inputPath)
	}

	in, err := os.Open(inputPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &fileNotFoundError{path: inputPath}
		}
		return err
	}
	defer in.Close()

	// Write atomically via a temp file; rename on success.
	tmp, err := os.CreateTemp(filepath.Dir(outputPath), ".dconv-*")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	tmpName := tmp.Name()

	if err := runSingle(in, tmp, opts, inputPath); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return err
	}
	tmp.Close()
	return os.Rename(tmpName, outputPath)
}

func walkDir(dir string, recursive bool) ([]string, error) {
	var files []string
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read dir %s: %w", dir, err)
	}
	for _, e := range entries {
		path := filepath.Join(dir, e.Name())
		if e.IsDir() {
			if recursive {
				sub, err := walkDir(path, recursive)
				if err != nil {
					return nil, err
				}
				files = append(files, sub...)
			}
			continue
		}
		files = append(files, path)
	}
	return files, nil
}

func isDirectory(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// applyConfig overwrites flag variables with config-file values for every
// flag that was not explicitly set on the command line.
func applyConfig(cmd *cobra.Command, cfg config.Config) {
	f := cmd.Flags()

	if !f.Changed("output") && cfg.DefaultOutput != "" {
		flagOutput = cfg.DefaultOutput
	}
	if !f.Changed("indent") && cfg.Indent > 0 {
		flagIndent = cfg.Indent
	}
	if !f.Changed("sort-keys") && cfg.SortKeys {
		flagSortKeys = cfg.SortKeys
	}
	if !f.Changed("no-color") && cfg.NoColor {
		flagNoColor = cfg.NoColor
	}
	if !f.Changed("theme") && cfg.Theme != "" {
		flagTheme = cfg.Theme
	}
	if !f.Changed("null-policy") && cfg.NullPolicy != "" {
		flagNullPolicy = cfg.NullPolicy
	}
	if !f.Changed("jsonl-style") && cfg.JSONLStyle != "" {
		flagJSONLStyle = cfg.JSONLStyle
	}
	if !f.Changed("hcl-expressions") && cfg.HCLExpressions != "" {
		flagHCLExpressions = cfg.HCLExpressions
	}
	if !f.Changed("flatten-separator") && cfg.FlattenSeparator != "" {
		flagFlatSep = cfg.FlattenSeparator
	}
	// Editor mode: only apply when neither --vi nor --emacs was passed explicitly.
	if !f.Changed("vi") && !f.Changed("emacs") && cfg.EditorMode != "" {
		switch strings.ToLower(strings.TrimSpace(cfg.EditorMode)) {
		case "vi", "vim":
			flagVi = true
		case "emacs":
			flagEmacs = true
		}
	}
}

// buildOptions assembles a convert.Options from flags and config file.
func buildOptions() (convert.Options, error) {
	var opts convert.Options

	// Input format override.
	if flagInput != "" {
		f, err := format.Parse(flagInput)
		if err != nil {
			return opts, err
		}
		opts.InputFormat = f
	}

	// Output format.
	if flagOutput != "" {
		f, err := format.Parse(flagOutput)
		if err != nil {
			return opts, err
		}
		opts.OutputFormat = f
	} else if !flagValidate && !flagTUI && flagCompletions == "" {
		return opts, fmt.Errorf("output format required (-o / --output)")
	}

	// Encode options.
	opts.EncodeOpts = codec.EncodeOptions{
		Indent:   flagIndent,
		Compact:  flagCompact,
		SortKeys: flagSortKeys,
	}

	// Decode options.
	opts.DecodeOpts = codec.DecodeOptions{Strict: flagStrict}

	// Null policy.
	switch strings.ToLower(flagNullPolicy) {
	case "skip":
		opts.NullPolicy = convert.NullPolicySkip
	case "empty":
		opts.NullPolicy = convert.NullPolicyEmpty
	case "error":
		opts.NullPolicy = convert.NullPolicyError
	default:
		return opts, fmt.Errorf("invalid --null-policy %q (valid: skip|empty|error)", flagNullPolicy)
	}

	// JSONL style.
	switch strings.ToLower(flagJSONLStyle) {
	case "array":
		opts.JSONLStyle = convert.JSONLStyleArray
	case "multi-doc":
		opts.JSONLStyle = convert.JSONLStyleMultiDoc
	default:
		return opts, fmt.Errorf("invalid --jsonl-style %q (valid: array|multi-doc)", flagJSONLStyle)
	}

	// HCL expressions.
	switch strings.ToLower(flagHCLExpressions) {
	case "keep":
		opts.HCLExpr = convert.HCLExprKeep
	case "error":
		opts.HCLExpr = convert.HCLExprError
	default:
		return opts, fmt.Errorf("invalid --hcl-expressions %q (valid: keep|error)", flagHCLExpressions)
	}

	opts.Flatten = flagFlatten
	opts.FlatSep = flagFlatSep
	opts.Validate = flagValidate
	opts.Color = !flagNoColor
	opts.ColorTheme = flagTheme

	return opts, nil
}

func printCompletions(cmd *cobra.Command, shell string) error {
	switch strings.ToLower(shell) {
	case "bash":
		return cmd.Root().GenBashCompletionV2(os.Stdout, false)
	case "zsh":
		return cmd.Root().GenZshCompletion(os.Stdout)
	case "fish":
		return cmd.Root().GenFishCompletion(os.Stdout, true)
	default:
		return fmt.Errorf("unknown shell %q (supported: bash, zsh, fish)", shell)
	}
}

// runTUI launches the interactive TUI.
func runTUI() error {
	opts, err := buildOptions()
	if err != nil {
		// In TUI mode, output format is optional (defaults to YAML in TUI).
		opts = convert.Options{
			EncodeOpts: codec.EncodeOptions{Indent: 2},
			Color:      true,
			ColorTheme: "monokai",
		}
	}
	opts.Color = false // TUI handles highlighting itself

	mode := tui.ModeDefault
	if flagVi {
		mode = tui.ModeVi
	} else if flagEmacs {
		mode = tui.ModeEmacs
	}

	return tui.Run(opts, mode)
}

// convertErr prints an error message to stderr and exits with the given code.
func convertErr(code int, err error) error {
	fmt.Fprintln(os.Stderr, "dconv: "+err.Error())
	os.Exit(code)
	return nil // unreachable
}
