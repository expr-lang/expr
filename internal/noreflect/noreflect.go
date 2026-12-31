// Package noreflect holds what is shared between the stubs built with the
// expr_noreflectmethod tag and the test helpers.
package noreflect

import "errors"

// ErrEval reports that expr.Eval is not part of the build. The test helpers
// turn it into a skip, so that a test using expr.Eval is skipped instead of
// failing.
var ErrEval = errors.New("expr.Eval is not available with the expr_noreflectmethod build tag")
