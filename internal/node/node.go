// Package node defines the universal intermediate representation used
// by all format codecs. Using a typed Node tree instead of interface{}
// preserves the JSON integer/float/null distinction across round-trips.
package node

import "fmt"

// Kind identifies the concrete value type of a Node.
type Kind uint8

const (
	KindNull   Kind = iota
	KindBool
	KindInt    // 64-bit signed integer
	KindFloat  // IEEE 754 float64
	KindString
	KindArray
	KindObject // ordered map — preserves insertion order, supports sort
)

// String returns a human-readable name for the Kind.
func (k Kind) String() string {
	switch k {
	case KindNull:
		return "null"
	case KindBool:
		return "bool"
	case KindInt:
		return "int"
	case KindFloat:
		return "float"
	case KindString:
		return "string"
	case KindArray:
		return "array"
	case KindObject:
		return "object"
	default:
		return fmt.Sprintf("kind(%d)", k)
	}
}

// Node is the universal intermediate representation for all format codecs.
// Exactly one value field is meaningful, determined by Kind.
type Node struct {
	Kind Kind

	// Scalar values
	Bool  bool
	Int   int64
	Float float64
	Str   string

	// KindArray
	Items []*Node

	// KindObject — Keys preserves insertion order; Fields maps key to child.
	Keys   []string
	Fields map[string]*Node
}

// Null is a ready-made null node. It is immutable; treat it as a constant.
var Null = &Node{Kind: KindNull}

// BoolNode creates a boolean node.
func BoolNode(v bool) *Node { return &Node{Kind: KindBool, Bool: v} }

// IntNode creates an integer node.
func IntNode(v int64) *Node { return &Node{Kind: KindInt, Int: v} }

// FloatNode creates a float node.
func FloatNode(v float64) *Node { return &Node{Kind: KindFloat, Float: v} }

// StringNode creates a string node.
func StringNode(v string) *Node { return &Node{Kind: KindString, Str: v} }

// ArrayNode creates an empty array node, optionally pre-allocated.
func ArrayNode(capacity int) *Node {
	return &Node{Kind: KindArray, Items: make([]*Node, 0, capacity)}
}

// ObjectNode creates an empty object node, optionally pre-allocated.
func ObjectNode(capacity int) *Node {
	return &Node{
		Kind:   KindObject,
		Keys:   make([]string, 0, capacity),
		Fields: make(map[string]*Node, capacity),
	}
}

// Set adds or replaces a key in an object node.
// Panics if n is not KindObject.
func (n *Node) Set(key string, value *Node) {
	if n.Kind != KindObject {
		panic("node.Set called on non-object node")
	}
	if _, exists := n.Fields[key]; !exists {
		n.Keys = append(n.Keys, key)
	}
	n.Fields[key] = value
}

// Append adds an element to an array node.
// Panics if n is not KindArray.
func (n *Node) Append(child *Node) {
	if n.Kind != KindArray {
		panic("node.Append called on non-array node")
	}
	n.Items = append(n.Items, child)
}

// DeepClone returns a deep copy of the node tree.
func (n *Node) DeepClone() *Node {
	if n == nil {
		return nil
	}
	clone := &Node{
		Kind:  n.Kind,
		Bool:  n.Bool,
		Int:   n.Int,
		Float: n.Float,
		Str:   n.Str,
	}
	if n.Items != nil {
		clone.Items = make([]*Node, len(n.Items))
		for i, item := range n.Items {
			clone.Items[i] = item.DeepClone()
		}
	}
	if n.Fields != nil {
		clone.Keys = make([]string, len(n.Keys))
		copy(clone.Keys, n.Keys)
		clone.Fields = make(map[string]*Node, len(n.Fields))
		for k, v := range n.Fields {
			clone.Fields[k] = v.DeepClone()
		}
	}
	return clone
}
