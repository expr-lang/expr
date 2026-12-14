package checker_test

import (
	"bytes"
	"fmt"
	"reflect"
	"testing"

	"github.com/expr-lang/expr"
	"github.com/expr-lang/expr/checker"
	"github.com/expr-lang/expr/compiler"
	"github.com/expr-lang/expr/conf"
	"github.com/expr-lang/expr/internal/testify/require"
	"github.com/expr-lang/expr/optimizer"
)

func runExpression(t *testing.T, src string, env any, options ...expr.Option) any {
	t.Helper()
	program, err := expr.Compile(src, options...)
	require.NoError(t, err)
	out, err := expr.Run(program, env)
	require.NoError(t, err)
	return out
}

func TestCheck_PossibleNilBuiltinResults(t *testing.T) {
	env := map[string]any{
		"ints":    []int{1, 2, 3},
		"empty":   []int{},
		"anys":    []any{1, 2, 3},
		"words":   map[string]string{},
		"bools":   []bool{},
		"fixed":   [2]int{1, 2},
		"zero":    [0]int{},
		"ptrs":    []*int{},
		"ptr":     (*int)(nil),
		"enabled": false,
	}
	tests := []struct {
		input  string
		option expr.Option
		kind   string
	}{
		{`find(ints, # > 5)`, expr.AsInt(), "int"},
		{`findIndex(ints, # > 5)`, expr.AsInt(), "int"},
		{`first(empty)`, expr.AsInt(), "int"},
		{`get(ints, 9)`, expr.AsInt(), "int"},
		{`findLast(ints, # > 5)`, expr.AsInt64(), "int64"},
		{`findLastIndex(ints, # > 5)`, expr.AsFloat64(), "float64"},
		{`last(empty)`, expr.AsKind(reflect.Uint8), "uint8"},
		{`get(words, "missing")`, expr.AsKind(reflect.String), "string"},
		{`first(bools)`, expr.AsBool(), "bool"},
		{`first(zero)`, expr.AsInt(), "int"},
		{`get(fixed, -3)`, expr.AsInt(), "int"},
		{`first(ptrs)`, expr.AsKind(reflect.Ptr), "ptr"},
		{`let x = ints | get(9); enabled ? 0 : x`, expr.AsInt(), "int"},
		{`get(ints, 9) ?? findIndex(ints, # > 5)`, expr.AsInt(), "int"},
		{`get(ints, 9) ?? ptr`, expr.AsInt(), "int"},
		{`get(ints, 9) ?? (ptr ?? ptr)`, expr.AsInt(), "int"},
		{`get(ints, 9) ?? nil`, expr.AsInt(), "int"},
		{`get(ints, 9) ?? (enabled ? 1 : nil)`, expr.AsInt(), "int"},
		{`first(fixed[:0])`, expr.AsInt(), "int"},
		{`let items = fixed[:0]; get(items, 0)`, expr.AsInt(), "int"},
		{`[get(ints, 9), 0][0]`, expr.AsInt(), "int"},
		{`(enabled ? [0] : [get(ints, 9)])[0]`, expr.AsInt(), "int"},
		{`(false ? [[1.0]] : [[first(empty)]])[0][0]`, expr.AsInt(), "int"},
		{`(false ? [[1]] : [[nil]])[0][0]`, expr.AsInt(), "int"},
		{`[[get(ints, 9)], [0]][0][0]`, expr.AsInt(), "int"},
		{`reduce(empty, 1, get(ints, 9))`, expr.AsInt(), "int"},
		{`reduce([get(ints, 9)], 1)`, expr.AsInt(), "int"},
		{`true && first(bools)`, expr.AsBool(), "bool"},
		{`first(bools) && true`, expr.AsBool(), "bool"},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			_, err := expr.Compile(tt.input, expr.Env(env), tt.option, expr.WarnOnAny())
			require.Error(t, err)
			require.Contains(t, err.Error(), "expected "+tt.kind)
			require.Contains(t, err.Error(), "may return nil")
		})
	}

	_, err := expr.Compile(`find(anys, # > 5)`, expr.Env(env), expr.AsInt(), expr.WarnOnAny())
	require.EqualError(t, err, "expected int, but got interface {}")
}

