package issue_test

import (
	"testing"

	"github.com/expr-lang/expr"
	"github.com/expr-lang/expr/internal/testify/require"
	"github.com/expr-lang/expr/vm"
)

type author struct {
	Name string
}

type post struct {
	Title  string
	Author author
	Age    int
}

func (p post) Headline() string {
	return p.Title
}

func (p post) Format(s string) string {
	return p.Title + s
}

func (p post) Pick(n int) post {
	return p
}

func (a author) Plus(n int) int {
	return n
}

func (p post) Plus(n int) int {
	return n
}

func issue540Env() map[string]any {
	return map[string]any{
		"Posts": []post{
			{Title: "first", Author: author{Name: "ann"}, Age: 20},
			{Title: "second", Author: author{Name: "bob"}, Age: 30},
		},
		"PostMaps": []map[string]any{
			{"Title": "first"},
			{"Title": "second"},
		},
		"EmptyPosts": []post{},
		"NilPosts":   []post(nil),
		"NilPost":    (*post)(nil),
		"Arr": [2]post{
			{Title: "first", Author: author{Name: "ann"}, Age: 20},
			{Title: "second", Author: author{Name: "bob"}, Age: 30},
		},
		"Matrix": [][]map[string]any{
			{{"field": "a"}},
		},
		"Users": []map[string]any{
			{"age": 20, "field": "ok"},
		},
		"M":       map[string]any{"Title": "mapped"},
		"S":       "hello",
		"A":       []any{map[string]any{"field": "v"}, map[string]any{"field": "w"}},
		"Indices": []any{0, 1},
	}
}

func TestIssue540(t *testing.T) {
	env := issue540Env()

	tests := []struct {
		input string
		want  any
		err   string
	}{
		{input: `Posts[10]?.Title`},
		{input: `Posts[10]?.Title ?? "default"`, want: "default"},
		{input: `PostMaps[10]?.Title`},
		{input: `PostMaps[10]?.Title ?? "default"`, want: "default"},
		{input: `Posts[2]?.Title`},
		{input: `Posts[-3]?.Title`},
		{input: `EmptyPosts[0]?.Title`},
		{input: `NilPosts[0]?.Title`},
		{input: `NilPosts[10]?.Title ?? "default"`, want: "default"},
		{input: `Arr[2]?.Title`},
		{input: `Arr[-3]?.Title`},
		{input: `Arr[-len(Arr)]?.Title`, want: "first"},
		{input: `Posts[-len(Posts)]?.Title`, want: "first"},
		{input: `A[-len(A)]?.field`, want: "v"},
		{input: `Matrix[10]?.[0:1]`},
		{input: `Matrix[10][0:1]`, err: "index out of range"},
		{input: `Matrix[10][0]?.field`, err: "index out of range"},
		{input: `Matrix[0][10]?.field`},
		{input: `A[10]`, err: "index out of range"},
		{input: `A[-7]`, err: "index out of range"},
		{input: `A?.[10]`, err: "index out of range"},
		{input: `A?.[7]?.field`, err: "index out of range"},
		{input: `filter(1..9, # > 9)[0]`, err: "slice index out of range"},
		{input: `filter(1..9, # > 9)[-1]`, err: "slice index out of range"},
		{input: `M["missing"]?.Title`},
		{input: `Posts[0]?.Title`, want: "first"},
		{input: `Posts[1].Title`, want: "second"},
		{input: `Posts[0]?.Author.Name`, want: "ann"},
		{input: `Posts[10]?.Author.Name`},
		{input: `Posts[10]?.Author.Name ?? "default"`, want: "default"},
		{input: `Posts[0]?.Headline()`, want: "first"},
		{input: `Posts[10]?.Headline()`},
		{input: `NilPost?.Headline()`},
		{input: `Posts[0]?.Format("!")`, want: "first!"},
		{input: `[1, Posts[10]?.Format("x")]`, want: []any{1, nil}},
		{input: `[1, NilPost?.Format("x")]`, want: []any{1, nil}},
		{input: `(true ? 1 : A)[0]?.field`, err: "cannot fetch"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			program, err := expr.Compile(tt.input, expr.Env(env))
			require.NoError(t, err)
			out, err := expr.Run(program, env)
			if tt.err != "" {
				require.Error(t, err)
				require.Contains(t, err.Error(), tt.err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.want, out)
		})
	}
}

