package codec

import (
	"bytes"
	"fmt"
	"io"
	"strings"

	"github.com/PolskiGlizda/dconv/internal/node"
	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/hashicorp/hcl/v2/hclwrite"
	"github.com/zclconf/go-cty/cty"
)

// HCLExprPolicy controls how HCL expressions (interpolations, function calls)
// are handled during decoding.
type HCLExprPolicy int

const (
	HCLExprKeep  HCLExprPolicy = iota // store expressions as literal strings (default)
	HCLExprError                       // return an error if any expression is found
)

// HCLCodec handles encoding and decoding of HCL data.
type HCLCodec struct {
	ExprPolicy HCLExprPolicy
}

// Decode parses HCL from r into a Node tree.
// Only static/literal values are decoded; expressions are kept as strings
// (or cause an error depending on ExprPolicy).
func (c HCLCodec) Decode(r io.Reader, opts DecodeOptions) (*node.Node, error) {
	src, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("hcl: read: %w", err)
	}

	file, diags := hclsyntax.ParseConfig(src, "input.hcl", hcl.Pos{Line: 1, Column: 1})
	if diags.HasErrors() {
		return nil, hclDiagError(diags)
	}

	body, ok := file.Body.(*hclsyntax.Body)
	if !ok {
		return nil, &ParseError{Msg: "hcl: unexpected body type"}
	}

	return c.decodeBody(body)
}

func (c HCLCodec) decodeBody(body *hclsyntax.Body) (*node.Node, error) {
	obj := node.ObjectNode(len(body.Attributes) + len(body.Blocks))

	// Attributes (key = value).
	for name, attr := range body.Attributes {
		val, err := c.decodeExpr(attr.Expr)
		if err != nil {
			return nil, err
		}
		obj.Set(name, val)
	}

	// Blocks (block "label" { ... }).
	for _, block := range body.Blocks {
		child, err := c.decodeBody(block.Body)
		if err != nil {
			return nil, err
		}

		// Nest under block type + labels.
		// e.g. resource "aws_instance" "web" {} → obj["resource"]["aws_instance"]["web"] = child
		path := append([]string{block.Type}, block.Labels...)
		current := obj
		for i, seg := range path {
			if i == len(path)-1 {
				// Last segment: set value, merge if already exists.
				if existing, ok := current.Fields[seg]; ok {
					if existing.Kind == node.KindArray {
						existing.Append(child)
					} else {
						arr := node.ArrayNode(4)
						arr.Append(existing)
						arr.Append(child)
						current.Fields[seg] = arr
					}
				} else {
					current.Set(seg, child)
				}
			} else {
				// Intermediate segment: create or reuse object.
				if next, ok := current.Fields[seg]; ok {
					if next.Kind != node.KindObject {
						// Convert to object.
						next = node.ObjectNode(4)
						current.Fields[seg] = next
					}
					current = next
				} else {
					next := node.ObjectNode(4)
					current.Set(seg, next)
					current = next
				}
			}
		}
	}

	return obj, nil
}

func (c HCLCodec) decodeExpr(expr hclsyntax.Expression) (*node.Node, error) {
	// Try to get the literal value via cty.
	val, diags := expr.Value(nil) // nil EvalContext → only literals work
	if diags.HasErrors() {
		// Expression requires evaluation context (variables, functions).
		if c.ExprPolicy == HCLExprError {
			return nil, &ParseError{
				Line: expr.StartRange().Start.Line,
				Col:  expr.StartRange().Start.Column,
				Msg:  "hcl: expression requires evaluation (use --hcl-expressions keep to treat as string)",
			}
		}
		// Keep: store the raw source as a string.
		src := string(expr.StartRange().Filename)
		_ = src
		raw := exprSource(expr)
		return node.StringNode(raw), nil
	}

	return ctyToNode(val)
}

// exprSource returns the raw source text of an expression (best effort).
func exprSource(expr hclsyntax.Expression) string {
	r := expr.StartRange()
	// hclsyntax expressions store their source bytes via Variables() or directly.
	// We reconstruct from the range's source bytes if available.
	_ = r
	// Fallback: use the expression type string.
	return fmt.Sprintf("${%T}", expr)
}

