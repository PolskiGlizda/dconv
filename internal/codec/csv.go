package codec

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/PolskiGlizda/dconv/internal/node"
)

// ErrNestedStructure is returned when the input has nested structures that
// cannot be represented in a flat format without --flatten.
var ErrNestedStructure = errors.New("nested structures require --flatten flag")

// CSVCodec handles encoding and decoding of CSV data.
type CSVCodec struct{}

// Decode parses CSV from r into a Node tree.
// The first row is treated as the header. Each subsequent row is a KindObject.
// All values are KindString (CSV has no type system).
// The document is a KindArray of row objects.
func (c CSVCodec) Decode(r io.Reader, opts DecodeOptions) (*node.Node, error) {
	cr := csv.NewReader(r)
	cr.TrimLeadingSpace = true

	// Read header row.
	headers, err := cr.Read()
	if err == io.EOF {
		return node.ArrayNode(0), nil
	}
	if err != nil {
		return nil, &ParseError{Msg: fmt.Sprintf("csv: read header: %s", err)}
	}

	// Check for duplicate headers.
	seen := make(map[string]bool, len(headers))
	for _, h := range headers {
		if seen[h] {
			if opts.Strict {
				return nil, &ParseError{Msg: fmt.Sprintf("csv: duplicate header %q", h)}
			}
		}
		seen[h] = true
	}

	arr := node.ArrayNode(64)
	lineNum := 2

	for {
		record, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, &ParseError{Line: lineNum, Msg: fmt.Sprintf("csv: read row: %s", err)}
		}

		obj := node.ObjectNode(len(headers))
		for i, h := range headers {
			val := ""
			if i < len(record) {
				val = record[i]
			}
			obj.Set(h, node.StringNode(val))
		}
		arr.Append(obj)
		lineNum++
	}

	return arr, nil
}

// Encode serialises n as CSV into w.
// n must be a KindArray of KindObject nodes (tabular form), or a single KindObject.
// If any value is itself an object or array, ErrNestedStructure is returned
// unless FlattenOpts.Flatten is true.
func (c CSVCodec) Encode(w io.Writer, n *node.Node, opts EncodeOptions) error {
	return c.EncodeWithFlatten(w, n, opts, false, ".")
}

// EncodeWithFlatten encodes CSV with optional flattening of nested structures.
func (c CSVCodec) EncodeWithFlatten(w io.Writer, n *node.Node, opts EncodeOptions, flatten bool, sep string) error {
	// Normalise: wrap a single object in an array.
	var rows []*node.Node
	switch n.Kind {
	case node.KindArray:
		rows = n.Items
	case node.KindObject:
		rows = []*node.Node{n}
	default:
		return fmt.Errorf("csv: cannot encode %s as CSV (need object or array of objects)", n.Kind)
	}

	if len(rows) == 0 {
		return nil
	}

	// Determine headers from the first row.
	first := rows[0]
	if first.Kind != node.KindObject {
		return fmt.Errorf("csv: array elements must be objects, got %s", first.Kind)
	}

	// Check for nested structures.
	if !flatten {
		for _, row := range rows {
			if row.Kind != node.KindObject {
				continue
			}
			for _, k := range row.Keys {
				v := row.Fields[k]
				if v.Kind == node.KindObject || v.Kind == node.KindArray {
					return fmt.Errorf("csv: field %q is %s — %w", k, v.Kind, ErrNestedStructure)
				}
			}
		}
	}

	// Flatten if requested.
	if flatten {
		flattened := make([]*node.Node, len(rows))
		for i, row := range rows {
			flat, err := flattenNode(row, "", sep)
			if err != nil {
				return err
			}
			flattened[i] = flat
		}
		rows = flattened
		first = rows[0]
	}

	// Collect all header keys (union of all row keys to handle sparse rows).
	headerSet := make(map[string]bool)
	var headers []string
	for _, row := range rows {
		if row.Kind != node.KindObject {
			continue
		}
		for _, k := range row.Keys {
			if !headerSet[k] {
				headerSet[k] = true
				headers = append(headers, k)
			}
		}
	}
	if opts.SortKeys {
		headers = sortedKeys(headers)
	}

	cw := csv.NewWriter(w)

	// Write header.
	if err := cw.Write(headers); err != nil {
		return fmt.Errorf("csv: write header: %w", err)
	}

	// Write rows.
	record := make([]string, len(headers))
	for _, row := range rows {
		if row.Kind != node.KindObject {
			return fmt.Errorf("csv: array element must be object, got %s", row.Kind)
		}
		for i, h := range headers {
			val := ""
			if child, ok := row.Fields[h]; ok {
				val = nodeToCSVString(child)
			}
			record[i] = val
		}
		if err := cw.Write(record); err != nil {
			return fmt.Errorf("csv: write row: %w", err)
		}
	}
	cw.Flush()
	return cw.Error()
}

// nodeToCSVString converts a scalar Node to a CSV string representation.
func nodeToCSVString(n *node.Node) string {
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

// flattenNode recursively flattens an object/array into a flat KindObject
// using dot-separated keys. Arrays use 0-based numeric suffixes.
func flattenNode(n *node.Node, prefix, sep string) (*node.Node, error) {
	result := node.ObjectNode(8)
	if err := flattenInto(result, n, prefix, sep); err != nil {
		return nil, err
	}
	return result, nil
}

func flattenInto(out *node.Node, n *node.Node, prefix, sep string) error {
	if n == nil {
		out.Set(prefix, node.Null)
		return nil
	}
	switch n.Kind {
	case node.KindObject:
		for _, k := range n.Keys {
			child := n.Fields[k]
			key := k
			if prefix != "" {
				key = prefix + sep + k
			}
			if err := flattenInto(out, child, key, sep); err != nil {
				return err
			}
		}
	case node.KindArray:
		for i, item := range n.Items {
			key := fmt.Sprintf("%d", i)
			if prefix != "" {
				key = prefix + sep + key
			}
			if err := flattenInto(out, item, key, sep); err != nil {
				return err
			}
		}
	default:
		if prefix == "" {
			return fmt.Errorf("csv: cannot flatten scalar at root level")
		}
		out.Set(prefix, n)
	}
	return nil
}

// UnflattenNode is the inverse of flattenNode: it rebuilds a nested object
// from a flat object whose keys use sep as a separator.
func UnflattenNode(n *node.Node, sep string) (*node.Node, error) {
	if n.Kind != node.KindObject {
		return n, nil
	}
	root := node.ObjectNode(len(n.Keys))
	for _, k := range n.Keys {
		parts := strings.Split(k, sep)
		if err := setNestedKey(root, parts, n.Fields[k]); err != nil {
			return nil, err
		}
	}
	return root, nil
}

func setNestedKey(obj *node.Node, parts []string, val *node.Node) error {
	if len(parts) == 1 {
		obj.Set(parts[0], val)
		return nil
	}
	child, exists := obj.Fields[parts[0]]
	if !exists {
		child = node.ObjectNode(4)
		obj.Set(parts[0], child)
	}
	if child.Kind != node.KindObject {
		return fmt.Errorf("csv: key conflict at %q: expected object, got %s", parts[0], child.Kind)
	}
	return setNestedKey(child, parts[1:], val)
}

// bufferString is a helper used to produce a string without allocating a Writer.
func bufferString(n *node.Node, opts EncodeOptions) (string, error) {
	var buf bytes.Buffer
	codec := CSVCodec{}
	if err := codec.Encode(&buf, n, opts); err != nil {
		return "", err
	}
	return buf.String(), nil
}
