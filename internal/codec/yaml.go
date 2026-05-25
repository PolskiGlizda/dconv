package codec

import (
	"fmt"
	"io"
	"strings"

	"github.com/PolskiGlizda/dconv/internal/node"
	"gopkg.in/yaml.v3"
)

// YAMLCodec handles encoding and decoding of YAML data.
type YAMLCodec struct{}

// Decode parses YAML from r into a Node tree.
// Uses yaml.Node (document model) to preserve key insertion order and
// to surface line+column numbers in parse errors.
func (c YAMLCodec) Decode(r io.Reader, opts DecodeOptions) (*node.Node, error) {
	raw, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("yaml: read: %w", err)
	}

	var doc yaml.Node
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, parseYAMLError(err)
	}

	// yaml.Unmarshal into yaml.Node wraps the top-level value in a Document node.
	if doc.Kind == 0 {
		// Empty document.
		return node.Null, nil
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) == 0 {
		return nil, &ParseError{Msg: "yaml: unexpected top-level structure"}
	}

	return decodeYAMLNode(doc.Content[0], opts)
}

func decodeYAMLNode(yn *yaml.Node, opts DecodeOptions) (*node.Node, error) {
	// Resolve aliases.
	if yn.Kind == yaml.AliasNode {
		return decodeYAMLNode(yn.Alias, opts)
	}

	switch yn.Kind {
	case yaml.ScalarNode:
		return decodeYAMLScalar(yn)

	case yaml.SequenceNode:
		arr := node.ArrayNode(len(yn.Content))
		for _, child := range yn.Content {
			elem, err := decodeYAMLNode(child, opts)
			if err != nil {
				return nil, err
			}
			arr.Append(elem)
		}
		return arr, nil

	case yaml.MappingNode:
		if len(yn.Content)%2 != 0 {
			return nil, &ParseError{
				Line: yn.Line, Col: yn.Column,
				Msg: "yaml: mapping node has odd number of children",
			}
		}
		obj := node.ObjectNode(len(yn.Content) / 2)
		for i := 0; i < len(yn.Content); i += 2 {
			keyNode := yn.Content[i]
			valNode := yn.Content[i+1]

			if keyNode.Kind != yaml.ScalarNode {
				return nil, &ParseError{
					Line: keyNode.Line, Col: keyNode.Column,
					Msg: "yaml: non-scalar mapping key not supported",
				}
			}
			key := keyNode.Value

			if _, exists := obj.Fields[key]; exists {
				if opts.Strict {
					return nil, &ParseError{
						Line: keyNode.Line, Col: keyNode.Column,
						Msg: fmt.Sprintf("yaml: duplicate key %q", key),
					}
				}
				// Remove the old key; value will be overwritten below.
				for idx, k := range obj.Keys {
					if k == key {
						obj.Keys = append(obj.Keys[:idx], obj.Keys[idx+1:]...)
						break
					}
				}
			}

			val, err := decodeYAMLNode(valNode, opts)
			if err != nil {
				return nil, err
			}
			obj.Set(key, val)
		}
		return obj, nil

	default:
		return nil, &ParseError{Msg: fmt.Sprintf("yaml: unsupported node kind %v", yn.Kind)}
	}
}

func decodeYAMLScalar(yn *yaml.Node) (*node.Node, error) {
	// Null
	if yn.Tag == "!!null" || yn.Value == "" && yn.Tag == "!!null" ||
		yn.Value == "null" || yn.Value == "~" || yn.Value == "" && yn.Style == 0 && yn.Tag == "!!null" {
		return node.Null, nil
	}
	// Explicit null tag
	if yn.Tag == "!!null" {
		return node.Null, nil
	}

	switch yn.Tag {
	case "!!bool":
		v := strings.ToLower(yn.Value)
		return node.BoolNode(v == "true" || v == "yes" || v == "on"), nil

	case "!!int":
		// yaml.v3 may decode large octal/hex ints; parse via int64.
		var i int64
		if _, err := fmt.Sscanf(yn.Value, "%d", &i); err == nil {
			return node.IntNode(i), nil
		}
		// Hex
		if strings.HasPrefix(yn.Value, "0x") || strings.HasPrefix(yn.Value, "0X") {
			var u uint64
			if _, err := fmt.Sscanf(yn.Value[2:], "%x", &u); err == nil {
				return node.IntNode(int64(u)), nil
			}
		}
		return node.StringNode(yn.Value), nil

	case "!!float":
		var f float64
		if _, err := fmt.Sscanf(yn.Value, "%g", &f); err == nil {
			return node.FloatNode(f), nil
		}
		// Inf / NaN
		switch strings.ToLower(yn.Value) {
		case ".inf", "+.inf":
			return node.FloatNode(posInf()), nil
		case "-.inf":
			return node.FloatNode(negInf()), nil
		case ".nan":
			return node.FloatNode(nan()), nil
		}
		return node.StringNode(yn.Value), nil

	default:
		// Untagged or !!str
		// Check for bare null values
		if yn.Value == "null" || yn.Value == "~" {
			return node.Null, nil
		}
		return node.StringNode(yn.Value), nil
	}
}

// Encode serialises n as YAML into w.
func (c YAMLCodec) Encode(w io.Writer, n *node.Node, opts EncodeOptions) error {
	yn := encodeYAMLNode(n, opts)

	doc := &yaml.Node{
		Kind:    yaml.DocumentNode,
		Content: []*yaml.Node{yn},
	}

	enc := yaml.NewEncoder(w)
	indent := opts.Indent
	if indent == 0 {
		indent = 2
	}
	enc.SetIndent(indent)
	if err := enc.Encode(doc); err != nil {
		return fmt.Errorf("yaml: encode: %w", err)
	}
	return enc.Close()
}

func encodeYAMLNode(n *node.Node, opts EncodeOptions) *yaml.Node {
	if n == nil {
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null", Value: "null"}
	}
	switch n.Kind {
	case node.KindNull:
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null", Value: "null"}
	case node.KindBool:
		v := "false"
		if n.Bool {
			v = "true"
		}
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: v}
	case node.KindInt:
		return &yaml.Node{
			Kind: yaml.ScalarNode, Tag: "!!int",
			Value: fmt.Sprintf("%d", n.Int),
		}
	case node.KindFloat:
		return &yaml.Node{
			Kind: yaml.ScalarNode, Tag: "!!float",
			Value: fmt.Sprintf("%g", n.Float),
		}
	case node.KindString:
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: n.Str}
	case node.KindArray:
		seq := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		for _, item := range n.Items {
			seq.Content = append(seq.Content, encodeYAMLNode(item, opts))
		}
		return seq
	case node.KindObject:
		mapping := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		keys := n.Keys
		if opts.SortKeys {
			keys = sortedKeys(keys)
		}
		for _, k := range keys {
			keyNode := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: k}
			valNode := encodeYAMLNode(n.Fields[k], opts)
			mapping.Content = append(mapping.Content, keyNode, valNode)
		}
		return mapping
	}
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null", Value: "null"}
}

func parseYAMLError(err error) error {
	if te, ok := err.(*yaml.TypeError); ok {
		return &ParseError{Msg: strings.Join(te.Errors, "; ")}
	}
	// yaml.v3 returns *yaml.SyntaxError / generic errors with line info embedded in message.
	return &ParseError{Msg: err.Error()}
}

func posInf() float64 { return math_posInf }
func negInf() float64 { return math_negInf }
func nan() float64    { return math_nan }
