package expr_test

import (
	"fmt"
	"runtime"
	"strings"
	"testing"

	"github.com/expr-lang/expr"
	"github.com/expr-lang/expr/internal/testify/require"
	"github.com/expr-lang/expr/vm"
)

// totalAlloc returns bytes allocated while running fn.
func totalAlloc(fn func()) uint64 {
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	fn()
	runtime.ReadMemStats(&after)
	return after.TotalAlloc - before.TotalAlloc
}

func TestMemoryBudget_exceeded(t *testing.T) {
	long := strings.Repeat("A", 1000)
	tests := []struct {
		name string
		code string
		env  map[string]any
	}{
		{"concat doubling", `reduce(1..34, #acc + #acc, "a")`, nil},
		{"repeat", `repeat("` + long + `", 100000)`, nil},
		{"repeat of env string", `repeat(s, 1000000)`, map[string]any{"s": long}},
		{"replace", `replace(s, "A", s)`, map[string]any{"s": long + long}},
		{"replace doubling", `reduce(1..40, replace(#acc, "a", "aa"), "a")`, nil},
		{"join of aliased strings", `reduce(1..40, join([#acc, #acc]), "a")`, nil},
		{"join with glue", `join(split(s, ""), s)`, map[string]any{"s": long}},
		{"string of array", `reduce(1..40, string([#acc, #acc]), "a")`, nil},
		{"toJSON of string", `reduce(1..40, toJSON(#acc), "\"")`, nil},
		{"toJSON of array", `reduce(1..40, toJSON([#acc, #acc]), "a")`, nil},
		{"toBase64", `reduce(1..100, toBase64(#acc), "a")`, nil},
		{"split", `split(s, "")`, map[string]any{"s": strings.Repeat("a", 2_000_000)}},
		{"splitAfter", `splitAfter(s, "")`, map[string]any{"s": strings.Repeat("a", 2_000_000)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			program, err := expr.Compile(tt.code)
			require.NoError(t, err)

			alloc := totalAlloc(func() {
				_, err = expr.Run(program, tt.env)
			})
			require.Error(t, err)
			require.Contains(t, err.Error(), "memory budget exceeded")
			require.Less(t, alloc, uint64(100<<20), "allocated %d bytes before failing", alloc)
		})
	}
}

func TestMemoryBudget_small_budget(t *testing.T) {
	program, err := expr.Compile(`split(s, "a")`)
	require.NoError(t, err)

	_, err = (&vm.VM{MemoryBudget: 10}).Run(program, map[string]any{"s": strings.Repeat("a", 200)})
	require.Error(t, err)
	require.Contains(t, err.Error(), "memory budget exceeded")
}

// Strings from the environment are not charged, only what the expression adds to them.
func TestMemoryBudget_large_env_strings(t *testing.T) {
	big := strings.Repeat("a", 5_000_000)
	tests := []string{
		`"prefix: " + s + " :suffix"`,
		`replace(s, "a", "b")`,
		`replace(s, "x", "yy")`,
		`upper(s)`,
		`trim(s)`,
		`toJSON(s)`,
		`len(split(s, "aaaaaaaaaa"))`,
		`repeat(s, 0)`,
		`join([s, "!"])`,
		`string(s)`,
	}
	for _, code := range tests {
		t.Run(code, func(t *testing.T) {
			_, err := expr.Eval(code, map[string]any{"s": big})
			require.NoError(t, err)
		})
	}
}

func TestMemoryBudget_reverse_before_allocation(t *testing.T) {
	input := make([]int, 1<<20)
	program, err := expr.Compile(`reverse(items)`)
	require.NoError(t, err)
	env := map[string]any{"items": input}
	var out any
	alloc := totalAlloc(func() { out, err = (&vm.VM{MemoryBudget: 8}).Run(program, env) })
	require.Error(t, err)
	require.Contains(t, err.Error(), "memory budget exceeded")
	require.Nil(t, out)
	t.Logf("reverse rejected with %d bytes allocated", alloc)
	require.Less(t, alloc, uint64(1<<20), "allocated %d bytes before rejecting reverse", alloc)
}

func TestMemoryBudget_reverse_remaining(t *testing.T) {
	for _, tt := range []struct {
		code  string
		limit uint
		fail  bool
	}{
		{`reverse(items)`, 4, false},
		{`reverse(items)`, 3, true},
		{`reverse(reverse(items))`, 7, false},
		{`reverse(reverse(items))`, 6, true},
	} {
		t.Run(fmt.Sprintf("%s/%d", tt.code, tt.limit), func(t *testing.T) {
			input := []int{1, 2, 3}
			program, err := expr.Compile(tt.code)
			require.NoError(t, err)
			_, err = (&vm.VM{MemoryBudget: tt.limit}).Run(program, map[string]any{"items": input})
			if tt.fail {
				require.Error(t, err)
				require.Contains(t, err.Error(), "memory budget exceeded")
			} else {
				require.NoError(t, err)
			}
			require.Equal(t, []int{1, 2, 3}, input)
		})
	}
}

// sharedArrays returns an expression that builds a tree of 2^(n+1) leaves out
// of n+1 arrays, each holding the previous one twice, and calls fn on it.
func sharedArrays(fn, leaf string, n int) string {
	return fmt.Sprintf("%s %s(a%d)", sharedArrayLets(leaf, n), fn, n)
}

// sharedArrayLets returns the let statements of sharedArrays.
func sharedArrayLets(leaf string, n int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "let a0 = [%s, %s];", leaf, leaf)
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, " let a%d = [a%d, a%d];", i, i-1, i-1)
	}
	return b.String()
}

