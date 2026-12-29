package optimizer

import (
	"reflect"

	. "github.com/expr-lang/expr/ast"
	"github.com/expr-lang/expr/vm/runtime"
)

// inRange replaces a constant range on the right side of "in" with its bounds,
// so the range isn't allocated. The left side is still evaluated once.
type inRange struct{}

func (*inRange) Visit(node *Node) {
	switch n := (*node).(type) {
	case *BinaryNode:
		if n.Operator == "in" {
			t := n.Left.Type()
			if t == nil {
				return
			}
			if t.Kind() != reflect.Int {
				return
			}
			if rangeOp, ok := n.Right.(*BinaryNode); ok && rangeOp.Operator == ".." {
				if from, ok := rangeOp.Left.(*IntegerNode); ok {
					if to, ok := rangeOp.Right.(*IntegerNode); ok {
						value := runtime.IntRange{Min: from.Value, Max: to.Value}
						bounds := &ConstantNode{Value: value}
						bounds.SetType(reflect.TypeOf(value))
						patchCopyType(node, &BinaryNode{
							Operator: n.Operator,
							Left:     n.Left,
							Right:    bounds,
						})
					}
				}
			}
		}
	}
}
