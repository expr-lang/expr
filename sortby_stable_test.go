package expr_test

import (
	"fmt"
	"math"
	"math/rand"
	"sort"
	"testing"
	"time"

	"github.com/expr-lang/expr"
	"github.com/expr-lang/expr/internal/testify/require"
	"github.com/expr-lang/expr/vm"
	"github.com/expr-lang/expr/vm/runtime"
)

type sortRecord struct {
	Group, Value, ID int
}

func TestSortByStableNested(t *testing.T) {
	// The 20-item example from #933, with a reversed secondary key.
	rows := make([]sortRecord, 20)
	for i := range rows {
		rows[i] = sortRecord{Group: i % 4, Value: i}
	}
	env := map[string]any{"rows": rows}
	got, err := expr.Eval(`map(sortBy(sortBy(rows, .Value, "desc"), .Group), .Value)`, env)
	require.NoError(t, err)
	require.Equal(t, []any{16, 12, 8, 4, 0, 17, 13, 9, 5, 1, 18, 14, 10, 6, 2, 19, 15, 11, 7, 3}, got)
}

func TestSortByStable(t *testing.T) {
	rng := rand.New(rand.NewSource(933))
	for _, n := range []int{0, 1, 12, 20, 128, 1024} {
		rows := make([]sortRecord, n)
		for i := range rows {
			rows[i] = sortRecord{rng.Intn(5) - 2, rng.Intn(9) - 4, i}
		}
		original := append([]sortRecord{}, rows...)
		for _, direction := range []string{"asc", "desc"} {
			env := map[string]any{"rows": rows, "order": direction}
			for _, nested := range []bool{false, true} {
				code := `sortBy(rows, .Group, order)`
				if nested {
					code = `sortBy(sortBy(rows, .Value, "desc"), .Group, order)`
				}
				program, err := expr.Compile(code, expr.Env(env))
				require.NoError(t, err)
				got, err := vm.Run(program, env)
				require.NoError(t, err)
				want := make([]any, n)
				for i, row := range rows {
					want[i] = row
				}
				sort.SliceStable(want, func(i, j int) bool {
					a, b := want[i].(sortRecord), want[j].(sortRecord)
					if a.Group == b.Group {
						return nested && a.Value > b.Value
					}
					if direction == "desc" {
						return a.Group > b.Group
					}
					return a.Group < b.Group
				})
				require.Equal(t, want, got)
			}
		}
		require.Equal(t, original, rows)
	}
}

func TestSortByStableFallback(t *testing.T) {
	type row struct {
		Key any
		ID  int
	}
	const x = int64(1 << 53)
	nan := math.NaN()
	for _, keys := range [][]any{
		{math.MaxInt >> 3, math.MinInt >> 3, 0, -1, 1, 0, -1, 0},
		{-1, 0, -1, 2, math.MinInt, math.MaxInt, 0, math.MinInt},
		{-2, 1, 1, int64(1), float64(-2), uint16(1), -2, 1},
		// Two distinct integers compare equal to the same float.
		{x + 1, float64(x), x + 1, x, x, x, x, x, x, x, x, x, x},
		{1.0, 0.0, nan, nan, nan, nan, 0.0, nan, nan, nan, nan, nan, nan},
		{float32(2), float32(math.NaN()), float32(1), float32(0)},
		{"b", "a", "b", "a", "b", "a", "c", "a", "b", "a", "b", "a", "c", "a", "b", "a", "b", "a", "c", "a"},
		{time.Unix(1, 0), time.Unix(0, 0), time.Unix(1, 0).UTC()},
	} {
		rows := make([]row, len(keys))
		for i, key := range keys {
			rows[i] = row{Key: key, ID: i}
		}
		for _, direction := range []string{"asc", "desc"} {
			env := map[string]any{"rows": rows, "order": direction}
			want := &runtime.SortBy{Desc: direction == "desc", Values: append([]any(nil), keys...)}
			for i := range rows {
				want.Array = append(want.Array, i)
			}
			sort.Stable(want)
			for _, optimize := range []bool{true, false} {
				program, err := expr.Compile(`sortBy(rows, .Key, order)`, expr.Env(env), expr.Optimize(optimize))
				require.NoError(t, err)
				got, err := vm.Run(program, env)
				require.NoError(t, err)
				require.Len(t, got, len(rows))
				for i, item := range got.([]any) {
					require.Equal(t, want.Array[i], item.(row).ID)
				}
			}
		}
	}
}

func TestSortByFieldScope(t *testing.T) {
	type group struct {
		Rows  []sortRecord
		Order string
	}
	rows := []sortRecord{{Value: 2}, {Value: 1}}
	env := map[string]any{"groups": []group{{rows, "asc"}, {rows, "desc"}}}
	for _, optimize := range []bool{true, false} {
		program, err := expr.Compile(`map(groups, sortBy(#.Rows, #.Value, #.Order))`, expr.Env(env), expr.Optimize(optimize))
		require.NoError(t, err)
		got, err := vm.Run(program, env)
		require.NoError(t, err)
		require.Equal(t, []any{[]any{rows[1], rows[0]}, []any{rows[0], rows[1]}}, got)
	}
}

func TestSortByPredicateEvaluatedOnce(t *testing.T) {
	rows := []int{3, 1, 2}
	var calls []int
	env := map[string]any{
		"rows": rows,
		"key": func(value, index int) int {
			calls = append(calls, index)
			rows[index] += 10
			return value
		},
	}
	got, err := expr.Eval(`sortBy(rows, key(#, #index))`, env)
	require.NoError(t, err)
	require.Equal(t, []int{0, 1, 2}, calls)
	require.Equal(t, []any{11, 12, 13}, got)
}

func BenchmarkSortByStable(b *testing.B) {
	for _, n := range []int{32, 1000, 10000} {
		for _, order := range []string{"distinct", "groups", "equal", "nested", "strings", "wide"} {
			b.Run(fmt.Sprintf("%s/%d", order, n), func(b *testing.B) {
				rng := rand.New(rand.NewSource(933))
				rows := make([]sortRecord, n)
				for i, value := range rng.Perm(n) {
					rows[i] = sortRecord{rng.Intn(8), value, i}
				}
				env := map[string]any{"rows": rows}
				code := `sortBy(rows, .Value)`
				switch order {
				case "groups":
					code = `sortBy(rows, .Group)`
				case "equal":
					code = `sortBy(rows, 0)`
				case "nested":
					code = `sortBy(sortBy(rows, .Value, "desc"), .Group)`
				case "wide":
					for i := range rows {
						rows[i].Value += math.MaxInt - n
					}
				case "strings":
					labels := make([]struct{ Label string }, n)
					for i, row := range rows {
						labels[i].Label = fmt.Sprint(row.Value)
					}
					env["rows"] = labels
					code = `sortBy(rows, .Label)`
				}
				program, err := expr.Compile(code, expr.Env(env))
				require.NoError(b, err)
				b.ReportAllocs()
				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					if _, err := vm.Run(program, env); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}
