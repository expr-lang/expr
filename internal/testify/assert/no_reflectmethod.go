//go:build expr_noreflectmethod

package assert

import (
	"errors"
	"testing"

	"github.com/expr-lang/expr/internal/noreflect"
)

// SkipNoReflectMethod skips the current test under the expr_noreflectmethod
// build tag, where reflect-based env method dispatch is unavailable.
func SkipNoReflectMethod(t *testing.T) {
	t.Helper()
	t.Skip("requires reflect-based method dispatch")
}

// skipUnsupported skips the current test if err says that a feature is missing
// from the expr_noreflectmethod build. Error and NoError call it, so a test
// using expr.Eval is skipped without any extra line, even inside a subtest.
//
// It does not return if the test is skipped, as Skip ends the goroutine. Call
// SkipNoReflectMethod instead when the assertion runs outside of the test
// goroutine.
func skipUnsupported(t TestingT, err error) bool {
	if !errors.Is(err, noreflect.ErrEval) {
		return false
	}
	s, ok := t.(interface{ Skip(args ...interface{}) })
	if !ok {
		return false
	}
	if h, ok := t.(tHelper); ok {
		h.Helper()
	}
	s.Skip(err.Error())
	return true
}
