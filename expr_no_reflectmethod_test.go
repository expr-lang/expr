//go:build expr_noreflectmethod

package expr_test

import (
	"errors"
	"testing"

	"github.com/expr-lang/expr"
	"github.com/expr-lang/expr/internal/noreflect"
	"github.com/expr-lang/expr/internal/testify/assert"
	"github.com/expr-lang/expr/internal/testify/require"
)

func TestEval_noreflectmethod(t *testing.T) {
	_, err := expr.Eval("1 + 2", nil)
	if !errors.Is(err, noreflect.ErrEval) {
		t.Fatalf("expected noreflect.ErrEval, got %v", err)
	}

	program, err := expr.Compile("a + 2", expr.Env(map[string]int{"a": 1}))
	require.NoError(t, err)
	out, err := expr.Run(program, map[string]int{"a": 1})
	require.NoError(t, err)
	assert.Equal(t, 3, out)
}