func TestIssue540_untyped(t *testing.T) {
	env := issue540Env()
	env["X"] = nil
	env["N"] = 1

	tests := []struct {
		input string
		want  any
		err   string
	}{
		{input: `S[10]?.foo`},
		{input: `S[-10]?.foo`},
		{input: `S[10]`, err: "index out of range"},
		{input: `S[0]`, want: uint8('h')},
		{input: `A["x"]?.field`, err: "cannot fetch"},
		{input: `A[true]?.field`, err: "invalid operation"},
		{input: `N[0]?.field`, err: "cannot fetch"},
		{input: `X[0]?.field`, err: "cannot fetch"},
		{input: `[1, Posts[10]?.Format("x")]`, want: []any{1, nil}},
		{input: `[1, NilPost?.Format("x")]`, want: []any{1, nil}},
		{input: `[1, Posts[0]?.Format("x")]`, want: []any{1, "firstx"}},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			program, err := expr.Compile(tt.input)
			require.NoError(t, err)
			out, err := expr.Run(program, env)
			if tt.err != "" {
				require.Error(t, err)
				require.Contains(t, err.Error(), tt.err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.want, out)
		})
	}
}

func TestIssue540_optionalCallWithArgs(t *testing.T) {
	env := issue540Env()

	tests := []struct {
		input string
		want  any
	}{
		{input: `[7, Posts[10]?.Author.Plus(3), 8]`, want: []any{7, nil, 8}},
		{input: `100 - (Posts[10]?.Author.Plus(3) ?? 1)`, want: 99},
		{input: `[7, Posts[10]?.Pick(1).Plus(2), 8]`, want: []any{7, nil, 8}},
		{input: `[7, NilPost?.Author.Plus(3), 8]`, want: []any{7, nil, 8}},
		{input: `[7, NilPost?.Pick(1).Title, 8]`, want: []any{7, nil, 8}},
		{input: `[7, Posts[10]?.Pick(1).Title, 8]`, want: []any{7, nil, 8}},
		{input: `Posts[0]?.Pick(1).Title`, want: "first"},
		{input: `Posts[0]?.Author.Plus(3)`, want: 3},
		{input: `Posts[0]?.Pick(1).Plus(2)`, want: 2},
		{input: `Posts[0]?.Format("!")`, want: "first!"},
	}

	for _, optimize := range []bool{true, false} {
		for _, tt := range tests {
			name := tt.input
			if optimize {
				name = "opt/" + name
			} else {
				name = "noopt/" + name
			}
			t.Run(name, func(t *testing.T) {
				program, err := expr.Compile(tt.input, expr.Env(env), expr.Optimize(optimize))
				require.NoError(t, err)
				out, err := expr.Run(program, env)
				require.NoError(t, err)
				require.Equal(t, tt.want, out)
			})
		}
	}
}

type nullableFinder struct{}

func (nullableFinder) Find(_ int) *author {
	return nil
}

func TestIssue540_optionalCallMandatoryFollowup(t *testing.T) {
	env := map[string]any{
		"F": nullableFinder{},
	}
	// Optional only on the first hop; a nil *author from Find is not optional.
	_, err := expr.Run(mustCompile(t, `F?.Find(1).Name`, env), env)
	require.Error(t, err)
}

