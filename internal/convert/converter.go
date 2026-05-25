package convert

import (
	"bytes"
	"fmt"
	"io"

	"github.com/PolskiGlizda/dconv/internal/codec"
	"github.com/PolskiGlizda/dconv/internal/format"
	"github.com/PolskiGlizda/dconv/internal/highlight"
	"github.com/PolskiGlizda/dconv/internal/node"
)

// Converter orchestrates the decode → transform → encode → highlight pipeline.
type Converter struct{}

// New returns a ready-to-use Converter.
func New() *Converter { return &Converter{} }

// Convert reads from r, converts according to opts, and writes the result to w.
func (c *Converter) Convert(r io.Reader, w io.Writer, opts Options) error {
	// 1. Decode.
	dec := decoderFor(opts.InputFormat, opts)
	if dec == nil {
		return &ConvertError{Phase: PhaseDetect, Cause: fmt.Errorf("unsupported input format: %s", opts.InputFormat)}
	}

	root, err := dec.Decode(r, opts.DecodeOpts)
	if err != nil {
		return &ConvertError{Phase: PhaseDecoding, Cause: err}
	}

	// 2. Validate-only mode.
	if opts.Validate {
		return nil
	}

	// 3. Apply pre-encoding transforms.
	root, err = applyTransforms(root, opts)
	if err != nil {
		return err
	}

	// 4. Encode.
	var buf bytes.Buffer
	if err := encodeNode(&buf, root, opts); err != nil {
		return &ConvertError{Phase: PhaseEncoding, Cause: err}
	}

	// 5. Syntax-highlight or plain write.
	if opts.Color {
		theme := opts.ColorTheme
		if theme == "" {
			theme = "monokai"
		}
		if err := highlight.Highlight(w, buf.String(), opts.OutputFormat, theme); err != nil {
			return &ConvertError{Phase: PhaseHighlight, Cause: err}
		}
		return nil
	}

	_, err = w.Write(buf.Bytes())
	return err
}

// applyTransforms applies pre-encoding node-tree transformations.
func applyTransforms(root *node.Node, opts Options) (*node.Node, error) {
	// Sort keys if requested (before encoding so all codecs benefit).
	if opts.EncodeOpts.SortKeys {
		sortNodeKeys(root)
	}

	// TOML null policy.
	if opts.OutputFormat == format.FormatTOML {
		var err error
		root, err = codec.ApplyNullPolicy(root, opts.NullPolicy)
		if err != nil {
			return nil, &ConvertError{Phase: PhaseNullPolicy, Cause: err}
		}
		if root == nil {
			root = node.Null
		}
	}

	return root, nil
}

// encodeNode dispatches encoding, including flatten logic for flat formats.
func encodeNode(w io.Writer, n *node.Node, opts Options) error {
	sep := opts.FlatSep

	switch opts.OutputFormat {
	case format.FormatCSV:
		if sep == "" {
			sep = "."
		}
		return codec.CSVCodec{}.EncodeWithFlatten(w, n, opts.EncodeOpts, opts.Flatten, sep)

	case format.FormatINI:
		if sep == "" {
			sep = "."
		}
		return codec.INICodec{}.EncodeWithFlatten(w, n, opts.EncodeOpts, opts.Flatten, sep)

	case format.FormatDotenv:
		if sep == "" {
			sep = codec.DefaultDotenvSep
		}
		return codec.DotenvCodec{}.EncodeWithFlatten(w, n, opts.EncodeOpts, opts.Flatten, sep)

	case format.FormatJSONL:
		return codec.JSONLCodec{Style: opts.JSONLStyle}.Encode(w, n, opts.EncodeOpts)

	default:
		enc := encoderFor(opts.OutputFormat)
		if enc == nil {
			return fmt.Errorf("unsupported output format: %s", opts.OutputFormat)
		}
		return enc.Encode(w, n, opts.EncodeOpts)
	}
}

// decoderFor returns a Decoder for the given format.
func decoderFor(f format.Format, opts Options) codec.Decoder {
	switch f {
	case format.FormatJSON:
		return codec.JSONCodec{}
	case format.FormatYAML:
		return codec.YAMLCodec{}
	case format.FormatTOML:
		return codec.TOMLCodec{}
	case format.FormatCSV:
		return codec.CSVCodec{}
	case format.FormatXML:
		return codec.XMLCodec{}
	case format.FormatINI:
		return codec.INICodec{}
	case format.FormatHCL:
		return codec.HCLCodec{ExprPolicy: opts.HCLExpr}
	case format.FormatJSONL:
		return codec.JSONLCodec{Style: opts.JSONLStyle}
	case format.FormatDotenv:
		return codec.DotenvCodec{}
	default:
		return nil
	}
}

// encoderFor returns an Encoder for the given format.
// Formats with special flatten logic are handled by encodeNode directly.
func encoderFor(f format.Format) codec.Encoder {
	switch f {
	case format.FormatJSON:
		return codec.JSONCodec{}
	case format.FormatYAML:
		return codec.YAMLCodec{}
	case format.FormatTOML:
		return codec.TOMLCodec{}
	case format.FormatXML:
		return codec.XMLCodec{}
	case format.FormatHCL:
		return codec.HCLCodec{}
	default:
		return nil
	}
}

// sortNodeKeys recursively sorts object keys in-place.
func sortNodeKeys(n *node.Node) {
	if n == nil {
		return
	}
	switch n.Kind {
	case node.KindObject:
		sorted := make([]string, len(n.Keys))
		copy(sorted, n.Keys)
		for i := 0; i < len(sorted)-1; i++ {
			for j := i + 1; j < len(sorted); j++ {
				if sorted[j] < sorted[i] {
					sorted[i], sorted[j] = sorted[j], sorted[i]
				}
			}
		}
		n.Keys = sorted
		for _, v := range n.Fields {
			sortNodeKeys(v)
		}
	case node.KindArray:
		for _, item := range n.Items {
			sortNodeKeys(item)
		}
	}
}
