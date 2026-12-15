package optimizer

import (
	"reflect"

	. "github.com/expr-lang/expr/ast"
	"github.com/expr-lang/expr/internal/literals"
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

	// Build a set only when the checker predicts an exact key match.
	// The runtime value can still differ, e.g. for a conditional with an any branch.
	switch n.Left.Type() {
	case integerType:
		for _, a := range array.Nodes {
			if _, ok := a.(*IntegerNode); !ok {
				return
			}
		}
		value := make(literals.Set[int], len(array.Nodes))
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
		value := make(literals.Set[string], len(array.Nodes))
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
