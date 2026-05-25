package node_test

import (
	"testing"

	"github.com/PolskiGlizda/dconv/internal/node"
)

// ── Kind.String ───────────────────────────────────────────────────────────────

func TestKind_String(t *testing.T) {
	cases := []struct {
		k    node.Kind
		want string
	}{
		{node.KindNull, "null"},
		{node.KindBool, "bool"},
		{node.KindInt, "int"},
		{node.KindFloat, "float"},
		{node.KindString, "string"},
		{node.KindArray, "array"},
		{node.KindObject, "object"},
	}
	for _, tc := range cases {
		if got := tc.k.String(); got != tc.want {
			t.Errorf("Kind(%d).String() = %q, want %q", tc.k, got, tc.want)
		}
	}
}

func TestKind_String_Unknown(t *testing.T) {
	k := node.Kind(99)
	s := k.String()
	if s == "" {
		t.Error("unknown Kind.String() should not be empty")
	}
}

// ── Constructors ──────────────────────────────────────────────────────────────

func TestNull(t *testing.T) {
	if node.Null == nil {
		t.Fatal("node.Null is nil")
	}
	if node.Null.Kind != node.KindNull {
		t.Errorf("node.Null.Kind = %s, want null", node.Null.Kind)
	}
}

func TestBoolNode(t *testing.T) {
	tr := node.BoolNode(true)
	if tr.Kind != node.KindBool || !tr.Bool {
		t.Errorf("BoolNode(true): Kind=%s Bool=%v", tr.Kind, tr.Bool)
	}
	fa := node.BoolNode(false)
	if fa.Kind != node.KindBool || fa.Bool {
		t.Errorf("BoolNode(false): Kind=%s Bool=%v", fa.Kind, fa.Bool)
	}
}

func TestIntNode(t *testing.T) {
	cases := []int64{0, 1, -1, 9223372036854775807, -9223372036854775808}
	for _, v := range cases {
		n := node.IntNode(v)
		if n.Kind != node.KindInt {
			t.Errorf("IntNode(%d).Kind = %s, want int", v, n.Kind)
		}
		if n.Int != v {
			t.Errorf("IntNode(%d).Int = %d", v, n.Int)
		}
	}
}

func TestFloatNode(t *testing.T) {
	n := node.FloatNode(3.14)
	if n.Kind != node.KindFloat {
		t.Errorf("FloatNode(3.14).Kind = %s, want float", n.Kind)
	}
	if n.Float != 3.14 {
		t.Errorf("FloatNode(3.14).Float = %v", n.Float)
	}
	// Zero float should still be KindFloat, not KindInt.
	z := node.FloatNode(0.0)
	if z.Kind != node.KindFloat {
		t.Errorf("FloatNode(0.0).Kind = %s, want float", z.Kind)
	}
}

func TestStringNode(t *testing.T) {
	n := node.StringNode("hello")
	if n.Kind != node.KindString || n.Str != "hello" {
		t.Errorf("StringNode: Kind=%s Str=%q", n.Kind, n.Str)
	}
	empty := node.StringNode("")
	if empty.Kind != node.KindString || empty.Str != "" {
		t.Errorf("StringNode empty: Kind=%s Str=%q", empty.Kind, empty.Str)
	}
}

func TestArrayNode(t *testing.T) {
	a := node.ArrayNode(4)
	if a.Kind != node.KindArray {
		t.Errorf("ArrayNode.Kind = %s, want array", a.Kind)
	}
	if len(a.Items) != 0 {
		t.Errorf("new ArrayNode should have 0 items, got %d", len(a.Items))
	}
}

func TestObjectNode(t *testing.T) {
	o := node.ObjectNode(2)
	if o.Kind != node.KindObject {
		t.Errorf("ObjectNode.Kind = %s, want object", o.Kind)
	}
	if o.Keys == nil || o.Fields == nil {
		t.Error("ObjectNode: Keys and Fields must be initialized")
	}
	if len(o.Keys) != 0 || len(o.Fields) != 0 {
		t.Errorf("new ObjectNode should be empty; Keys=%v Fields=%v", o.Keys, o.Fields)
	}
}

// ── Set ───────────────────────────────────────────────────────────────────────

