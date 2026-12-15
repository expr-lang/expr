package optimizer_test

import (
	"reflect"
	"testing"

	"github.com/expr-lang/expr"
	"github.com/expr-lang/expr/ast"
	"github.com/expr-lang/expr/checker"
	"github.com/expr-lang/expr/conf"
	"github.com/expr-lang/expr/internal/testify/assert"
	"github.com/expr-lang/expr/internal/testify/require"
	"github.com/expr-lang/expr/optimizer"
	"github.com/expr-lang/expr/parser"
)

func TestOptimize_in_array_string(t *testing.T) {
	config := conf.New(map[string]string{"v": ""})

	tree, err := parser.Parse(`v in ["a", "b", "c"]`)
	require.NoError(t, err)

	_, err = checker.Check(tree, config)
	require.NoError(t, err)

	err = optimizer.Optimize(&tree.Node, nil)
	require.NoError(t, err)

	expected := &ast.BinaryNode{
		Operator: "in",
		Left:     &ast.IdentifierNode{Value: "v"},
		Right:    &ast.ConstantNode{Value: map[string]struct{}{"a": {}, "b": {}, "c": {}}},
	}

	assert.Equal(t, ast.Dump(expected), ast.Dump(tree.Node))
}

func TestOptimize_in_array_non_exact_left_type(t *testing.T) {
	type myInt int
	type myString string

	tests := []struct {
		name     string
		code     string
		leftType reflect.Type
		want     []any
	}{
		{
			name:     "untyped string array",
			code:     `v in ["a", "b"]`,
			leftType: nil,
			want:     []any{"a", "b"},
		},
		{
			name:     "any string array",
			code:     `v in ["a", "b"]`,
			leftType: reflect.TypeOf((*any)(nil)).Elem(),
			want:     []any{"a", "b"},
		},
		{
			name:     "defined string type",
			code:     `v in ["a", "b"]`,
			leftType: reflect.TypeOf(myString("")),
			want:     []any{"a", "b"},
		},
		{
			name:     "defined int type",
			code:     `v in [1, 2]`,
			leftType: reflect.TypeOf(myInt(0)),
			want:     []any{1, 2},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tree, err := parser.Parse(tt.code)
			require.NoError(t, err)

			bin := tree.Node.(*ast.BinaryNode)
			bin.Left.SetType(tt.leftType)

			err = optimizer.Optimize(&tree.Node, nil)
			require.NoError(t, err)

			expected := &ast.BinaryNode{
				Operator: "in",
				Left:     &ast.IdentifierNode{Value: "v"},
				Right:    &ast.ConstantNode{Value: tt.want},
			}

			assert.Equal(t, ast.Dump(expected), ast.Dump(tree.Node))
		})
	}
}

