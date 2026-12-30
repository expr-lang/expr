package compiler_test

import (
	"math"
	"testing"

	"github.com/expr-lang/expr"
	"github.com/expr-lang/expr/internal/testify/assert"
	"github.com/expr-lang/expr/internal/testify/require"
)

type constPoolItem struct {
	Bar int
}

func (constPoolItem) M() int { return 42 }

func TestCompile_constantPoolCollisions(t *testing.T) {
	t.Run("signed zero floats in map literals", func(t *testing.T) {
		for _, code := range []string{
			`{"a": -0.0, "b": 0.0}`,
			`{"a": 0.0, "b": -0.0}`,
		} {
			for _, opt := range []bool{true, false} {
				prog, err := expr.Compile(code, expr.Optimize(opt))
				require.NoError(t, err)
				out, err := expr.Run(prog, nil)
				require.NoError(t, err)
				m := out.(map[string]any)
				if code == `{"a": -0.0, "b": 0.0}` {
					assert.True(t, math.Signbit(m["a"].(float64)), "a should be -0, opt=%v", opt)
					assert.False(t, math.Signbit(m["b"].(float64)), "b should be +0, opt=%v", opt)
				} else {
					assert.False(t, math.Signbit(m["a"].(float64)), "a should be +0, opt=%v", opt)
					assert.True(t, math.Signbit(m["b"].(float64)), "b should be -0, opt=%v", opt)
				}
			}
		}

		prog, err := expr.Compile(`1.0 / {"a": 0.0, "b": -0.0}.b`)
		require.NoError(t, err)
		out, err := expr.Run(prog, nil)
		require.NoError(t, err)
		assert.True(t, math.IsInf(out.(float64), -1), "1.0 / -0.0 should be -Inf, got %v", out)
	})

	t.Run("string literals must not share constants pool slots with field and method descriptors", func(t *testing.T) {
		env := map[string]any{"x": constPoolItem{Bar: 7}}
		for _, tt := range []struct {
			code string
			want []any
		}{
			{`[x.Bar, "&{[0] [Bar]}"]`, []any{7, "&{[0] [Bar]}"}},
			{`["&{[0] [Bar]}", x.Bar]`, []any{"&{[0] [Bar]}", 7}},
			{`["&{0 M}", x.M()]`, []any{"&{0 M}", 42}},
		} {
			for _, opt := range []bool{true, false} {
				prog, err := expr.Compile(tt.code, expr.Env(env), expr.Optimize(opt))
				require.NoError(t, err)
				out, err := expr.Run(prog, env)
				require.NoError(t, err)
				assert.Equal(t, tt.want, out, "opt=%v", opt)
			}
		}
	})
}