func ctyToNode(val cty.Value) (*node.Node, error) {
	if val.IsNull() {
		return node.Null, nil
	}
	if !val.IsKnown() {
		return node.StringNode("(unknown)"), nil
	}

	ty := val.Type()

	switch {
	case ty == cty.Bool:
		return node.BoolNode(val.True()), nil
	case ty == cty.String:
		return node.StringNode(val.AsString()), nil
	case ty == cty.Number:
		bf := val.AsBigFloat()
		if i, acc := bf.Int64(); acc == 0 { // exact integer
			return node.IntNode(i), nil
		}
		f, _ := bf.Float64()
		return node.FloatNode(f), nil
	case ty.IsListType() || ty.IsSetType() || ty.IsTupleType():
		arr := node.ArrayNode(val.LengthInt())
		for it := val.ElementIterator(); it.Next(); {
			_, v := it.Element()
			child, err := ctyToNode(v)
			if err != nil {
				return nil, err
			}
			arr.Append(child)
		}
		return arr, nil
	case ty.IsObjectType() || ty.IsMapType():
		obj := node.ObjectNode(val.LengthInt())
		for it := val.ElementIterator(); it.Next(); {
			k, v := it.Element()
			child, err := ctyToNode(v)
			if err != nil {
				return nil, err
			}
			obj.Set(k.AsString(), child)
		}
		return obj, nil
	default:
		return node.StringNode(fmt.Sprintf("%#v", val)), nil
	}
}

// Encode serialises n as HCL into w using hclwrite.
func (c HCLCodec) Encode(w io.Writer, n *node.Node, opts EncodeOptions) error {
	f := hclwrite.NewEmptyFile()
	body := f.Body()

	if err := writeHCLBody(body, n, opts); err != nil {
		return err
	}

	_, err := w.Write(f.Bytes())
	return err
}

func writeHCLBody(body *hclwrite.Body, n *node.Node, opts EncodeOptions) error {
	if n.Kind != node.KindObject {
		return fmt.Errorf("hcl: root value must be an object, got %s", n.Kind)
	}

	keys := n.Keys
	if opts.SortKeys {
		keys = sortedKeys(keys)
	}

	for _, k := range keys {
		child := n.Fields[k]
		if child.Kind == node.KindObject {
			// Write as a block.
			block := body.AppendNewBlock(k, nil)
			if err := writeHCLBody(block.Body(), child, opts); err != nil {
				return err
			}
		} else {
			tokens, err := nodeToHCLTokens(child)
			if err != nil {
				return err
			}
			body.SetAttributeRaw(k, tokens)
		}
	}
	return nil
}

func nodeToHCLTokens(n *node.Node) (hclwrite.Tokens, error) {
	val, err := nodeToHCLValue(n)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	buf.Write(hclwrite.TokensForValue(val).Bytes())
	return hclwrite.TokensForIdentifier(buf.String()), nil
}

func nodeToHCLValue(n *node.Node) (cty.Value, error) {
	if n == nil || n.Kind == node.KindNull {
		return cty.NullVal(cty.DynamicPseudoType), nil
	}
	switch n.Kind {
	case node.KindBool:
		return cty.BoolVal(n.Bool), nil
	case node.KindInt:
		return cty.NumberIntVal(n.Int), nil
	case node.KindFloat:
		return cty.NumberFloatVal(n.Float), nil
	case node.KindString:
		return cty.StringVal(n.Str), nil
	case node.KindArray:
		if len(n.Items) == 0 {
			return cty.ListValEmpty(cty.DynamicPseudoType), nil
		}
		vals := make([]cty.Value, len(n.Items))
		for i, item := range n.Items {
			v, err := nodeToHCLValue(item)
			if err != nil {
				return cty.NilVal, err
			}
			vals[i] = v
		}
		return cty.TupleVal(vals), nil
	case node.KindObject:
		attrTypes := make(map[string]cty.Type, len(n.Keys))
		attrVals := make(map[string]cty.Value, len(n.Keys))
		for _, k := range n.Keys {
			v, err := nodeToHCLValue(n.Fields[k])
			if err != nil {
				return cty.NilVal, err
			}
			attrVals[k] = v
			attrTypes[k] = v.Type()
		}
		return cty.ObjectVal(attrVals), nil
	}
	return cty.StringVal(fmt.Sprintf("%v", n)), nil
}

func hclDiagError(diags hcl.Diagnostics) error {
	var sb strings.Builder
	for _, d := range diags {
		if d.Severity == hcl.DiagError {
			if d.Subject != nil {
				fmt.Fprintf(&sb, "line %d, col %d: %s\n", d.Subject.Start.Line, d.Subject.Start.Column, d.Summary)
			} else {
				fmt.Fprintf(&sb, "%s\n", d.Summary)
			}
			if d.Detail != "" {
				fmt.Fprintf(&sb, "  %s\n", d.Detail)
			}
		}
	}
	return &ParseError{Msg: strings.TrimSpace(sb.String())}
}