func TestIssue540_optionalCallNilReceiverFollowup(t *testing.T) {
	env := issue540Env()
	env["F"] = nullableFinder{}

	tests := []struct {
		input string
		want  any
	}{
		{input: `[7, NilPost?.Pick(1).Title, 8]`, want: []any{7, nil, 8}},
		{input: `[7, Posts[10]?.Pick(1).Title, 8]`, want: []any{7, nil, 8}},
		{input: `[7, F?.Find(1)?.Plus(2), 8]`, want: []any{7, nil, 8}},
	}

	for _, optimize := range []bool{true, false} {
		for _, tt := range tests {
			name := tt.input
			if optimize {
				name = "opt/" + name
			} else {
				name = "noopt/" + name
			}
			t.Run(name, func(t *testing.T) {
				program, err := expr.Compile(tt.input, expr.Env(env), expr.Optimize(optimize))
				require.NoError(t, err)
				out, err := expr.Run(program, env)
				require.NoError(t, err)
				require.Equal(t, tt.want, out)
			})
		}
	}
}

func mustCompile(t *testing.T, input string, env map[string]any) *vm.Program {
	t.Helper()
	program, err := expr.Compile(input, expr.Env(env))
	require.NoError(t, err)
	return program
}

func TestIssue540_optionalCallNestedArg(t *testing.T) {
	env := issue540Env()
	env["Other"] = (*post)(nil)

	for _, optimize := range []bool{true, false} {
		name := "nested optional receiver argument"
		if optimize {
			name = "opt/" + name
		} else {
			name = "noopt/" + name
		}
		t.Run(name, func(t *testing.T) {
			input := `Posts[0]?.Format(Other?.Title ?? "x")`
			program, err := expr.Compile(input, expr.Env(env), expr.Optimize(optimize))
			require.NoError(t, err)
			out, err := expr.Run(program, env)
			require.NoError(t, err)
			require.Equal(t, "firstx", out)
		})
	}
}

func TestIssue540_optimizer(t *testing.T) {
	env := issue540Env()

	tests := []struct {
		input string
		want  any
		err   string
	}{
		{input: `filter(Users, .age > 100)[0]?.field`},
		{input: `filter(Users, .age > 100)[-1]?.field`},
		{input: `filter(Users, .age > 100)[0]?.field ?? "default"`, want: "default"},
		{input: `filter(Users, .age > 100)[-1]?.field ?? "default"`, want: "default"},
		{input: `filter(Users, .age > 0)[0]?.field`, want: "ok"},
		{input: `filter(Users, .age > 0)[-1]?.field`, want: "ok"},
		{input: `filter(Posts, .Age > 100)[0]?.Author.Name`},
		{input: `filter(Posts, .Age > 100)[-1]?.Author.Name ?? "default"`, want: "default"},
		{input: `filter(Posts, .Age > 0)[0]?.Author.Name`, want: "ann"},
		{input: `filter(Posts, .Age > 0)[0]?.Headline()`, want: "first"},
		{input: `filter(Posts, .Age > 100)[0]?.Headline()`},
		{input: `A?.[Indices[10]]`, err: "index out of range"},
		{input: `A?.[Indices[10]:]`, err: "index out of range"},
		{input: `A?.[filter(1..9, # > 9)[0]]`, err: "out of range"},
		{input: `A?.[filter(1..9, # > 9)[0]:]`, err: "out of range"},
		{input: `A?.[filter(1..9, # > 9)[-1]]`, err: "out of range"},
		{input: `A?.[filter(1..9, # > 9)[-1]:]`, err: "out of range"},
	}

	for _, optimize := range []bool{true, false} {
		for _, tt := range tests {
			name := tt.input
			if optimize {
				name = "opt/" + name
			} else {
				name = "noopt/" + name
			}
			t.Run(name, func(t *testing.T) {
				program, err := expr.Compile(tt.input, expr.Env(env), expr.Optimize(optimize))
				require.NoError(t, err)
				out, err := expr.Run(program, env)
				if tt.err != "" {
					require.Error(t, err)
					require.Contains(t, err.Error(), tt.err)
					return
				}
				require.NoError(t, err)
				require.Equal(t, tt.want, out)
			})
		}
	}
}
