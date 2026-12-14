package builtin

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/rand"
	"testing"
	"time"

	"github.com/expr-lang/expr/internal/budget"
	"github.com/expr-lang/expr/internal/testify/require"
)

type sizeStruct struct {
	Name   string
	hidden []int
	Skip   []int `json:"-"`
	Ptr    *sizeStruct
	Time   time.Time
	Err    error
	Any    any
	Bytes  []byte
	Ints   map[int]string
	Nested []sizeStruct
}

type myInts []int

type jsonTags struct {
	myInts
	Empty  []int           `json:",omitempty"`
	Zero   struct{ A int } `json:"zero,omitzero"`
	Map    map[string]int  `json:"m,string,omitempty"`
	Filled []int           `json:"filled,omitempty"`
}

// measure returns the count checkSize gives v with no limit.
func measure(t *testing.T, v any, mode sizeMode) uint {
	s := sizer{limit: math.MaxUint, mode: mode}
	require.NoError(t, s.walkAny(v, 0))
	return s.count
}

// randomValue returns a nested value made of the types expr creates.
func randomValue(r *rand.Rand, depth int) any {
	switch n := r.Intn(8); {
	case depth > 4 || n == 0:
		return r.Intn(1000)
	case n == 1:
		return []string{"", "a", "with \"quotes\"", "\x00<>&"}[r.Intn(4)]
	case n == 2:
		return nil
	case n == 3:
		return r.Float64()
	case n < 6:
		a := make([]any, r.Intn(4))
		for i := range a {
			a[i] = randomValue(r, depth+1)
		}
		return a
	default:
		m := map[string]any{}
		for i := r.Intn(4); i > 0; i-- {
			m[fmt.Sprint(r.Intn(100))] = randomValue(r, depth+1)
		}
		return m
	}
}

// checkSize counts no more bytes than the encoders write, so it never rejects
// an output that fits in the budget.
func TestCheckSize_lower_bound(t *testing.T) {
	values := []any{
		nil, 1, 1.5, true, "", "abc",
		[]any{}, []any{""}, []any{"", ""}, []any{[]any{}}, []any{nil},
		map[string]any{}, map[string]any{"": ""}, map[string]any{"a": []any{1, ""}},
		[]int(nil), []int{}, []byte("abc"), map[int]string{1: ""},
		struct{}{}, []struct{}{{}, {}},
		sizeStruct{},
		&sizeStruct{Name: "a", hidden: []int{1, 2}, Skip: []int{1}, Ptr: &sizeStruct{}, Err: errors.New("e"),
			Any: []any{1, "x"}, Bytes: []byte("xyz"), Ints: map[int]string{1: "a"}, Nested: []sizeStruct{{}, {}}},
		[]any{&sizeStruct{}, time.Unix(0, 0), errors.New("")},
		jsonTags{myInts: myInts{1, 2, 3}, Filled: []int{1}},
	}
	r := rand.New(rand.NewSource(1))
	for i := 0; i < 1000; i++ {
		values = append(values, randomValue(r, 0))
	}
	for _, v := range values {
		b, err := json.MarshalIndent(v, "", "  ")
		require.NoError(t, err)
		require.Less(t, measure(t, v, sizeJSON), uint(len(b))+1, "toJSON(%#v)", v)
		require.Less(t, measure(t, v, sizePrint), uint(len(fmt.Sprintf("%v", v)))+1, "string(%#v)", v)
	}
}

func TestCheckSize_limit(t *testing.T) {
	v := []any{1, "abc", map[string]any{"k": []any{nil}}}
	for _, mode := range []sizeMode{sizeJSON, sizePrint} {
		n := measure(t, v, mode)
		require.NoError(t, checkSize(v, n, mode))
		require.True(t, errors.Is(checkSize(v, n-1, mode), budget.ErrExceeded))
	}
}

func TestCheckSize_max_depth(t *testing.T) {
	v := any(1)
	for i := 0; i <= MaxDepth+1; i++ {
		v = []any{v}
	}
	require.True(t, errors.Is(checkSize(v, math.MaxUint, sizeJSON), ErrorMaxDepth))

	type node struct{ Next *node }
	cycle := &node{}
	cycle.Next = cycle
	require.True(t, errors.Is(checkSize(cycle, math.MaxUint, sizeJSON), ErrorMaxDepth))
	require.NoError(t, checkSize(cycle, math.MaxUint, sizePrint))
}
