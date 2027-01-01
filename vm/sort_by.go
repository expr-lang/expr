package vm

import (
	"math"
	"math/bits"
	"reflect"
	"sort"

	"github.com/expr-lang/expr/vm/runtime"
)

// sortBy uses the input position as the final sort key. For small enough
// ints the key and position share one word, so Values is not needed.
type sortBy struct {
	runtime.SortBy
	order []int
	shift int
}

func newSortBy(n int, desc bool) *sortBy {
	s := &sortBy{
		SortBy: runtime.SortBy{Desc: desc, Array: make([]any, 0, n)},
		order:  make([]int, 0, n),
	}
	if n > 1 {
		s.shift = bits.Len(uint(n - 1))
	}
	return s
}

func (s *sortBy) add(item, key any) {
	i := len(s.Array)
	s.Array = append(s.Array, item)
	if s.Values == nil {
		// The signed round trip checks that the key fits above the position.
		// Complement only the key so descending order still preserves ties.
		if k, ok := key.(int); ok && k<<s.shift>>s.shift == k {
			if s.Desc {
				k = ^k
			}
			s.order = append(s.order, k<<s.shift|i)
			return
		}

		// Recover the earlier keys without evaluating the predicate again.
		s.Values = make([]any, i, cap(s.Array))
		for j, v := range s.order {
			k := v >> s.shift
			if s.Desc {
				k = ^k
			}
			s.Values[j] = k
			s.order[j] = j
		}
	}
	s.Values = append(s.Values, key)
	if s.order == nil {
		return
	}
	// NaN and comparisons across numeric types may not define a strict
	// weak ordering. Keep the original comparator for those inputs.
	if reflect.TypeOf(key) != reflect.TypeOf(s.Values[0]) || isNaNKey(key) {
		s.order = nil
		return
	}
	s.order = append(s.order, i)
}

func isNaNKey(key any) bool {
	switch k := key.(type) {
	case float64:
		return math.IsNaN(k)
	case float32:
		return math.IsNaN(float64(k))
	}
	return false
}

func (s *sortBy) Swap(i, j int) {
	s.order[i], s.order[j] = s.order[j], s.order[i]
}

func (s *sortBy) Less(i, j int) bool {
	a, b := s.order[i], s.order[j]
	// An earlier item wins unless the later key strictly precedes it.
	if a < b {
		return !s.SortBy.Less(b, a)
	}
	return s.SortBy.Less(a, b)
}

func (s *sortBy) sort() []any {
	switch {
	case s.order == nil:
		sort.Stable(&s.SortBy)
		return s.Array
	case s.Values == nil:
		if sort.IntsAreSorted(s.order) {
			return s.Array
		}
		sort.Ints(s.order)
		mask := (1 << s.shift) - 1
		for i, v := range s.order {
			s.order[i] = v & mask
		}
	default:
		if sort.IsSorted(s) {
			return s.Array
		}
		sort.Sort(s)
	}

	// Apply each permutation cycle once, marking positions in place.
	for i, from := range s.order {
		if i == from {
			continue
		}
		item := s.Array[i]
		j := i
		for s.order[j] != i {
			k := s.order[j]
			s.Array[j] = s.Array[k]
			s.order[j] = j
			j = k
		}
		s.Array[j] = item
		s.order[j] = j
	}
	return s.Array
}
