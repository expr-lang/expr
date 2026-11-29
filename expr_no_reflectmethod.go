//go:build expr_noreflectmethod

package expr

import "github.com/expr-lang/expr/internal/noreflect"

// Eval is a stub used when building with the expr_noreflectmethod tag. The
// real Eval relies on runtime dispatch on the env, which requires
// reflect-based method resolution. Use Compile + Run instead.
func Eval(input string, env any) (any, error) {
	return nil, noreflect.ErrEval
}