func TestCheck_PossibleNilPointerLookupDereference(t *testing.T) {
	env := map[string]any{
		"ptrs":   [1]*int{nil},
		"bools":  [1]*bool{nil},
		"empty":  []int{},
		"flag":   true,
		"ptr":    (*int)(nil),
		"anynil": [1]any{nil},
		"anyp":   [1]any{(*int)(nil)},
		"m":      map[string]*int{"p": nil},
		"ints":   map[string]int{},
	}
	for _, optimize := range []bool{false, true} {
		t.Run(fmt.Sprintf("optimized=%t", optimize), func(t *testing.T) {
			options := []expr.Option{expr.Env(env), expr.Optimize(optimize)}
			strict := append(options, expr.AsInt(), expr.WarnOnAny())
			for _, src := range []string{
				`+first(ptrs)`, `+last(ptrs)`, `+get(ptrs, 0)`, `+ptrs[0]`, `+[ptr][0]`,
				`+find(ptrs, true)`, `+findLast(ptrs, true)`,
				`+m["p"]`, `+m["missing"]`, `reduce([], 0, m["p"])`,
				`let p = first(ptrs); +p`, `+(flag ? first(ptrs) : ptr)`,
				`+[first(ptrs), ptr][0]`,
				`reduce([], 0, first(ptrs)) ?? get(empty, 0)`,
				`reduce([], 0, get(ptrs, 0))`,
				`reduce([], 0, nil) ?? get(empty, 0)`,
				`reduce([first(ptrs)], 0) ?? get(empty, 0)`,
				`reduce(ptrs, 0) ?? get(empty, 0)`,
				`reduce(anynil, 0) ?? get(empty, 0)`, `reduce(anyp, 0) ?? get(empty, 0)`,
				`reduce(ptrs, 0)`, `+reduce(ptrs, 0)`, `reduce([first(ptrs)], 0)`,
				`reduce([], 0, first([ptr])) ?? get(empty, 0)`,
				`reduce([], 0, last([ptr])) ?? get(empty, 0)`,
			} {
				t.Run(src, func(t *testing.T) {
					_, err := expr.Compile(src, strict...)
					require.Error(t, err)
					require.Contains(t, err.Error(), "may return nil")

					value := runExpression(t, src, env, options...)
					require.Nil(t, value)
					require.Equal(t, 7, runExpression(t, `(`+src+`) ?? 7`, env, strict...))
				})
			}
			_, err := expr.Compile(`true && first(bools)`, append(options, expr.AsBool(), expr.WarnOnAny())...)
			require.Error(t, err)
			require.Contains(t, err.Error(), "may return nil")

			_, err = expr.Compile(`+ptr`, strict...)
			require.NoError(t, err)
			require.Equal(t, 7, runExpression(t, `reduce([1], 7, first(ptrs))`, env, strict...))
			require.Equal(t, 0, runExpression(t, `ints["missing"]`, env, strict...))
			require.Equal(t, (*int)(nil), runExpression(t, `m["p"]`, env,
				append(options, expr.AsKind(reflect.Ptr), expr.WarnOnAny())...))
			require.Equal(t, (*int)(nil), runExpression(t, `first(ptrs)`, env,
				append(options, expr.AsKind(reflect.Ptr), expr.WarnOnAny())...))
		})
	}
}

func TestCheck_PossibleNilBuiltinInterface(t *testing.T) {
	env := struct {
		Labels   []fmt.Stringer
		Fallback fmt.Stringer
	}{Labels: []fmt.Stringer{bytes.NewBufferString("label")}}
	options := []expr.Option{expr.Env(env), expr.AsKind(reflect.String), expr.WarnOnAny()}

	_, err := expr.Compile(`first(Labels).Strng()`, options...)
	require.Error(t, err)
	require.Contains(t, err.Error(), "has no method Strng")

	require.Equal(t, "label", runExpression(t, `first(Labels).String()`, env, options...))

	_, err = expr.Compile(`get(Labels, 9) ?? Fallback`, expr.Env(env), expr.AsKind(reflect.Interface), expr.WarnOnAny())
	require.Error(t, err)
	require.Contains(t, err.Error(), "may return nil")
}

