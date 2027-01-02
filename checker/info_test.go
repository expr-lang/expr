package checker_test

import (
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/expr-lang/expr/internal/testify/require"

	"github.com/expr-lang/expr/checker"
	"github.com/expr-lang/expr/test/mock"
)

func TestTypedFuncIndex(t *testing.T) {
	fn := func() time.Duration {
		return 1 * time.Second
	}
	index, ok := checker.TypedFuncIndex(reflect.TypeOf(fn), false)
	require.True(t, ok)
	require.Equal(t, 1, index)
}

func TestTypedFuncIndex_excludes_named_functions(t *testing.T) {
	var fn mock.MyFunc

	_, ok := checker.TypedFuncIndex(reflect.TypeOf(fn), false)
	require.False(t, ok)
}

type (
	namedFastFunc func(...any) any
	customAny     interface{}
	fastFuncEnv   struct{}
)

func (fastFuncEnv) Fast(...any) any                 { return nil }
func (fastFuncEnv) StringerIn(...fmt.Stringer) any  { return nil }
func (fastFuncEnv) StringerOut(...any) fmt.Stringer { return nil }
func (fastFuncEnv) CustomAnyIn(...customAny) any    { return nil }
func (fastFuncEnv) CustomAnyOut(...any) customAny   { return nil }

func TestIsFastFunc(t *testing.T) {
	type fastIface interface {
		Fast(...any) any
		StringerOut(...any) fmt.Stringer
	}

	envType := reflect.TypeOf(fastFuncEnv{})
	ifaceType := reflect.TypeOf((*fastIface)(nil)).Elem()

	methodType := func(rt reflect.Type, name string) reflect.Type {
		m, ok := rt.MethodByName(name)
		require.True(t, ok)
		return m.Type
	}

	tests := []struct {
		name   string
		fn     reflect.Type
		method bool
		want   bool
	}{
		{
			name: "exact func(...any) any",
			fn:   reflect.TypeOf((func(...any) any)(nil)),
			want: true,
		},
		{
			name:   "exact struct method",
			fn:     methodType(envType, "Fast"),
			method: true,
			want:   true,
		},
		{
			name: "exact interface method",
			fn:   methodType(ifaceType, "Fast"),
			want: true,
		},
		{
			name: "named func type",
			fn:   reflect.TypeOf((namedFastFunc)(nil)),
			want: false,
		},
		{
			name: "non-empty interface param",
			fn:   reflect.TypeOf((func(...fmt.Stringer) any)(nil)),
			want: false,
		},
		{
			name: "non-empty interface return",
			fn:   reflect.TypeOf((func(...any) fmt.Stringer)(nil)),
			want: false,
		},
		{
			name: "error return",
			fn:   reflect.TypeOf((func(...any) error)(nil)),
			want: false,
		},
		{
			name: "defined empty interface param",
			fn:   reflect.TypeOf((func(...customAny) any)(nil)),
			want: false,
		},
		{
			name: "defined empty interface return",
			fn:   reflect.TypeOf((func(...any) customAny)(nil)),
			want: false,
		},
		{
			name:   "method with non-empty interface param",
			fn:     methodType(envType, "StringerIn"),
			method: true,
			want:   false,
		},
		{
			name:   "method with non-empty interface return",
			fn:     methodType(envType, "StringerOut"),
			method: true,
			want:   false,
		},
		{
			name:   "method with defined empty interface param",
			fn:     methodType(envType, "CustomAnyIn"),
			method: true,
			want:   false,
		},
		{
			name:   "method with defined empty interface return",
			fn:     methodType(envType, "CustomAnyOut"),
			method: true,
			want:   false,
		},
		{
			name: "interface method with non-empty interface return",
			fn:   methodType(ifaceType, "StringerOut"),
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, checker.IsFastFunc(tt.fn, tt.method))
		})
	}
}
