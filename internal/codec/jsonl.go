package codec

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"

	"github.com/PolskiGlizda/dconv/internal/node"
)

// JSONLStyle controls how a JSONL document is written when the target format
// supports multiple documents (e.g. YAML multi-doc).
type JSONLStyle int

const (
	JSONLStyleArray    JSONLStyle = iota // wrap all objects in a top-level array (default)
	JSONLStyleMultiDoc                   // emit YAML --- separators (YAML target only)
)

// JSONLCodec handles encoding and decoding of JSON Lines (newline-delimited JSON).
type JSONLCodec struct {
	Style JSONLStyle
}

// Decode reads JSONL from r. Each non-empty line is decoded as a JSON value.
// The result is a KindArray containing all decoded nodes.
func (c JSONLCodec) Decode(r io.Reader, opts DecodeOptions) (*node.Node, error) {
	arr := node.ArrayNode(64)
	jsonCodec := JSONCodec{}

	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 1024*1024), 64*1024*1024) // 64 MB max line
	lineNum := 0

	for scanner.Scan() {
		lineNum++
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue // skip blank lines
		}

		n, err := jsonCodec.Decode(bytes.NewReader(line), opts)
		if err != nil {
			return nil, &ParseError{Line: lineNum, Msg: fmt.Sprintf("jsonl: line %d: %s", lineNum, err)}
		}
		arr.Append(n)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("jsonl: scan: %w", err)
	}

	return arr, nil
}

// Encode writes n as JSONL. n should be a KindArray; each element becomes one line.
// If n is not an array, it is written as a single JSON line.
func (c JSONLCodec) Encode(w io.Writer, n *node.Node, opts EncodeOptions) error {
	// JSONL is always compact (one object per line, no pretty-printing).
	compactOpts := opts
	compactOpts.Compact = true
	compactOpts.Indent = 0

	jsonCodec := JSONCodec{}

	if n.Kind != node.KindArray {
		// Single value: write as one line.
		var buf bytes.Buffer
		if err := jsonCodec.Encode(&buf, n, compactOpts); err != nil {
			return err
		}
		line := bytes.TrimRight(buf.Bytes(), "\n")
		_, err := fmt.Fprintf(w, "%s\n", line)
		return err
	}

	for _, item := range n.Items {
		var buf bytes.Buffer
		if err := jsonCodec.Encode(&buf, item, compactOpts); err != nil {
			return err
		}
		line := bytes.TrimRight(buf.Bytes(), "\n")
		if _, err := fmt.Fprintf(w, "%s\n", line); err != nil {
			return err
		}
	}
	return nil
}

// EncodeCompact is an alias for Encode (JSONL is always compact).
func (c JSONLCodec) EncodeCompact(w io.Writer, n *node.Node) error {
	return c.Encode(w, n, EncodeOptions{Compact: true})
}

// marshalCompactJSON produces a single-line JSON representation for use in JSONL output.
func marshalCompactJSON(n *node.Node) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "")

	// We re-use the JSON codec encoder path via encodeJSONValue.
	if err := encodeJSONValue(&buf, n, EncodeOptions{Compact: true}, 0); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}
