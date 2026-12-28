package issue_test

import (
	"math"
	"reflect"
	"strconv"
	"testing"

	"github.com/expr-lang/expr"
	"github.com/expr-lang/expr/internal/testify/require"
	"github.com/expr-lang/expr/vm/runtime"
)

// int64 arithmetic is widened only where int is 32 bits. On amd64 the
// result stays int, matching master.
func int64Arith(v int64) any {
	if strconv.IntSize == 32 {
		return v
	}
	return int(v)
}

type callEnv struct {
	I64   int64
	Any   any
	I     int
	J     int
	FnInt func(int) int
	MI    map[int]string
}

func TestIssue804(t *testing.T) {
	env := callEnv{
		I64:   int64(math.MaxInt32) + 1,
		Any:   int64(math.MaxInt32) + 1,
		I:     20,
		J:     22,
		FnInt: func(x int) int { return x },
		MI:    map[int]string{1: "one"},
	}
	wide := int64(1) << 32

	t.Run("values", func(t *testing.T) {
		tests := []struct {
			expr string
			want any
			env  any
		}{
			{"I64 + 0", int64Arith(int64(math.MaxInt32) + 1), env},
			{"I64 + 1", int64Arith(int64(math.MaxInt32) + 2), env},
			{"I64 * 2", int64Arith((int64(math.MaxInt32) + 1) * 2), env},
			{"I64 % 3", int64Arith((int64(math.MaxInt32) + 1) % 3), env},
			{"I64 > 0", true, env},
			{"I + J", 42, env},
			{"1 + 2", 3, env},
			{"8 % 3", 2, env},
		}
		for _, tt := range tests {
			t.Run(tt.expr, func(t *testing.T) {
				got, err := expr.Eval(tt.expr, tt.env)
				require.NoError(t, err)
				require.Equal(t, tt.want, got)
			})
		}
	})

	t.Run("wide equality", func(t *testing.T) {
		got, err := expr.Eval("W == 0", map[string]any{"W": wide})
		require.NoError(t, err)
		require.Equal(t, false, got)
	})

	t.Run("checker matches runtime", func(t *testing.T) {
		for _, code := range []string{"I64 + 0", "I64 - 1", "I64 * 2", "I64 % 3", "I + J", "1 + 2", "I64 > 0"} {
			program, err := expr.Compile(code, expr.Env(env))
			require.NoError(t, err)
			got, err := expr.Run(program, env)
			require.NoError(t, err)
			require.Equal(t, program.Node().Type(), reflect.TypeOf(got))
		}
	})
}

func TestIssue804_funcAndMap(t *testing.T) {
	env := callEnv{
		I64:   int64(math.MaxInt32) + 1,
		FnInt: func(x int) int { return x },
		MI:    map[int]string{1: "one"},
	}

	t.Run("FnInt(I64 + 1)", func(t *testing.T) {
		program, err := expr.Compile("FnInt(I64 + 1)", expr.Env(env))
		if strconv.IntSize == 32 {
			require.Error(t, err)
			require.Contains(t, err.Error(), "int64")
			return
		}
		require.NoError(t, err)
		got, err := expr.Run(program, env)
		require.NoError(t, err)
		require.Equal(t, int(env.I64+1), got)
	})

	t.Run("MI[I64 + 1]", func(t *testing.T) {
		_, err := expr.Compile(`MI[I64 + 1]`, expr.Env(env))
		if strconv.IntSize == 32 {
			require.Error(t, err)
			return
		}
		require.NoError(t, err)
	})
}

func TestIssue804_moduloAny(t *testing.T) {
	t.Run("Any % 2 == 1", func(t *testing.T) {
		got, err := expr.Eval(`Any % 2 == 1`, callEnv{Any: int64(math.MaxInt32) + 2})
		require.NoError(t, err)
		require.Equal(t, true, got)
	})

	t.Run("(I64 % Any) == 0", func(t *testing.T) {
		got, err := expr.Eval(`(I64 % Any) == 0`, callEnv{
			I64: int64(1)<<32 - 1,
			Any: int64(3),
		})
		require.NoError(t, err)
		require.Equal(t, true, got)
	})

	t.Run("modulo any type", func(t *testing.T) {
		program, err := expr.Compile(`Any % 2`, expr.Env(callEnv{Any: int64(1)}))
		require.NoError(t, err)
		if strconv.IntSize == 32 {
			require.Equal(t, reflect.TypeOf((*any)(nil)).Elem(), program.Node().Type())
			return
		}
		require.Equal(t, reflect.TypeOf(0), program.Node().Type())
	})
}

// Builtins and expr.Function receive ...any and convert with ToInt. They must
// accept an int64 on 386 instead of failing the typed-call check.
func TestIssue804_toIntCallees(t *testing.T) {
	env := map[string]any{"I64": int64(3)}
	double := expr.Function("double",
		func(params ...any) (any, error) {
			return runtime.ToInt(params[0]) * 2, nil
		},
		new(func(int) int),
	)

	tests := []struct {
		expr string
		want any
		opts []expr.Option
	}{
		{`repeat("a", I64)`, "aaa", nil},
		{`bitand(I64, 1)`, 1, nil},
		{`bitshl(I64, 1)`, 6, nil},
		{`split("a,b,c", ",", I64)`, []string{"a", "b", "c"}, nil},
		{`double(I64)`, 6, []expr.Option{double}},
		{`double(I64 + 1)`, 8, []expr.Option{double}},
	}
	for _, tt := range tests {
		t.Run(tt.expr, func(t *testing.T) {
			opts := append([]expr.Option{expr.Env(env)}, tt.opts...)
			program, err := expr.Compile(tt.expr, opts...)
			require.NoError(t, err)
			got, err := expr.Run(program, env)
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}