func TestCheck_PossibleNilBuiltinMembers(t *testing.T) {
	type Details struct{ Name string }
	type User struct{ Details Details }
	fallback := User{Details{"fallback"}}
	env := map[string]any{
		"users":    []User{{Details{"Alice"}}},
		"pointers": []*User{nil},
		"byName":   map[string]User{},
		"fallback": fallback,
	}
	for _, src := range []string{`first(users)`, `last(users)`, `get(users, 0)`, `find(users, true)`, `findLast(users, true)`} {
		t.Run(src, func(t *testing.T) {
			_, err := expr.Compile(src+`.Detials.Name == "Alice"`, expr.Env(env), expr.AsBool(), expr.WarnOnAny())
			require.Error(t, err)
			require.Contains(t, err.Error(), "has no field Detials")

			program, err := expr.Compile(src+`.Details.Name`, expr.Env(env), expr.AsKind(reflect.String), expr.WarnOnAny())
			require.NoError(t, err)
			require.Equal(t, reflect.TypeOf(""), program.Node().Type())
			value, err := expr.Run(program, env)
			require.NoError(t, err)
			require.Equal(t, "Alice", value)
		})
	}

	src := `get(byName, "missing")?.Details.Name`
	_, err := expr.Compile(src, expr.Env(env), expr.AsKind(reflect.String), expr.WarnOnAny())
	require.Error(t, err)
	require.Contains(t, err.Error(), "may return nil")

	for _, src := range []string{
		src + ` ?? "fallback"`,
		`(get(byName, "missing") ?? fallback).Details.Name`,
		`(first(pointers) ?? fallback).Details.Name`,
	} {
		t.Run(src, func(t *testing.T) {
			require.Equal(t, "fallback", runExpression(t, src, env, expr.Env(env), expr.AsKind(reflect.String), expr.WarnOnAny()))
		})
	}
}

func TestCheck_PossibleNilBuiltinRuntime(t *testing.T) {
	env := map[string]any{
		"ints":  []int{1, 2, 3},
		"empty": []int{},
		"bools": []bool{},
		"value": 7,
		"seven": func() int { return 7 },
	}
	for _, optimize := range []bool{false, true} {
		options := []expr.Option{expr.Env(env), expr.Optimize(optimize), expr.ConstExpr("seven")}
		for _, src := range []string{
			`find(ints, # > 5)`, `findIndex(ints, # > 5)`, `first(empty)`, `get(ints, 9)`,
			`get(filter(ints, # > 5), 0)`,
		} {
			t.Run(src, func(t *testing.T) {
				program, err := expr.Compile(src, options...)
				require.NoError(t, err)
				require.Equal(t, reflect.TypeOf(0), program.Node().Type())
				value, err := expr.Run(program, env)
				require.NoError(t, err)
				require.Nil(t, value)

				program, err = expr.Compile(src, append(options, expr.AsInt())...)
				require.NoError(t, err)
				_, err = expr.Run(program, env)
				require.Error(t, err)
				require.Contains(t, err.Error(), "invalid operation: int(<nil>)")

				program, err = expr.Compile(src+` ?? seven()`, append(options, expr.AsInt(), expr.WarnOnAny())...)
				require.NoError(t, err)
				require.Equal(t, reflect.TypeOf(0), program.Node().Type())
				value, err = expr.Run(program, env)
				require.NoError(t, err)
				require.Equal(t, 7, value)
			})
		}
		for _, src := range []string{`first(filter(ints, # > 5))`, `last(filter(ints, # > 5))`, `true && first(bools)`} {
			require.Nil(t, runExpression(t, src, env, options...))
		}
		program, err := expr.Compile(`first(bools) && true`, options...)
		require.NoError(t, err)
		value, err := expr.Run(program, env)
		if optimize {
			require.NoError(t, err)
			require.Nil(t, value)
		} else {
			require.Error(t, err)
			require.Contains(t, err.Error(), "not bool")
		}
		require.Equal(t, 7, runExpression(t, `get($env, "value")`, env, append(options, expr.AsInt(), expr.WarnOnAny())...))
	}
}

