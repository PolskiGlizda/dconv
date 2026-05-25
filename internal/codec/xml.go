// Package codec — XML codec.
// Uses the @prefix (Badgerfish) convention for attributes and #text for text content.
// Round-trippable: keys starting with @ become attributes; #text becomes element text.
package codec

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"strings"

	"github.com/PolskiGlizda/dconv/internal/node"
)

// XMLCodec handles encoding and decoding of XML data.
type XMLCodec struct{}

const (
	xmlAttrPrefix = "@"
	xmlTextKey    = "#text"
	xmlRootKey    = "root" // synthetic root when encoding non-object nodes
)

// Decode parses XML from r into a Node tree using the Badgerfish convention.
// Attributes become "@name" keys, text content becomes "#text".
func (c XMLCodec) Decode(r io.Reader, opts DecodeOptions) (*node.Node, error) {
	dec := xml.NewDecoder(r)

	// We expect one top-level element. Advance past the XML declaration if present.
	var rootElem xml.StartElement
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return node.Null, nil
		}
		if err != nil {
			return nil, &ParseError{Msg: fmt.Sprintf("xml: %s", err)}
		}
		if se, ok := tok.(xml.StartElement); ok {
			rootElem = se
			break
		}
	}

	child, err := decodeXMLElement(dec, rootElem, opts)
	if err != nil {
		return nil, err
	}

	// Wrap in an object keyed by the root element name.
	root := node.ObjectNode(1)
	root.Set(rootElem.Name.Local, child)
	return root, nil
}

// decodeXMLElement reads from dec, which has already consumed the StartElement se.
// Returns a Node representing the element's content.
func decodeXMLElement(dec *xml.Decoder, se xml.StartElement, opts DecodeOptions) (*node.Node, error) {
	obj := node.ObjectNode(len(se.Attr) + 4)

	// Add attributes as @-prefixed keys.
	for _, attr := range se.Attr {
		key := xmlAttrPrefix + attr.Name.Local
		obj.Set(key, node.StringNode(attr.Value))
	}

	var textBuf strings.Builder
	hasChildren := false

	for {
		tok, err := dec.Token()
		if err != nil {
			return nil, &ParseError{Msg: fmt.Sprintf("xml: %s", err)}
		}

		switch t := tok.(type) {
		case xml.StartElement:
			hasChildren = true
			child, err := decodeXMLElement(dec, t, opts)
			if err != nil {
				return nil, err
			}
			name := t.Name.Local

			// If the same element name appears multiple times, collect into array.
			existing, exists := obj.Fields[name]
			if exists {
				if existing.Kind == node.KindArray {
					existing.Append(child)
				} else {
					arr := node.ArrayNode(4)
					arr.Append(existing)
					arr.Append(child)
					// Replace key with array.
					obj.Fields[name] = arr
				}
			} else {
				obj.Set(name, child)
			}

		case xml.CharData:
			textBuf.Write(t)

		case xml.EndElement:
			text := strings.TrimSpace(textBuf.String())
			if text != "" {
				if hasChildren {
					obj.Set(xmlTextKey, node.StringNode(text))
				} else if len(obj.Keys) > 0 {
					// Has attributes but no children — store text alongside attrs.
					obj.Set(xmlTextKey, node.StringNode(text))
				} else {
					// Pure text node — return scalar.
					return node.StringNode(text), nil
				}
			}
			// If the element is empty and has no attributes, return null.
			if len(obj.Keys) == 0 {
				return node.Null, nil
			}
			return obj, nil

		case xml.Comment, xml.ProcInst, xml.Directive:
			// Ignore.
		}
	}
}

// Encode serialises n as XML into w.
// The Node must be a KindObject with a single key (the root element name).
// Keys starting with "@" become attributes; "#text" becomes element text.
func (c XMLCodec) Encode(w io.Writer, n *node.Node, opts EncodeOptions) error {
	if _, err := fmt.Fprintf(w, `<?xml version="1.0" encoding="UTF-8"?>`); err != nil {
		return err
	}

	if opts.Compact {
		return encodeXMLNode(w, n, "", "")
	}
	indentStr := indentString(opts.Indent)
	if opts.Indent == 0 {
		indentStr = "  "
	}
	return encodeXMLNode(w, n, "", indentStr)
}