func TestMemoryBudget_shared_arrays(t *testing.T) {
	for _, fn := range []string{"toJSON", "string", "flatten"} {
		for _, leaf := range []string{"1", "[]"} {
			code := sharedArrays(fn, leaf, 40)
			t.Run(fn+"/"+leaf, func(t *testing.T) {
				program, err := expr.Compile(code)
				require.NoError(t, err)

				alloc := totalAlloc(func() {
					_, err = expr.Run(program, nil)
				})
				require.Error(t, err)
				require.Contains(t, err.Error(), "memory budget exceeded")
				require.Less(t, alloc, uint64(100<<20), "allocated %d bytes before failing", alloc)
			})
		}
	}
}

// A long string shared by many arrays is copied into the output each time.
func TestMemoryBudget_shared_strings(t *testing.T) {
	for _, fn := range []string{"toJSON", "string"} {
		code := `let s = repeat("a", 100000); ` + sharedArrays(fn, "s", 20)
		t.Run(fn, func(t *testing.T) {
			program, err := expr.Compile(code)
			require.NoError(t, err)

			alloc := totalAlloc(func() {
				_, err = expr.Run(program, nil)
			})
			require.Error(t, err)
			require.Contains(t, err.Error(), "memory budget exceeded")
			require.Less(t, alloc, uint64(100<<20), "allocated %d bytes before failing", alloc)
		})
	}
}

// toJSON indents each line by its depth, so deeply nested values cost more.
func TestMemoryBudget_toJSON_indentation(t *testing.T) {
	var b strings.Builder
	b.WriteString(sharedArrayLets("1", 12))
	b.WriteString(" let c0 = a12;")
	for i := 1; i <= 1000; i++ {
		fmt.Fprintf(&b, " let c%d = [c%d];", i, i-1)
	}
	b.WriteString(" toJSON(c1000)")
	program, err := expr.Compile(b.String())
	require.NoError(t, err)

	alloc := totalAlloc(func() {
		_, err = expr.Run(program, nil)
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "memory budget exceeded")
	require.Less(t, alloc, uint64(100<<20), "allocated %d bytes before failing", alloc)
}

func TestMemoryBudget_shared_arrays_within_budget(t *testing.T) {
	for _, tt := range []struct {
		fn   string
		want any
	}{
		{"toJSON", "[\n  [\n    1,\n    1\n  ],\n  [\n    1,\n    1\n  ]\n]"},
		{"string", "[[1 1] [1 1]]"},
		{"flatten", []any{1, 1, 1, 1}},
	} {
		t.Run(tt.fn, func(t *testing.T) {
			out, err := expr.Eval(sharedArrays(tt.fn, "1", 1), nil)
			require.NoError(t, err)
			require.Equal(t, tt.want, out)
		})
	}
}

type opaqueValue struct {
	big []int
}

func (opaqueValue) String() string               { return "opaque" }
func (opaqueValue) MarshalJSON() ([]byte, error) { return []byte(`"opaque"`), nil }

type hiddenFields struct {
	Name  string
	big   []int
	Skip  []int `json:"-"`
	Value opaqueValue
}

// Values the encoder does not walk are not counted against the budget.
func TestMemoryBudget_skips_unencoded_values(t *testing.T) {
	big := make([]int, 1000)
	env := map[string]any{
		"v": hiddenFields{Name: "a", big: big, Skip: big, Value: opaqueValue{big: big}},
		"o": opaqueValue{big: big},
	}
	for _, tt := range []struct {
		code string
		want string
	}{
		{`toJSON(v)`, "{\n  \"Name\": \"a\",\n  \"Value\": \"opaque\"\n}"},
		{`string(o)`, "opaque"},
	} {
		t.Run(tt.code, func(t *testing.T) {
			program, err := expr.Compile(tt.code)
			require.NoError(t, err)
			out, err := (&vm.VM{MemoryBudget: 100}).Run(program, env)
			require.NoError(t, err)
			require.Equal(t, tt.want, out)
		})
	}
}

func TestMemoryBudget_equality_shared_arrays(t *testing.T) {
	shared := func(n int, prefix string) string {
		var b strings.Builder
		fmt.Fprintf(&b, "let %s0 = [1, 2];", prefix)
		for i := 1; i <= n; i++ {
			fmt.Fprintf(&b, "let %s%d = [%s%d, %s%d];", prefix, i, prefix, i-1, prefix, i-1)
		}
		return b.String()
	}
	for _, code := range []string{
		shared(30, "a") + " a30 == a30",
		shared(30, "a") + shared(30, "b") + " a30 == b30",
		shared(30, "a") + " a30 in [a30]",
	} {
		_, err := expr.Eval(code, nil)
		require.Error(t, err)
		require.Contains(t, err.Error(), "memory budget exceeded")
	}
	out, err := expr.Eval("[1, [2, 3]] == [1, [2, 3]]", nil)
	require.NoError(t, err)
	require.Equal(t, true, out)
}

// Error messages must not format a shared structure: a tree of 2^N values
// built from N arrays used to be printed in full into fromPairs and fetch
// errors, allocating far beyond the memory budget.
func TestMemoryBudget_error_messages_do_not_format_shared_arrays(t *testing.T) {
	tests := []string{
		sharedArrayLets("1", 40) + " fromPairs([[a40, 1, 2]])",
		sharedArrayLets("1", 40) + " fromPairs([{k: a40}])",
		sharedArrayLets("1", 40) + " now()[a40]",
	}
	for _, code := range tests {
		var err error
		alloc := totalAlloc(func() {
			_, err = expr.Eval(code, nil)
		})
		require.Error(t, err)
		require.Less(t, len(err.Error()), 10000, "error message is %d bytes", len(err.Error()))
		require.Less(t, alloc, uint64(100<<20), "allocated %d bytes before failing", alloc)
	}
}