func TestSet_AddKey(t *testing.T) {
	o := node.ObjectNode(2)
	o.Set("a", node.IntNode(1))
	o.Set("b", node.IntNode(2))

	if len(o.Keys) != 2 {
		t.Fatalf("expected 2 keys, got %d", len(o.Keys))
	}
	if o.Keys[0] != "a" || o.Keys[1] != "b" {
		t.Errorf("key order: got %v, want [a b]", o.Keys)
	}
	if o.Fields["a"].Int != 1 || o.Fields["b"].Int != 2 {
		t.Error("field values incorrect")
	}
}

func TestSet_ReplaceKey_DoesNotDuplicateKeys(t *testing.T) {
	o := node.ObjectNode(1)
	o.Set("x", node.IntNode(1))
	o.Set("x", node.IntNode(99)) // replace

	if len(o.Keys) != 1 {
		t.Errorf("replacing a key should not grow Keys; got %v", o.Keys)
	}
	if o.Fields["x"].Int != 99 {
		t.Errorf("replaced value should be 99, got %d", o.Fields["x"].Int)
	}
}

func TestSet_PanicsOnNonObject(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Error("Set on non-object should panic")
		}
	}()
	a := node.ArrayNode(0)
	a.Set("key", node.Null) // should panic
}

// ── Append ────────────────────────────────────────────────────────────────────

func TestAppend_AddsItems(t *testing.T) {
	a := node.ArrayNode(0)
	a.Append(node.IntNode(1))
	a.Append(node.IntNode(2))
	a.Append(node.IntNode(3))

	if len(a.Items) != 3 {
		t.Fatalf("expected 3 items, got %d", len(a.Items))
	}
	if a.Items[0].Int != 1 || a.Items[1].Int != 2 || a.Items[2].Int != 3 {
		t.Error("item values incorrect")
	}
}

func TestAppend_PanicsOnNonArray(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Error("Append on non-array should panic")
		}
	}()
	o := node.ObjectNode(0)
	o.Append(node.Null) // should panic
}

// ── DeepClone ─────────────────────────────────────────────────────────────────

func TestDeepClone_Nil(t *testing.T) {
	var n *node.Node
	if n.DeepClone() != nil {
		t.Error("DeepClone(nil) should return nil")
	}
}

func TestDeepClone_Scalar(t *testing.T) {
	cases := []*node.Node{
		node.Null,
		node.BoolNode(true),
		node.IntNode(42),
		node.FloatNode(2.71),
		node.StringNode("hello"),
	}
	for _, n := range cases {
		c := n.DeepClone()
		if c == n {
			t.Errorf("DeepClone should return a new pointer for %s", n.Kind)
		}
		if c.Kind != n.Kind {
			t.Errorf("clone Kind mismatch: got %s, want %s", c.Kind, n.Kind)
		}
	}
}

func TestDeepClone_Object_Independence(t *testing.T) {
	orig := node.ObjectNode(2)
	orig.Set("x", node.IntNode(1))
	orig.Set("y", node.IntNode(2))

	clone := orig.DeepClone()

	// Adding a key to clone must not affect original.
	clone.Set("z", node.IntNode(3))
	if _, ok := orig.Fields["z"]; ok {
		t.Error("adding key to clone should not affect original")
	}

	// Mutating a value in clone must not affect original.
	clone.Fields["x"].Int = 999
	if orig.Fields["x"].Int == 999 {
		t.Error("mutating clone field should not affect original")
	}
}

func TestDeepClone_Array_Independence(t *testing.T) {
	orig := node.ArrayNode(2)
	orig.Append(node.StringNode("a"))
	orig.Append(node.StringNode("b"))

	clone := orig.DeepClone()
	clone.Items[0].Str = "CHANGED"

	if orig.Items[0].Str == "CHANGED" {
		t.Error("mutating clone item should not affect original array")
	}
}

func TestDeepClone_Nested(t *testing.T) {
	inner := node.ObjectNode(1)
	inner.Set("deep", node.StringNode("value"))

	outer := node.ObjectNode(1)
	outer.Set("inner", inner)

	clone := outer.DeepClone()
	clone.Fields["inner"].Fields["deep"].Str = "MUTATED"

	if outer.Fields["inner"].Fields["deep"].Str == "MUTATED" {
		t.Error("deep clone should fully isolate nested nodes")
	}
}