func encodeXMLNode(w io.Writer, n *node.Node, elemName, indent string) error {
	if n == nil || n.Kind == node.KindNull {
		if elemName != "" {
			_, err := fmt.Fprintf(w, "<%s/>", elemName)
			return err
		}
		return nil
	}

	if elemName == "" {
		// Top-level dispatch.
		switch n.Kind {
		case node.KindObject:
			if len(n.Keys) == 1 {
				return encodeXMLNode(w, n.Fields[n.Keys[0]], n.Keys[0], indent)
			}
			// Multiple top-level keys: wrap in <root>.
			if err := encodeXMLObjectAsElement(w, xmlRootKey, n, indent, ""); err != nil {
				return err
			}
		case node.KindArray:
			for _, item := range n.Items {
				if err := encodeXMLNode(w, item, xmlRootKey, indent); err != nil {
					return err
				}
			}
		default:
			_, err := fmt.Fprintf(w, "<%s>%s</%s>", xmlRootKey, xmlEscapeText(nodeToXMLString(n)), xmlRootKey)
			return err
		}
		return nil
	}

	switch n.Kind {
	case node.KindObject:
		return encodeXMLObjectAsElement(w, elemName, n, indent, "")
	case node.KindArray:
		for _, item := range n.Items {
			if err := encodeXMLNode(w, item, elemName, indent); err != nil {
				return err
			}
		}
		return nil
	default:
		_, err := fmt.Fprintf(w, "<%s>%s</%s>", elemName, xmlEscapeText(nodeToXMLString(n)), elemName)
		return err
	}
}

func encodeXMLObjectAsElement(w io.Writer, elemName string, n *node.Node, indent, prefix string) error {
	// Separate attributes from child elements.
	var attrs []string
	var childKeys []string
	var textVal string

	for _, k := range n.Keys {
		if strings.HasPrefix(k, xmlAttrPrefix) {
			attrName := strings.TrimPrefix(k, xmlAttrPrefix)
			attrs = append(attrs, fmt.Sprintf(` %s="%s"`, attrName, xmlEscapeAttr(n.Fields[k].Str)))
		} else if k == xmlTextKey {
			textVal = n.Fields[k].Str
		} else {
			childKeys = append(childKeys, k)
		}
	}

	// Opening tag with attributes.
	tag := fmt.Sprintf("<%s%s>", elemName, strings.Join(attrs, ""))
	newPrefix := prefix + indent

	if textVal != "" && len(childKeys) == 0 {
		_, err := fmt.Fprintf(w, "%s%s%s</%s>",
			"\n"+prefix, tag, xmlEscapeText(textVal), elemName)
		return err
	}

	if len(childKeys) == 0 && textVal == "" {
		if len(attrs) > 0 {
			_, err := fmt.Fprintf(w, "\n%s<%s%s/>", prefix, elemName, strings.Join(attrs, ""))
			return err
		}
		_, err := fmt.Fprintf(w, "\n%s<%s/>", prefix, elemName)
		return err
	}

	if _, err := fmt.Fprintf(w, "\n%s%s", prefix, tag); err != nil {
		return err
	}

	for _, k := range childKeys {
		child := n.Fields[k]
		if err := encodeXMLNodeWithPrefix(w, child, k, indent, newPrefix); err != nil {
			return err
		}
	}

	if textVal != "" {
		if _, err := fmt.Fprintf(w, "\n%s%s", newPrefix, xmlEscapeText(textVal)); err != nil {
			return err
		}
	}

	_, err := fmt.Fprintf(w, "\n%s</%s>", prefix, elemName)
	return err
}

func encodeXMLNodeWithPrefix(w io.Writer, n *node.Node, elemName, indent, prefix string) error {
	if n.Kind == node.KindObject {
		return encodeXMLObjectAsElement(w, elemName, n, indent, prefix)
	}
	if n.Kind == node.KindArray {
		for _, item := range n.Items {
			if err := encodeXMLNodeWithPrefix(w, item, elemName, indent, prefix); err != nil {
				return err
			}
		}
		return nil
	}
	_, err := fmt.Fprintf(w, "\n%s<%s>%s</%s>", prefix, elemName, xmlEscapeText(nodeToXMLString(n)), elemName)
	return err
}

func nodeToXMLString(n *node.Node) string {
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

func xmlEscapeText(s string) string {
	var buf bytes.Buffer
	xml.EscapeText(&buf, []byte(s))
	return buf.String()
}

func xmlEscapeAttr(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, `"`, "&quot;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	return s
}
