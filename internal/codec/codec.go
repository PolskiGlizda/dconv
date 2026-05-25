// Package codec defines the Encoder and Decoder interfaces implemented
// by each format (JSON, YAML, TOML, CSV).
package codec

import (
	"io"

	"github.com/PolskiGlizda/dconv/internal/node"
)

// DecodeOptions controls how input is parsed.
type DecodeOptions struct {
	// Strict causes the decoder to fail on ambiguous input such as
	// duplicate keys instead of silently using the last value.
	Strict bool
}

// EncodeOptions controls how output is formatted.
type EncodeOptions struct {
	// Indent is the number of spaces per indentation level.
	// 0 uses the format's default (usually 2).
	Indent int

	// Compact removes all optional whitespace (minified output).
	// Overrides Indent when true.
	Compact bool

	// SortKeys sorts object keys alphabetically before encoding.
	SortKeys bool
}

// Decoder parses a data format into the internal Node tree.
// Implementations must surface line and column numbers in parse errors
// where the underlying library supports them.
type Decoder interface {
	Decode(r io.Reader, opts DecodeOptions) (*node.Node, error)
}

// Encoder serialises a Node tree into a data format.
type Encoder interface {
	Encode(w io.Writer, n *node.Node, opts EncodeOptions) error
}

// Codec combines Decoder and Encoder for a single format.
type Codec interface {
	Decoder
	Encoder
}
