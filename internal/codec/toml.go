package codec

import (
	"fmt"
	"io"

	"github.com/PolskiGlizda/dconv/internal/node"
	"github.com/pelletier/go-toml/v2"
)

// TOMLCodec handles encoding and decoding of TOML data.
type TOMLCodec struct{}

// Decode parses TOML from r into a Node tree.
func (c TOMLCodec) Decode(r io.Reader, opts DecodeOptions) (*node.Node, error) {
	raw, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("toml: read: %w", err)
	}

	// Decode into generic map first.
	var m map[string]any
	if err := toml.Unmarshal(raw, &m); err != nil {
		return nil, tomlParseError(err, raw)
	}

	return anyToNode(m), nil
}

// anyToNode converts an interface{} value (from TOML unmarshal) into a Node.
// TOML has no null type, so nil values should not appear in practice.
func anyToNode(v any) *node.Node {
	if v == nil {
		return node.Null
	}
	switch val := v.(type) {
	case bool:
		return node.BoolNode(val)
	case int64:
		return node.IntNode(val)
	case int:
		return node.IntNode(int64(val))
	case float64:
		return node.FloatNode(val)
	case string:
		return node.StringNode(val)
	case []any:
		arr := node.ArrayNode(len(val))
		for _, item := range val {
			arr.Append(anyToNode(item))
		}
		return arr
	case map[string]any:
		obj := node.ObjectNode(len(val))
		for k, child := range val {
			obj.Set(k, anyToNode(child))
		}
		return obj
	default:
		// Fallback: format as string.
		return node.StringNode(fmt.Sprintf("%v", val))
	}
}

// Encode serialises n as TOML into w.
// Callers should apply NullPolicy before calling Encode (TOML has no null).
func (c TOMLCodec) Encode(w io.Writer, n *node.Node, opts EncodeOptions) error {
	m, err := nodeToAny(n, opts)
	if err != nil {
		return err
	}

	raw, err := toml.Marshal(m)
	if err != nil {
		return fmt.Errorf("toml: encode: %w", err)
	}

	_, err = w.Write(raw)
	return err
}

// nodeToAny converts a Node into a plain Go value suitable for toml.Marshal.
func nodeToAny(n *node.Node, opts EncodeOptions) (any, error) {
	if n == nil {
		return nil, fmt.Errorf("toml: nil node (apply NullPolicy before encoding to TOML)")
	}
	switch n.Kind {
	case node.KindNull:
		return nil, fmt.Errorf("toml: null values are not supported (apply --null-policy)")
	case node.KindBool:
		return n.Bool, nil
	case node.KindInt:
		return n.Int, nil
	case node.KindFloat:
		return n.Float, nil
	case node.KindString:
		return n.Str, nil
	case node.KindArray:
		out := make([]any, len(n.Items))
		for i, item := range n.Items {
			v, err := nodeToAny(item, opts)
			if err != nil {
				return nil, err
			}
			out[i] = v
		}
		return out, nil
	case node.KindObject:
		keys := n.Keys
		if opts.SortKeys {
			keys = sortedKeys(keys)
		}
		// Use a slice of pairs to produce stable TOML output.
		// toml.Marshal accepts map[string]any; key order is not guaranteed
		// but that is acceptable for TOML (the spec does not mandate order).
		out := make(map[string]any, len(keys))
		for _, k := range keys {
			v, err := nodeToAny(n.Fields[k], opts)
			if err != nil {
				return nil, err
			}
			out[k] = v
		}
		return out, nil
	}
	return nil, fmt.Errorf("toml: unknown node kind %v", n.Kind)
}

func tomlParseError(err error, src []byte) error {
	// go-toml v2 errors embed line/col information in their message.
	return &ParseError{Msg: fmt.Sprintf("toml: %s", err.Error())}
}

// ApplyNullPolicy walks the Node tree and handles KindNull nodes according
// to the given policy before TOML encoding.
//
// NullPolicySkip      — removes the null key from objects; removes null elements from arrays
// NullPolicyEmpty     — replaces null with an empty string node
// NullPolicyError     — returns an error on the first null encountered
func ApplyNullPolicy(n *node.Node, policy NullPolicy) (*node.Node, error) {
	if n == nil {
		return n, nil
	}
	switch n.Kind {
	case node.KindNull:
		switch policy {
		case NullPolicySkip:
			return nil, nil // caller will drop this key/element
		case NullPolicyEmpty:
			return node.StringNode(""), nil
		case NullPolicyError:
			return nil, fmt.Errorf("toml: null value encountered (use --null-policy skip or empty)")
		}
	case node.KindArray:
		result := node.ArrayNode(len(n.Items))
		for _, item := range n.Items {
			child, err := ApplyNullPolicy(item, policy)
			if err != nil {
				return nil, err
			}
			if child != nil {
				result.Append(child)
			}
		}
		return result, nil
	case node.KindObject:
		result := node.ObjectNode(len(n.Keys))
		for _, k := range n.Keys {
			child, err := ApplyNullPolicy(n.Fields[k], policy)
			if err != nil {
				return nil, err
			}
			if child != nil {
				result.Set(k, child)
			}
		}
		return result, nil
	}
	return n, nil
}

// NullPolicy controls behaviour when a null node is encountered during TOML encoding.
type NullPolicy int

const (
	NullPolicySkip  NullPolicy = iota // omit null keys/elements
	NullPolicyEmpty                   // replace null with ""
	NullPolicyError                   // return an error
)
