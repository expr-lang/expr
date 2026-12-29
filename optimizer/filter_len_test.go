package optimizer_test

import (
	"testing"

	"github.com/expr-lang/expr"
	"github.com/expr-lang/expr/internal/testify/assert"
	"github.com/expr-lang/expr/internal/testify/require"
)

func TestOptimize_filter_len_with_map_runtime_parity(t *testing.T) {
	t.Run("runtime error is not dropped", func(t *testing.T) {
		env := map[string]any{"a": []int{0, 1, 2}}
		code := `len(map(filter(a, # > 0), 1 % (# - 1)))`

		unopt, err := expr.Compile(code, expr.Env(env), expr.Optimize(false))
		require.NoError(t, err)
		_, unoptErr := expr.Run(unopt, env)
		require.Error(t, unoptErr)

		opt, err := expr.Compile(code, expr.Env(env), expr.Optimize(true))
		require.NoError(t, err)
		_, optErr := expr.Run(opt, env)
		require.Error(t, optErr)
	})

	t.Run("map expression runs for each match", func(t *testing.T) {
		var seen []int
		env := map[string]any{
			"a": []int{0, 1, 2},
			"record": func(x int) int {
				seen = append(seen, x)
				return x * 2
			},
		}
		code := `len(map(filter(a, # > 0), record(#)))`

		unopt, err := expr.Compile(code, expr.Env(env), expr.Optimize(false))
		require.NoError(t, err)
		want, err := expr.Run(unopt, env)
		require.NoError(t, err)
		wantSeen := append([]int(nil), seen...)

		assert.Equal(t, 2, want)
		assert.Equal(t, []int{1, 2}, wantSeen)

		seen = nil
		opt, err := expr.Compile(code, expr.Env(env), expr.Optimize(true))
		require.NoError(t, err)
		got, err := expr.Run(opt, env)
		require.NoError(t, err)

		assert.Equal(t, want, got)
		assert.Equal(t, wantSeen, seen)
	})
}
