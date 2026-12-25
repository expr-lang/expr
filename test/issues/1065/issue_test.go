package issue_test

import (
	"testing"

	"github.com/expr-lang/expr"
	"github.com/expr-lang/expr/internal/testify/require"
)

func TestIssue1065(t *testing.T) {
	type User struct {
		Name string
		Age  int
	}
	type Env struct {
		User  *User
		Users []User
	}

	tests := []struct {
		code string
		want bool
	}{
		{`User?.Name == "bob"`, false},
		{`"bob" == User?.Name`, false},
		{`User?.Name != "bob"`, true},
		{`User?.Name == ""`, false},
		{`User?.Age == 18`, false},
		{`User?.Age != 18`, true},
		{`User?.Age == 0`, false},
		{`User?.Name == User?.Name`, true},
		{`find(Users, .Name == "al")?.Age == 3`, false},
	}
	for _, tt := range tests {
		for name, opts := range map[string][]expr.Option{
			"typed":   {expr.Env(Env{})},
			"untyped": nil,
		} {
			t.Run(name+"/"+tt.code, func(t *testing.T) {
				program, err := expr.Compile(tt.code, opts...)
				require.NoError(t, err)
				out, err := expr.Run(program, Env{})
				require.NoError(t, err)
				require.Equal(t, tt.want, out)
			})
		}
	}
}
