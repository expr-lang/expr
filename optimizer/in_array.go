package optimizer

import (
	"reflect"

	. "github.com/expr-lang/expr/ast"
)

type inArray struct{}

func (*inArray) Visit(node *Node) {
	n, ok := (*node).(*BinaryNode)
	if !ok || n.Operator != "in" {
		return
	}
	array, ok := n.Right.(*ArrayNode)
	if !ok || len(array.Nodes) == 0 {
		return
	}

	// This optimization can only be performed when the left side has the exact
	// map key type (int or string), because runtime.In uses reflect.Map.MapIndex,
	// which panics if the lookup key is not assignable to the map's key type.
	switch n.Left.Type() {
	case integerType:
		for _, a := range array.Nodes {
			if _, ok := a.(*IntegerNode); !ok {
				return
			}
		}
		value := make(map[int]struct{}, len(array.Nodes))
		for _, a := range array.Nodes {
			value[a.(*IntegerNode).Value] = struct{}{}
		}
		m := &ConstantNode{Value: value}
		m.SetType(reflect.TypeOf(value))
		patchCopyType(node, &BinaryNode{
			Operator: n.Operator,
			Left:     n.Left,
			Right:    m,
		})

	case stringType:
		for _, a := range array.Nodes {
			if _, ok := a.(*StringNode); !ok {
				return
			}
		}
		value := make(map[string]struct{}, len(array.Nodes))
		for _, a := range array.Nodes {
			value[a.(*StringNode).Value] = struct{}{}
		}
		m := &ConstantNode{Value: value}
		m.SetType(reflect.TypeOf(value))
		patchCopyType(node, &BinaryNode{
			Operator: n.Operator,
			Left:     n.Left,
			Right:    m,
		})
	}
}