func TestCheck_PossibleNilBuiltinFixedArrays(t *testing.T) {
	type Holder struct{ Values [2]int }
	env := map[string]any{
		"holder": Holder{Values: [2]int{1, 2}},
		"fixed":  [2]int{1, 2},
		"zero":   [0]int{},
		"xs":     []int{1, 2},
		"empty":  []int{},
		"index":  0,
		"pair":   func() [2]int { return [2]int{1, 2} },
		"ptr":    (*int)(nil),
	}
	for _, optimize := range []bool{false, true} {
		t.Run(fmt.Sprintf("optimized=%t", optimize), func(t *testing.T) {
			options := []expr.Option{expr.Env(env), expr.AsInt(), expr.WarnOnAny(), expr.Optimize(optimize)}
			for _, tt := range []struct {
				src  string
				want int
			}{
				{`first(fixed)`, 1},
				{`first(holder.Values)`, 1},
				{`first(holder?.Values)`, 1},
				{`get([1, 2], 0)`, 1},
				{`get([1, first(empty)], 0)`, 1},
				{`get([first(empty), 1], -1)`, 1},
				{`(false ? [[first(empty)]] : [[1]])[0][0]`, 1},
				{`filter(xs, # < 2)[0]`, 1},
				{`filter(fixed, true)?.[0]`, 1},
				{`map([1], #)?.[0]`, 1},
				{`first(get([fixed], 0))`, 1},
				{`last(get([fixed], -1))`, 2},
				{`let a = fixed; let b = a; last(b)`, 2},
				{`get(fixed, 1-1)`, 1},
				{`get(fixed, 0) ?? (ptr ?? ptr)`, 1},
				{`get(fixed, -(1+1))`, 1},
				{`get(fixed, +(3*3%2))`, 2},
				{`get(pair(), 1)`, 2},
				{`find(fixed, true)`, 1},
				{`findLast(holder.Values, {true})`, 2},
				{`findIndex(fixed, true)`, 0},
				{`let a = fixed; findLastIndex(a, true)`, 1},
				{`find([1, 2], true)`, 1},
			} {
				t.Run(tt.src, func(t *testing.T) {
					require.Equal(t, tt.want, runExpression(t, tt.src, env, options...))
				})
			}
			for _, src := range []string{
				`get(fixed, 1-4)`, `get(fixed, index)`,
				`get([1, first(empty)], 1)`, `get([1, first(empty)], index)`,
				`get(fixed, 0+0+0+0+0+0+0+0+0)`, `first([fixed[:0]][0])`,
				`first(get([fixed[:0]], 0))`, `first(get([take(fixed, 0)], 0))`,
				`first(get([fixed], 1))`,
				`let a = fixed[:0]; let b = a; last(b)`, `let a = take(fixed, 0); first(a)`,
				`find(fixed, false)`, `findIndex(zero, true)`, `findLastIndex(xs, true)`,
				`findLast([get(xs, 9)], true)`,
			} {
				t.Run(src, func(t *testing.T) {
					_, err := expr.Compile(src, options...)
					require.Error(t, err)
					require.Contains(t, err.Error(), "may return nil")
				})
			}
		})
	}
}

func TestCheck_PossibleNilLiteralArrayAccess(t *testing.T) {
	env := map[string]any{"empty": []int(nil), "index": 1, "unset": func(a []any) int {
		a[0] = a[1]
		return 0
	}}
	for _, optimize := range []bool{false, true} {
		t.Run(fmt.Sprintf("optimized=%t", optimize), func(t *testing.T) {
			options := []expr.Option{expr.Env(env), expr.Optimize(optimize)}
			strict := append(options, expr.AsInt(), expr.WarnOnAny())
			for _, src := range []string{
				`let a = [1]; a?.[0]`, `let a = [1]; let b = a; b?.[0]`,
				`let a = map([1], #); a?.[0]`, `[1][:]?.[0]`,
				`[1, first(empty)][0]`, `[first(empty), 1][-1]`,
				`[1, first(empty)]?.[1-1]`, `[[1], [first(empty)]][0][0]`,
				`get([[1], [first(empty)]], 0)[0]`,
				`find([1, first(empty)], true)`, `findLast([first(empty), 1], true)`,
			} {
				t.Run(src, func(t *testing.T) {
					require.Equal(t, 1, runExpression(t, src, env, strict...))
				})
			}
			for _, src := range []string{
				`[1, first(empty)][1]`, `[1, first(empty)][index]`,
				`[[1], [first(empty)]][1][0]`, `let a = empty; a?.[0]`,
				`let a = [1, first(empty)]; let changed = unset(a); a[0]`,
				`let a = [1, first(empty)]; get(a, 1)`, `find([first(empty), 1], true)`,
			} {
				t.Run(src, func(t *testing.T) {
					_, err := expr.Compile(src, strict...)
					require.Error(t, err)
					require.Contains(t, err.Error(), "may return nil")
				})
			}
			require.Equal(t, []any{1}, runExpression(t, `let a = [1]; a?.[:]`, env,
				append(options, expr.AsKind(reflect.Slice), expr.WarnOnAny())...))
		})
	}
}

