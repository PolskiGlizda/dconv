// Package convert provides the orchestration layer that sequences decoding,
// format-specific policy application, encoding, and syntax highlighting.
package convert

import (
	"github.com/PolskiGlizda/dconv/internal/codec"
	"github.com/PolskiGlizda/dconv/internal/format"
)

// NullPolicy controls behaviour when null values are encountered while
// encoding to a format that does not support null (e.g. TOML).
// Re-exported here for convenience so callers only import this package.
type NullPolicy = codec.NullPolicy

const (
	NullPolicySkip  = codec.NullPolicySkip
	NullPolicyEmpty = codec.NullPolicyEmpty
	NullPolicyError = codec.NullPolicyError
)

// JSONLStyle controls how a JSONL document is represented in the output.
type JSONLStyle = codec.JSONLStyle

const (
	JSONLStyleArray    = codec.JSONLStyleArray
	JSONLStyleMultiDoc = codec.JSONLStyleMultiDoc
)

// HCLExprPolicy controls how HCL expressions are handled during decoding.
type HCLExprPolicy = codec.HCLExprPolicy

const (
	HCLExprKeep  = codec.HCLExprKeep
	HCLExprError = codec.HCLExprError
)

// Options is the complete configuration for a single conversion.
type Options struct {
	InputFormat  format.Format
	OutputFormat format.Format

	DecodeOpts codec.DecodeOptions // Strict bool
	EncodeOpts codec.EncodeOptions // Indent, Compact, SortKeys

	// TOML-specific
	NullPolicy NullPolicy

	// Flat-format output (CSV / INI / Dotenv)
	Flatten    bool
	FlatSep    string // separator for flattened keys; "" = use format default

	// JSONL
	JSONLStyle JSONLStyle

	// HCL
	HCLExpr HCLExprPolicy

	// Validation-only mode: decode and check, do not encode
	Validate bool

	// Output colouring
	Color      bool
	ColorTheme string // chroma theme; "" = "monokai"
}

// Phase identifies which stage of the pipeline produced an error.
type Phase int

const (
	PhaseDetect    Phase = iota
	PhaseRead
	PhaseDecoding
	PhaseNullPolicy
	PhaseEncoding
	PhaseHighlight
)

func (p Phase) String() string {
	switch p {
	case PhaseDetect:
		return "detect"
	case PhaseRead:
		return "read"
	case PhaseDecoding:
		return "decode"
	case PhaseNullPolicy:
		return "null-policy"
	case PhaseEncoding:
		return "encode"
	case PhaseHighlight:
		return "highlight"
	default:
		return "unknown"
	}
}

// ConvertError carries structured error information from the conversion pipeline.
type ConvertError struct {
	Phase Phase
	Cause error
}

func (e *ConvertError) Error() string {
	return e.Phase.String() + ": " + e.Cause.Error()
}

func (e *ConvertError) Unwrap() error { return e.Cause }
