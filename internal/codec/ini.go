package codec

import (
	"bytes"
	"fmt"
	"io"

	"github.com/PolskiGlizda/dconv/internal/node"
	"gopkg.in/ini.v1"
)

// INICodec handles encoding and decoding of INI data.
//
// Structure mapping:
//   - INI sections → nested KindObject keys
//   - Keys in the DEFAULT section (no section) → top-level keys
//   - Dotted section names ([server.http]) → nested objects
//
// Encoding:
//   - Depth > 2 (section + keys) requires --flatten
type INICodec struct{}

// Decode parses INI from r into a Node tree.
func (c INICodec) Decode(r io.Reader, opts DecodeOptions) (*node.Node, error) {
	raw, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("ini: read: %w", err)
	}

	cfg, err := ini.Load(raw)
	if err != nil {
		return nil, &ParseError{Msg: fmt.Sprintf("ini: %s", err)}
	}

	root := node.ObjectNode(len(cfg.Sections()))

	for _, section := range cfg.Sections() {
		name := section.Name()

		// The DEFAULT section's keys go to the top-level object.
		if name == ini.DefaultSection {
			for _, key := range section.Keys() {
				root.Set(key.Name(), node.StringNode(key.Value()))
			}
			continue
		}

		// Build the section object.
		secObj := node.ObjectNode(len(section.Keys()))
		for _, key := range section.Keys() {
			secObj.Set(key.Name(), node.StringNode(key.Value()))
		}

		// Support dotted section names: [server.http] → root.server.http
		setNestedKey(root, splitDots(name), secObj)
	}

	return root, nil
}

// splitDots splits a section name on dots, returning path segments.
func splitDots(name string) []string {
	var parts []string
	start := 0
	for i, ch := range name {
		if ch == '.' {
			parts = append(parts, name[start:i])
			start = i + 1
		}
	}
	parts = append(parts, name[start:])
	return parts
}

// Encode serialises n as INI into w.
// n must be a KindObject with a maximum of 2 levels of nesting (section + keys).
// Deeper nesting requires Flatten = true.
func (c INICodec) Encode(w io.Writer, n *node.Node, opts EncodeOptions) error {
	return c.EncodeWithFlatten(w, n, opts, false, ".")
}

// EncodeWithFlatten encodes INI with optional flattening of nested structures.
func (c INICodec) EncodeWithFlatten(w io.Writer, n *node.Node, opts EncodeOptions, flatten bool, sep string) error {
	if n.Kind != node.KindObject {
		return fmt.Errorf("ini: cannot encode %s as INI (need object)", n.Kind)
	}

	if flatten {
		flat, err := flattenNode(n, "", sep)
		if err != nil {
			return err
		}
		n = flat
	}

	cfg := ini.Empty()

	// Check depth and write sections.
	if err := writeINIObject(cfg, n, "", opts.SortKeys); err != nil {
		return err
	}

	var buf bytes.Buffer
	if _, err := cfg.WriteTo(&buf); err != nil {
		return fmt.Errorf("ini: write: %w", err)
	}
	_, err := w.Write(buf.Bytes())
	return err
}

// writeINIObject recursively writes an object into an ini.File.
// Top-level scalar keys go to the DEFAULT section.
// Top-level object keys become sections.
// Deeper nesting returns ErrNestedStructure.
func writeINIObject(cfg *ini.File, n *node.Node, prefix string, sortKeys bool) error {
	keys := n.Keys
	if sortKeys {
		keys = sortedKeys(keys)
	}

	for _, k := range keys {
		child := n.Fields[k]
		sectionName := k
		if prefix != "" {
			sectionName = prefix + "." + k
		}

		switch child.Kind {
		case node.KindObject:
			// Create or get the section.
			section, err := cfg.NewSection(sectionName)
			if err != nil {
				// Section might already exist.
				section = cfg.Section(sectionName)
			}
			childKeys := child.Keys
			if sortKeys {
				childKeys = sortedKeys(childKeys)
			}
			for _, ck := range childKeys {
				cv := child.Fields[ck]
				if cv.Kind == node.KindObject || cv.Kind == node.KindArray {
					return fmt.Errorf("ini: field %q.%q has depth > 2 — %w", sectionName, ck, ErrNestedStructure)
				}
				if _, err := section.NewKey(ck, nodeToINIString(cv)); err != nil {
					section.Key(ck).SetValue(nodeToINIString(cv))
				}
			}

		case node.KindArray:
			return fmt.Errorf("ini: array values are not supported in INI format (field %q)", k)

		default:
			// Scalar at top level → DEFAULT section.
			section := cfg.Section(ini.DefaultSection)
			if _, err := section.NewKey(k, nodeToINIString(child)); err != nil {
				section.Key(k).SetValue(nodeToINIString(child))
			}
		}
	}
	return nil
}

func nodeToINIString(n *node.Node) string {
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
