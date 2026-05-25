package codec

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strconv"

	"github.com/PolskiGlizda/dconv/internal/node"
)

// JSONCodec handles encoding and decoding of JSON data.
type JSONCodec struct{}

// Decode parses JSON from r into a Node tree.
// Uses json.Number to distinguish integers from floats.
// Uses token streaming to preserve object key insertion order.
func (c JSONCodec) Decode(r io.Reader, opts DecodeOptions) (*node.Node, error) {
	// Read all bytes so we can report line/column on error.
	raw, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("json: read: %w", err)
	}

	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()

	n, err := decodeJSONValue(dec, opts)
	if err != nil {
		return nil, enrichJSONError(err, raw)
	}

	// Ensure there is no trailing non-whitespace content.
	var trailing json.RawMessage
	if e2 := dec.Decode(&trailing); e2 == nil {
		return nil, &ParseError{Line: 1, Col: 1, Msg: "json: unexpected trailing content"}
	}

	return n, nil
}

// decodeJSONValue reads the next JSON value from dec and returns the Node.
func decodeJSONValue(dec *json.Decoder, opts DecodeOptions) (*node.Node, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}

	switch v := tok.(type) {
	case nil:
		return node.Null, nil

	case bool:
		return node.BoolNode(v), nil

	case json.Number:
		// Try integer first; fall back to float.
		if i, err := strconv.ParseInt(string(v), 10, 64); err == nil {
			return node.IntNode(i), nil
		}
		f, err := strconv.ParseFloat(string(v), 64)
		if err != nil {
			return nil, fmt.Errorf("json: invalid number %q", v)
		}
		return node.FloatNode(f), nil

	case string:
		return node.StringNode(v), nil

	case json.Delim:
		switch v {
		case '{':
			return decodeJSONObject(dec, opts)
		case '[':
			return decodeJSONArray(dec, opts)
		default:
			return nil, fmt.Errorf("json: unexpected delimiter %q", v)
		}
	}

	return nil, fmt.Errorf("json: unexpected token type %T", tok)
}

func decodeJSONObject(dec *json.Decoder, opts DecodeOptions) (*node.Node, error) {
	obj := node.ObjectNode(8)

	for dec.More() {
		// Read key.
		keyTok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key, ok := keyTok.(string)
		if !ok {
			return nil, fmt.Errorf("json: object key must be string, got %T", keyTok)
		}

		// Duplicate key check.
		if _, exists := obj.Fields[key]; exists {
			if opts.Strict {
				return nil, fmt.Errorf("json: duplicate key %q", key)
			}
			// Remove old key from Keys slice; new value will overwrite Fields entry.
			for i, k := range obj.Keys {
				if k == key {
					obj.Keys = append(obj.Keys[:i], obj.Keys[i+1:]...)
					break
				}
			}
		}

		// Read value.
		val, err := decodeJSONValue(dec, opts)
		if err != nil {
			return nil, err
		}
		obj.Set(key, val)
	}

	// Consume closing '}'.
	if _, err := dec.Token(); err != nil {
		return nil, err
	}
	return obj, nil
}

func decodeJSONArray(dec *json.Decoder, opts DecodeOptions) (*node.Node, error) {
	arr := node.ArrayNode(8)
	for dec.More() {
		elem, err := decodeJSONValue(dec, opts)
		if err != nil {
			return nil, err
		}
		arr.Append(elem)
	}
	// Consume closing ']'.
	if _, err := dec.Token(); err != nil {
		return nil, err
	}
	return arr, nil
}

// Encode serialises n as JSON into w.
func (c JSONCodec) Encode(w io.Writer, n *node.Node, opts EncodeOptions) error {
	indent := opts.Indent
	if indent == 0 && !opts.Compact {
		indent = 2
	}

	var buf bytes.Buffer
	if err := encodeJSONValue(&buf, n, opts, 0); err != nil {
		return err
	}

	// Re-indent via encoding/json if needed (handles the pretty-print uniformly).
	if !opts.Compact && indent > 0 {
		var pretty bytes.Buffer
		indentStr := indentString(indent)
		if err := json.Indent(&pretty, buf.Bytes(), "", indentStr); err != nil {
			return fmt.Errorf("json: indent: %w", err)
		}
		_, err := w.Write(append(pretty.Bytes(), '\n'))
		return err
	}

	_, err := w.Write(buf.Bytes())
	return err
}

func encodeJSONValue(w *bytes.Buffer, n *node.Node, opts EncodeOptions, depth int) error {
	if n == nil {
		w.WriteString("null")
		return nil
	}
	switch n.Kind {
	case node.KindNull:
		w.WriteString("null")
	case node.KindBool:
		if n.Bool {
			w.WriteString("true")
		} else {
			w.WriteString("false")
		}
	case node.KindInt:
		w.WriteString(strconv.FormatInt(n.Int, 10))
	case node.KindFloat:
		w.WriteString(strconv.FormatFloat(n.Float, 'f', -1, 64))
	case node.KindString:
		b, _ := json.Marshal(n.Str)
		w.Write(b)
	case node.KindArray:
		w.WriteByte('[')
		for i, item := range n.Items {
			if i > 0 {
				w.WriteByte(',')
			}
			if err := encodeJSONValue(w, item, opts, depth+1); err != nil {
				return err
			}
		}
		w.WriteByte(']')
	case node.KindObject:
		keys := n.Keys
		if opts.SortKeys {
			keys = sortedKeys(keys)
		}
		w.WriteByte('{')
		for i, k := range keys {
			if i > 0 {
				w.WriteByte(',')
			}
			keyBytes, _ := json.Marshal(k)
			w.Write(keyBytes)
			w.WriteByte(':')
			if err := encodeJSONValue(w, n.Fields[k], opts, depth+1); err != nil {
				return err
			}
		}
		w.WriteByte('}')
	}
	return nil
}

// enrichJSONError converts a json.SyntaxError byte offset to line+col.
func enrichJSONError(err error, src []byte) error {
	var synErr *json.SyntaxError
	if syntaxErr, ok := err.(*json.SyntaxError); ok {
		synErr = syntaxErr
		line, col := offsetToLineCol(src, int(synErr.Offset))
		return &ParseError{Line: line, Col: col, Msg: synErr.Error()}
	}
	return &ParseError{Line: 0, Col: 0, Msg: err.Error()}
}