func TestCheck_PossibleNilBuiltinEnvironment(t *testing.T) {
	type Inner struct {
		Count int `expr:"count"`
	}
	type Embedded struct{ *Inner }
	type Env struct {
		Embedded
		Direct int
	}
	empty := Env{Direct: 3}
	filled := Env{Embedded: Embedded{&Inner{9}}, Direct: 3}
	options := []expr.Option{expr.Env(filled), expr.AsInt(), expr.WarnOnAny()}

	const src = `get($env, "count")`
	_, err := expr.Compile(src, options...)
	require.Error(t, err)
	require.Contains(t, err.Error(), "may return nil")

	plain, err := expr.Compile(src, expr.Env(empty))
	require.NoError(t, err)
	require.Equal(t, reflect.TypeOf(0), plain.Node().Type())
	out, err := expr.Run(plain, empty)
	require.NoError(t, err)
	require.Nil(t, out)

	program, err := expr.Compile(src+` ?? 7`, options...)
	require.NoError(t, err)
	out, err = expr.Run(program, empty)
	require.NoError(t, err)
	require.Equal(t, 7, out)
	out, err = expr.Run(program, filled)
	require.NoError(t, err)
	require.Equal(t, 9, out)

	for _, src := range []string{`get($env, "Direct")`, `$env.Direct`, `$env?.Direct`} {
		require.Equal(t, 3, runExpression(t, src, empty, options...))
	}
	_, err = expr.Compile(`get($env, "Direct")`, expr.Env(&filled), expr.AsInt(), expr.WarnOnAny())
	require.Error(t, err)
	require.Contains(t, err.Error(), "may return nil")
	program, err = expr.Compile(`get($env, "Direct") ?? 7`, expr.Env(&filled), expr.AsInt(), expr.WarnOnAny())
	require.NoError(t, err)
	out, err = expr.Run(program, (*Env)(nil))
	require.NoError(t, err)
	require.Equal(t, 7, out)
}

type optionalLookupRow struct {
	Count int
	Cells []int
	Next  *optionalLookupRow
}

func (r *optionalLookupRow) Add(n int) int {
	if r == nil {
		return 40 + n
	}
	return r.Count + n
}

func TestCheck_PossibleNilBuiltinOptionalReceivers(t *testing.T) {
	for _, optimize := range []bool{false, true} {
		t.Run(fmt.Sprintf("optimized=%t", optimize), func(t *testing.T) {
			env := map[string]any{
				"rows":   [1]*optionalLookupRow{nil},
				"lists":  [1][]int{nil},
				"byName": map[string]int(nil),
			}
			options := []expr.Option{expr.Env(env), expr.Optimize(optimize)}
			strict := append(options, expr.AsInt(), expr.WarnOnAny())
			for _, src := range []string{
				`get(rows, 0)?.Count`, `get(rows, 0)?.Next.Count`,
				`get(lists, 0)?.[0]`, `get(lists, 0)?.[:1]?.[0]`, `byName?.["missing"]`,
			} {
				t.Run(src, func(t *testing.T) {
					_, err := expr.Compile(src, strict...)
					require.Error(t, err)
					require.Contains(t, err.Error(), "may return nil")

					require.Nil(t, runExpression(t, src, env, options...))
					require.Equal(t, 17, runExpression(t, `10 + (`+src+` ?? 7)`, env, strict...))
				})
			}

			strictSlice := append(options, expr.AsKind(reflect.Slice), expr.WarnOnAny())
			for _, src := range []string{`[1]?.[:]`, `map([1], #)?.[:]`} {
				t.Run(src, func(t *testing.T) {
					require.Equal(t, []any{1}, runExpression(t, src, env, strictSlice...))
				})
			}
			_, err := expr.Compile(`get(lists, 0)?.[:]`, strictSlice...)
			require.Error(t, err)
			require.Contains(t, err.Error(), "may return nil")
		})
	}
}

