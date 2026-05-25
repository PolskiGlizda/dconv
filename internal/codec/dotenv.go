package codec

import (
	"fmt"
	"io"
	"strings"

	"github.com/PolskiGlizda/dconv/internal/node"
	"github.com/joho/godotenv"
)

// DotenvCodec handles encoding and decoding of .env (dotenv) files.
//
// Dotenv files are flat: all values are strings. No nesting or arrays.
// When encoding, nested structures require --flatten (ErrNestedStructure).
// The default flatten separator for dotenv is "__" (e.g. DATABASE__HOST).
type DotenvCodec struct{}

// DefaultDotenvSep is the default separator used when flattening nested keys.
const DefaultDotenvSep = "__"

// Decode parses a .env file from r into a flat KindObject.
// All values are KindString.
func (c DotenvCodec) Decode(r io.Reader, opts DecodeOptions) (*node.Node, error) {
	envMap, err := godotenv.Parse(r)
	if err != nil {
		return nil, &ParseError{Msg: fmt.Sprintf("dotenv: %s", err)}
	}

	obj := node.ObjectNode(len(envMap))
	for k, v := range envMap {
		obj.Set(k, node.StringNode(v))
	}
	return obj, nil
}

// Encode serialises n as a dotenv file into w.
// n must be a flat KindObject; nested structures require EncodeWithFlatten.
func (c DotenvCodec) Encode(w io.Writer, n *node.Node, opts EncodeOptions) error {
	return c.EncodeWithFlatten(w, n, opts, false, DefaultDotenvSep)
}

// EncodeWithFlatten encodes a dotenv file, optionally flattening nested structures.
func (c DotenvCodec) EncodeWithFlatten(w io.Writer, n *node.Node, opts EncodeOptions, flatten bool, sep string) error {
	if n.Kind != node.KindObject {
		return fmt.Errorf("dotenv: cannot encode %s (need object)", n.Kind)
	}

	// Check for nested structures before flattening.
	if !flatten {
		for _, k := range n.Keys {
			child := n.Fields[k]
			if child.Kind == node.KindObject || child.Kind == node.KindArray {
				return fmt.Errorf("dotenv: field %q is %s — %w", k, child.Kind, ErrNestedStructure)
			}
		}
	}

	// Flatten if requested.
	target := n
	if flatten {
		flat, err := flattenNode(n, "", sep)
		if err != nil {
			return err
		}
		target = flat
	}

	keys := target.Keys
	if opts.SortKeys {
		keys = sortedKeys(keys)
	}

	for _, k := range keys {
		val := target.Fields[k]
		str := nodeToDotenvString(val)
		// Quote the value if it contains spaces, quotes, or special characters.
		quoted := dotenvQuote(str)
		if _, err := fmt.Fprintf(w, "%s=%s\n", k, quoted); err != nil {
			return err
		}
	}
	return nil
}

// nodeToDotenvString converts a scalar Node to a dotenv value string.
func nodeToDotenvString(n *node.Node) string {
	if n == nil {
		return ""
	}
	switch n.Kind {
	case node.KindNull:
		return ""
	case node.KindBool:
		if n.Bool {
			return "true"
		}
		return "false"
	case node.KindInt:
		return fmt.Sprintf("%d", n.Int)
	case node.KindFloat:
		return fmt.Sprintf("%g", n.Float)
	case node.KindString:
		return n.Str
	default:
		return ""
	}
}

// dotenvQuote wraps a value in double quotes if it contains characters that
// need quoting in a dotenv file.
func dotenvQuote(s string) string {
	needsQuote := strings.ContainsAny(s, " \t\n\"'`#$\\")
	if !needsQuote && s == "" {
		return `""`
	}
	if !needsQuote {
		return s
	}
	// Escape backslashes and double-quotes.
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return `"` + s + `"`
}