func TestOptimize_in_array_string_eval(t *testing.T) {
	aVal := "a"
	type nested struct {
		S string
		I int
	}
	type envStruct struct {
		X      any
		S      *string
		M      map[string]any
		P      *nested
		ArrStr []string
		ArrInt []int
		Cond   bool
		Str    string
	}

	tests := []struct {
		name string
		code string
		env  any
		want bool
	}{
		{
			name: "nil literal in empty-string array",
			code: `nil in ["", "a"]`,
			env:  nil,
			want: false,
		},
		{
			name: "first of empty array in empty-string array",
			code: `first([]) in ["", "a"]`,
			env:  nil,
			want: false,
		},
		{
			name: "get missing key in empty-string array",
			code: `get({}, "k") in ["", "a"]`,
			env:  nil,
			want: false,
		},
		{
			name: "any holding nil in empty-string array",
			code: `X in ["", "a"]`,
			env:  envStruct{X: nil},
			want: false,
		},
		{
			name: "any holding int in string array",
			code: `X in ["a", "b"]`,
			env:  envStruct{X: 42},
			want: false,
		},
		{
			name: "any holding matching string in string array",
			code: `X in ["a", "b"]`,
			env:  envStruct{X: "a"},
			want: true,
		},
		{
			name: "map[string]any missing key in empty-string array",
			code: `M["missing"] in ["", "a"]`,
			env:  envStruct{M: map[string]any{}},
			want: false,
		},
		{
			name: "map[string]any non-string value in string array",
			code: `M["num"] in ["a", "b"]`,
			env:  envStruct{M: map[string]any{"num": 123}},
			want: false,
		},
		{
			name: "nil string pointer in empty-string array",
			code: `S in ["", "a"]`,
			env:  envStruct{S: nil},
			want: false,
		},
		{
			name: "non-nil string pointer in string array",
			code: `S in ["", "a"]`,
			env:  envStruct{S: &aVal},
			want: true,
		},
		{
			name: "ternary returns int64 from any",
			code: `(Cond ? 1 : X) in [1, 2]`,
			env:  envStruct{X: int64(2)},
			want: true,
		},
		{
			name: "identifier bound to a dynamic ternary",
			code: `let v = Cond ? 1 : X; v in [1, 2]`,
			env:  envStruct{X: int64(2)},
			want: true,
		},
		{
			name: "ternary returns float from map",
			code: `(Cond ? 1 : M.k) in [1, 2]`,
			env:  envStruct{M: map[string]any{"k": 2.0}},
			want: true,
		},
		{
			name: "ternary returns int for string array",
			code: `(Cond ? "a" : X) in ["a", "b"]`,
			env:  envStruct{X: 42},
			want: false,
		},
		{
			name: "max returns fractional float",
			code: `max(1, 2.5) in [1, 2]`,
			want: false,
		},
		{
			name: "min returns integral float",
			code: `min(3, 2.0) in [1, 2]`,
			want: true,
		},
		{
			name: "ternary nil branch in empty-string array",
			code: `(Cond ? Str : nil) in ["", "a"]`,
			env:  envStruct{Cond: false, Str: "a"},
			want: false,
		},
		{
			name: "optional chaining nil string in empty-string array",
			code: `P?.S in ["", "a"]`,
			env:  envStruct{P: nil},
			want: false,
		},
		{
			name: "optional chaining nil int in zero-int array",
			code: `P?.I in [0, 1]`,
			env:  envStruct{P: nil},
			want: false,
		},
		{
			name: "first of empty string slice in empty-string array",
			code: `first(ArrStr) in ["", "a"]`,
			env:  envStruct{ArrStr: []string{}},
			want: false,
		},
		{
			name: "first of empty int slice in zero-int array",
			code: `first(ArrInt) in [0, 1]`,
			env:  envStruct{ArrInt: []int{}},
			want: false,
		},
		{
			name: "typed string match",
			code: `Str in ["a", "b"]`,
			env:  envStruct{Str: "a"},
			want: true,
		},
		{
			name: "typed string miss",
			code: `Str in ["a", "b"]`,
			env:  envStruct{Str: "c"},
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var opts []expr.Option
			if tt.env != nil {
				opts = append(opts, expr.Env(tt.env))
			}

			program, err := expr.Compile(tt.code, opts...)
			require.NoError(t, err)

			out, err := expr.Run(program, tt.env)
			require.NoError(t, err)
			assert.Equal(t, tt.want, out)

			unoptimized, err := expr.Compile(tt.code, append(opts, expr.Optimize(false))...)
			require.NoError(t, err)

			want, err := expr.Run(unoptimized, tt.env)
			require.NoError(t, err)
			assert.Equal(t, want, out)
		})
	}

	t.Run("no-env dynamic lookup with non-string value", func(t *testing.T) {
		program, err := expr.Compile(`x in ["a", "b"]`)
		require.NoError(t, err)

		out, err := expr.Run(program, map[string]any{"x": 42})
		require.NoError(t, err)
		assert.Equal(t, false, out)

		out, err = expr.Run(program, map[string]any{"x": "b"})
		require.NoError(t, err)
		assert.Equal(t, true, out)
	})
}