func TestCheck_ConditionalRangeCompatibility(t *testing.T) {
	calls := 0
	env := map[string]any{
		"nextInt": func() int {
			calls++
			return calls
		},
		"nextFloat": func() float64 {
			calls++
			return 1.5
		},
	}
	for _, tt := range []struct {
		src   string
		calls int
	}{
		{`(false ? [[1.0]] : [[nextInt()]])[0][0] in 0..1`, 1},
		{`(false ? [[1]] : [[nextFloat()]])[0][0] in 0..2000000`, 2},
	} {
		t.Run(tt.src, func(t *testing.T) {
			calls = 0
			require.Equal(t, true, runExpression(t, tt.src, env, expr.Env(env)))
			require.Equal(t, tt.calls, calls)
		})
	}
}

func TestCheck_LookupRangeCompatibility(t *testing.T) {
	calls := 0
	env := map[string]any{
		"xs":    []int{1, 2},
		"empty": []int{},
		"flag":  false,
		"next": func() []int {
			calls++
			return nil
		},
	}
	const src = `get(xs, 0) in 1..2000000`
	require.Equal(t, true, runExpression(t, src, env, expr.Env(env)))
	tree, err := checker.ParseCheck(src, conf.New(env))
	require.NoError(t, err)
	require.NoError(t, optimizer.Optimize(&tree.Node, nil))
	program, err := compiler.Compile(tree, nil)
	require.NoError(t, err)
	out, err := expr.Run(program, env)
	require.NoError(t, err)
	require.Equal(t, true, out)
	printed := program.Node().String()
	require.Equal(t, `get(xs, 0) >= 1 and get(xs, 0) <= 2000000`, printed)
	require.Equal(t, true, runExpression(t, printed, env, expr.Env(env)))
	require.Equal(t, true, runExpression(t, `reduce(empty, 2, 1.0) in 0..3`, env, expr.Env(env)))

	for _, src := range []string{`get(next(), 0) in 0..2000000`, `(flag ? 1 : nil) not in 0..3`} {
		t.Run(src, func(t *testing.T) {
			program, err := expr.Compile(src, expr.Env(env), expr.DisableShortCircuit())
			require.NoError(t, err)
			_, err = expr.Run(program, env)
			require.Error(t, err)
			require.Contains(t, err.Error(), "invalid operation: <nil> >= int")
		})
	}
	require.Equal(t, 1, calls)
}

func TestCheck_OptionalChainCompatibility(t *testing.T) {
	for _, optimize := range []bool{false, true} {
		t.Run(fmt.Sprintf("optimized=%t", optimize), func(t *testing.T) {
			var events []string
			row := &optionalLookupRow{Count: 1}
			env := map[string]any{
				"dead": (*optionalLookupRow)(nil),
				"receiver": func() *optionalLookupRow {
					events = append(events, "receiver")
					return row
				},
				"swap": func() int {
					events = append(events, "swap")
					row = &optionalLookupRow{Count: 5}
					return 2
				},
			}
			options := []expr.Option{expr.Env(env), expr.Optimize(optimize)}
			require.Equal(t, 7, runExpression(t, `receiver()?.Add(swap())`, env, options...))
			require.Equal(t, []string{"swap", "receiver"}, events)

			require.Equal(t, 42, runExpression(t, `dead?.Add(swap())`, env, append(options, expr.AsInt(), expr.WarnOnAny())...))
			require.Equal(t, []string{"swap", "receiver", "swap"}, events)

			for _, tt := range []struct{ src, printed, runError string }{
				{`dead?.Cells[0]`, `dead?.Cells[0]`, "cannot fetch 0 from <nil>"},
				{`(dead?.Cells)[0]`, `dead?.Cells[0]`, "cannot fetch 0 from <nil>"},
				{`dead?.Cells[:1]`, `dead?.Cells[:1]`, "cannot slice"},
			} {
				program, err := expr.Compile(tt.src, options...)
				require.NoError(t, err)
				require.Equal(t, tt.printed, program.Node().String())
				_, err = expr.Run(program, env)
				require.Error(t, err)
				require.Contains(t, err.Error(), tt.runError)
			}
		})
	}
}
