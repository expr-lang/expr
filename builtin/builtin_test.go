package builtin_test

import (
	"errors"
	"fmt"
	"math"
	"math/rand"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/expr-lang/expr/internal/budget"
	"github.com/expr-lang/expr/internal/testify/assert"
	"github.com/expr-lang/expr/internal/testify/require"

	"github.com/expr-lang/expr"
	"github.com/expr-lang/expr/builtin"
	"github.com/expr-lang/expr/checker"
	"github.com/expr-lang/expr/conf"
	"github.com/expr-lang/expr/parser"
	"github.com/expr-lang/expr/test/mock"
	"github.com/expr-lang/expr/vm/runtime"
)

func TestBuiltin_UniqStrings(t *testing.T) {
	type namedString string
	for _, size := range []int{0, 1, 8, 16, 17, 32, 128} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			values := make([]string, size)
			alphabet := []string{"日本語", "", "a\x00b", "🙂", "\xff"}
			for i := 0; i < 16; i++ {
				alphabet = append(alphabet, fmt.Sprint(i))
			}
			want := []any{}
			for i := range values {
				values[i] = alphabet[i%len(alphabet)]
				if i < len(alphabet) {
					want = append(want, values[i])
				}
			}
			env := map[string]any{"values": values}
			program, err := expr.Compile(`uniq(values)`, expr.Env(env))
			require.NoError(t, err)
			got, err := expr.Run(program, env)
			require.NoError(t, err)
			require.Equal(t, want, got)
		})
	}

	// The string index must also work with projected []any values, without
	// changing equality for named strings, numbers, nils, or nested values.
	values := []any{"a", namedString("a"), "b", 1, float64(1), nil, []any{1}, map[string]int{"x": 1}}
	want := []any{"a", namedString("a"), "b", 1, nil, []any{1}, map[string]int{"x": 1}}
	for i := 0; i < 20; i++ {
		values = append(values, fmt.Sprint(i))
		want = append(want, fmt.Sprint(i))
	}
	values = append(values, values...)
	values = append(values, values...)
	env := map[string]any{"values": values}
	program, err := expr.Compile(`uniq(map(values, #))`, expr.Env(env))
	require.NoError(t, err)
	got, err := expr.Run(program, env)
	require.NoError(t, err)
	require.Equal(t, want, got)
}

func TestBuiltin_UniqNumbers(t *testing.T) {
	type namedInt int
	big := int64(1) << 53
	base := []any{
		1, int8(1), uint64(1), float32(1), 1.0, 1.5, float32(1.5),
		-1, uint64(math.MaxUint64), uint(math.MaxUint), int64(-1), math.Exp2(64),
		big, big + 1, float64(big), float64(big + 1), uint64(big + 1),
		0, math.Copysign(0, -1), math.NaN(), math.NaN(), math.Inf(1), math.Inf(-1),
		namedInt(1), time.Duration(1), true, nil, "1", []any{1},
	}
	for i := 0; i < 40; i++ {
		base = append(base, i, float64(i)/2)
	}

	// The indexed path must agree with a plain runtime.Equal scan in any order.
	rnd := rand.New(rand.NewSource(1))
	for n := 0; n < 50; n++ {
		values := append(append([]any{}, base...), base...)
		rnd.Shuffle(len(values), func(i, j int) { values[i], values[j] = values[j], values[i] })

		want := []any{}
	next:
		for _, v := range values {
			for _, w := range want {
				if runtime.Equal(v, w) {
					continue next
				}
			}
			want = append(want, v)
		}

		env := map[string]any{"values": values}
		got, err := expr.Eval(`uniq(values)`, env)
		require.NoError(t, err)
		require.Equal(t, len(want), len(got.([]any)))
		for i := range want {
			w, g := want[i], got.([]any)[i]
			if f, ok := w.(float64); ok && math.IsNaN(f) {
				require.True(t, math.IsNaN(g.(float64)))
				continue
			}
			require.Equal(t, w, g, "index %d", i)
		}
	}
}

func TestBuiltin(t *testing.T) {
	ArrayWithNil := []any{42}
	env := map[string]any{
		"ArrayOfString":    []string{"foo", "bar", "baz"},
		"ArrayOfInt":       []int{1, 2, 3},
		"ArrayOfFloat":     []float64{1.5, 2.5, 3.5},
		"ArrayOfInt32":     []int32{1, 2, 3},
		"ArrayOfAny":       []any{1, "2", true},
		"ArrayOfFoo":       []mock.Foo{{Value: "a"}, {Value: "b"}, {Value: "c"}},
		"PtrArrayWithNil":  &ArrayWithNil,
		"EmptyIntArray":    []int{},
		"EmptyFloatArray":  []float64{},
		"NestedIntArrays":  []any{[]int{1, 2}, []int{3, 4}},
		"NestedAnyArrays":  []any{[]any{1, 2}, []any{3, 4}},
		"MixedNestedArray": []any{1, []int{2, 3}, []float64{4.0, 5.0}},
		"NestedInt32Array": []any{[]int32{1, 2}, []int32{3, 4}},
	}

	var tests = []struct {
		input string
		want  any
	}{
		{`len(1..10)`, 10},
		{`len({foo: 1, bar: 2})`, 2},
		{`len("hello")`, 5},
		{`abs(-5)`, 5},
		{`abs(.5)`, .5},
		{`abs(-.5)`, .5},
		{`log2(8)`, 3.0},
		{`log2(0.5)`, -1.0},
		{`ceil(5.5)`, 6.0},
		{`ceil(5)`, 5.0},
		{`floor(5.5)`, 5.0},
		{`floor(5)`, 5.0},
		{`round(5.5)`, 6.0},
		{`round(5)`, 5.0},
		{`round(5.49)`, 5.0},
		{`int(5.5)`, 5},
		{`int(5)`, 5},
		{`int("5")`, 5},
		{`float(5)`, 5.0},
		{`float(5.5)`, 5.5},
		{`float("5.5")`, 5.5},
		{`int8(-128)`, int8(-128)},
		{`int8(127)`, int8(127)},
		{`int16("300")`, int16(300)},
		{`int32(5.9)`, int32(5)},
		{`int64(-5.9)`, int64(-5)},
		{`uint(5)`, uint(5)},
		{`uint8(255)`, uint8(255)},
		{`uint16("65535")`, uint16(65535)},
		{`uint32(42.7)`, uint32(42)},
		{`uint64(42)`, uint64(42)},
		{`float32(1.5)`, float32(1.5)},
		{`float32("2.5")`, float32(2.5)},
		{`float64(5)`, 5.0},
		{`string(5)`, "5"},
		{`string(5.5)`, "5.5"},
		{`string("5.5")`, "5.5"},
		{`trim("  foo  ")`, "foo"},
		{`trim("__foo___", "_")`, "foo"},
		{`trimPrefix("prefix_foo", "prefix_")`, "foo"},
		{`trimSuffix("foo_suffix", "_suffix")`, "foo"},
		{`upper("foo")`, "FOO"},
		{`lower("FOO")`, "foo"},
		{`split("foo,bar,baz", ",")`, []string{"foo", "bar", "baz"}},
		{`split("foo,bar,baz", ",", 2)`, []string{"foo", "bar,baz"}},
		{`splitAfter("foo,bar,baz", ",")`, []string{"foo,", "bar,", "baz"}},
		{`splitAfter("foo,bar,baz", ",", 2)`, []string{"foo,", "bar,baz"}},
		{`replace("foo,bar,baz", ",", ";")`, "foo;bar;baz"},
		{`replace("foo,bar,baz,goo", ",", ";", 2)`, "foo;bar;baz,goo"},
		{`repeat("foo", 3)`, "foofoofoo"},
		{`join(ArrayOfString, ",")`, "foo,bar,baz"},
		{`join(ArrayOfString)`, "foobarbaz"},
		{`join(["foo", "bar", "baz"], ",")`, "foo,bar,baz"},
		{`join(["foo", "bar", "baz"])`, "foobarbaz"},
		{`indexOf("foo,bar,baz", ",")`, 3},
		{`lastIndexOf("foo,bar,baz", ",")`, 7},
		{`hasPrefix("foo,bar,baz", "foo")`, true},
		{`hasSuffix("foo,bar,baz", "baz")`, true},
		{`max(1, 2, 3)`, 3},
		{`max(1.5, 2.5, 3.5)`, 3.5},
		{`max([1, 2, 3])`, 3},
		{`max([1.5, 2.5, 3.5])`, 3.5},
		{`max([1, 2, 4, 10], 20, [29, 23, -19])`, 29},
		{`min([1, 2, 4, 10], 20, [29, 23, -19])`, -19},
		{`min(1, 2, 3)`, 1},
		{`min(1.5, 2.5, 3.5)`, 1.5},
		{`min([1, 2, 3])`, 1},
		{`min([1.5, 2.5, 3.5])`, 1.5},
		{`min(-1, [1.5, 2.5, 3.5])`, -1},
		{`max(ArrayOfInt)`, 3},
		{`min(ArrayOfInt)`, 1},
		{`max(ArrayOfFloat)`, 3.5},
		{`min(ArrayOfFloat)`, 1.5},
		{`max(EmptyIntArray, 5)`, 5},
		{`min(EmptyFloatArray, 5)`, 5},
		{`max(NestedIntArrays)`, 4},
		{`min(NestedIntArrays)`, 1},
		{`max(NestedAnyArrays)`, 4},
		{`min(NestedAnyArrays)`, 1},
		{`max(MixedNestedArray)`, 5.0},
		{`min(MixedNestedArray)`, 1},
		{`max(ArrayOfInt32)`, int32(3)},
		{`min(ArrayOfInt32)`, int32(1)},
		{`max(NestedInt32Array)`, int32(4)},
		{`min(NestedInt32Array)`, int32(1)},
		{`sum(1..9)`, 45},
		{`sum([.5, 1.5, 2.5])`, 4.5},
		{`sum([])`, 0},
		{`sum([1, 2, 3.0, 4])`, 10.0},
		{`mean(1..9)`, 5.0},
		{`mean([.5, 1.5, 2.5])`, 1.5},
		{`mean([])`, 0.0},
		{`mean([1, 2, 3.0, 4])`, 2.5},
		{`mean(10, [1, 2, 3], 1..9)`, 4.6923076923076925},
		{`mean(-10, [1, 2, 3, 4])`, 0.0},
		{`mean(10.9, 1..9)`, 5.59},
		{`mean(ArrayOfInt)`, 2.0},
		{`mean(ArrayOfFloat)`, 2.5},
		{`mean(NestedIntArrays)`, 2.5},
		{`mean(NestedAnyArrays)`, 2.5},
		{`mean(MixedNestedArray)`, 3.0},
		{`mean(ArrayOfInt32)`, 2.0},
		{`mean(NestedInt32Array)`, 2.5},
		{`median(1..9)`, 5.0},
		{`median([.5, 1.5, 2.5])`, 1.5},
		{`median([])`, 0.0},
		{`median([1, 2, 3])`, 2.0},
		{`median([1, 2, 3, 4])`, 2.5},
		{`median(10, [1, 2, 3], 1..9)`, 4.0},
		{`median(-10, [1, 2, 3, 4])`, 2.0},
		{`median(1..5, 4.9)`, 3.5},
		{`median(ArrayOfInt)`, 2.0},
		{`median(ArrayOfFloat)`, 2.5},
		{`median(NestedIntArrays)`, 2.5},
		{`median(NestedAnyArrays)`, 2.5},
		{`median(MixedNestedArray)`, 3.0},
		{`median(ArrayOfInt32)`, 2.0},
		{`median(NestedInt32Array)`, 2.5},
		{`toJSON({foo: 1, bar: 2})`, "{\n  \"bar\": 2,\n  \"foo\": 1\n}"},
		{`fromJSON("[1, 2, 3]")`, []any{1.0, 2.0, 3.0}},
		{`toBase64("hello")`, "aGVsbG8="},
		{`fromBase64("aGVsbG8=")`, "hello"},
		{`now().Format("2006-01-02T15:04Z")`, time.Now().Format("2006-01-02T15:04Z")},
		{`duration("1h")`, time.Hour},
		{`date("2006-01-02T15:04:05Z")`, time.Date(2006, 1, 2, 15, 4, 5, 0, time.UTC)},
		{`date("2006.01.02", "2006.01.02")`, time.Date(2006, 1, 2, 0, 0, 0, 0, time.UTC)},
		{`date("2023-04-23T00:30:00.000+0100", "2006-01-02T15:04:05-0700", "America/Chicago").Format("2006-01-02")`, "2023-04-23"},
		{`date("2023-04-23T00:30:00", "2006-01-02T15:04:05", "America/Chicago").Format("2006-01-02")`, "2023-04-23"},
		{`date("2023-04-23", "2006-01-02", "America/Chicago").Format("2006-01-02")`, "2023-04-23"},
		{`timezone("UTC").String()`, "UTC"},
		{`timezone("Europe/Moscow").String()`, "Europe/Moscow"},
		{`first(ArrayOfString)`, "foo"},
		{`first(ArrayOfInt)`, 1},
		{`first(ArrayOfAny)`, 1},
		{`first([])`, nil},
		{`last(ArrayOfString)`, "baz"},
		{`last(ArrayOfInt)`, 3},
		{`last(ArrayOfAny)`, true},
		{`last([])`, nil},
		{`get(ArrayOfString, 1)`, "bar"},
		{`get(ArrayOfString, 99)`, nil},
		{`get(ArrayOfInt, 1)`, 2},
		{`get(ArrayOfInt, -1)`, 3},
		{`get(ArrayOfAny, 1)`, "2"},
		{`get({foo: 1, bar: 2}, "foo")`, 1},
		{`get({foo: 1, bar: 2}, "unknown")`, nil},
		{`take(ArrayOfString, 2)`, []string{"foo", "bar"}},
		{`take(ArrayOfString, 99)`, []string{"foo", "bar", "baz"}},
		{`"foo" in keys({foo: 1, bar: 2})`, true},
		{`1 in values({foo: 1, bar: 2})`, true},
		{`len(toPairs({foo: 1, bar: 2}))`, 2},
		{`len(toPairs({}))`, 0},
		{`fromPairs([["foo", 1], ["bar", 2]])`, map[any]any{"foo": 1, "bar": 2}},
		{`fromPairs(toPairs({foo: 1, bar: 2}))`, map[any]any{"foo": 1, "bar": 2}},
		{`groupBy(1..9, # % 2)`, map[any][]any{0: {2, 4, 6, 8}, 1: {1, 3, 5, 7, 9}}},
		{`groupBy(1..9, # % 2)[0]`, []any{2, 4, 6, 8}},
		{`groupBy(1..3, # > 1)[true]`, []any{2, 3}},
		{`groupBy(1..3, # > 1 ? nil : "")[nil]`, []any{2, 3}},
		{`groupBy(ArrayOfFoo, .Value).a`, []any{mock.Foo{Value: "a"}}},
		{`reduce(1..9, # + #acc, 0)`, 45},
		{`reduce(1..9, # + #acc)`, 45},
		{`reduce([.5, 1.5, 2.5], # + #acc, 0)`, 4.5},
		{`reduce([], 5, 0)`, 0},
		{`reduce(10..1, # + #acc, 100)`, 100},
		{`reduce([], # + #acc, 42)`, 42},
		{`concat(ArrayOfString, ArrayOfInt)`, []any{"foo", "bar", "baz", 1, 2, 3}},
		{`concat(PtrArrayWithNil, [nil])`, []any{42, nil}},
		{`flatten([["a", "b"], [1, 2]])`, []any{"a", "b", 1, 2}},
		{`flatten([["a", "b"], [1, 2, [3, 4]]])`, []any{"a", "b", 1, 2, 3, 4}},
		{`flatten([["a", "b"], [1, 2, [3, [[[["c", "d"], "e"]]], 4]]])`, []any{"a", "b", 1, 2, 3, "c", "d", "e", 4}},
		{`uniq([1, 15, "a", 2, 3, 5, 2, "a", 2, "b"])`, []any{1, 15, "a", 2, 3, 5, "b"}},
		{`uniq([[1, 2], "a", 2, 3, [1, 2], [1, 3]])`, []any{[]any{1, 2}, "a", 2, 3, []any{1, 3}}},
		{`merge({"a": 1}, {"b": 2})`, map[any]any{"a": 1, "b": 2}},
		{`merge({"a": 1, "b": 2}, {"b": 3})`, map[any]any{"a": 1, "b": 3}},
		{`merge({"a": 1}, {"b": 2}, {"c": 3})`, map[any]any{"a": 1, "b": 2, "c": 3}},
		{`merge({"a": 1}, {"a": 2})`, map[any]any{"a": 2}},
		{`merge({}, {"a": 1})`, map[any]any{"a": 1}},
		{`merge({"a": 1}, {})`, map[any]any{"a": 1}},
	}

	for _, test := range tests {
		t.Run(test.input, func(t *testing.T) {
			program, err := expr.Compile(test.input, expr.Env(env))
			require.NoError(t, err)

			out, err := expr.Run(program, env)
			require.NoError(t, err)
			assert.Equal(t, test.want, out)
		})
	}
}

func TestBuiltin_get_struct_non_string_key(t *testing.T) {
	type anyEnv struct{ Foo any }
	env := anyEnv{Foo: mock.Foo{Value: "a"}}

	program, err := expr.Compile(`get(Foo, 1)`, expr.Env(env))
	require.NoError(t, err)

	out, err := expr.Run(program, env)
	require.NoError(t, err)
	require.Nil(t, out)
}

func TestBuiltin_works_with_any(t *testing.T) {
	config := map[string]struct {
		arity int
	}{
		"now":    {0},
		"get":    {2},
		"take":   {2},
		"sortBy": {2},
		"merge":  {2},
	}

	for _, b := range builtin.Builtins {
		if b.Predicate {
			continue
		}
		t.Run(b.Name, func(t *testing.T) {
			arity := 1
			if c, ok := config[b.Name]; ok {
				arity = c.arity
			}
			if len(b.Types) > 0 {
				arity = b.Types[0].NumIn()
			}
			args := make([]string, arity)
			for i := 1; i <= arity; i++ {
				args[i-1] = fmt.Sprintf("arg%d", i)
			}
			_, err := expr.Compile(fmt.Sprintf(`%s(%s)`, b.Name, strings.Join(args, ", "))) // expr.Env(env) is not needed
			assert.NoError(t, err)
		})
	}
}

func TestBuiltin_errors(t *testing.T) {
	var errorTests = []struct {
		input string
		err   string
	}{
		{`len()`, `invalid number of arguments (expected 1, got 0)`},
		{`len(1)`, `invalid argument for len (type int)`},
		{`join([1, 2])`, `invalid argument for join (type int)`},
		{`abs()`, `invalid number of arguments (expected 1, got 0)`},
		{`abs(1, 2)`, `invalid number of arguments (expected 1, got 2)`},
		{`abs("foo")`, `invalid argument for abs (type string)`},
		{`log2()`, `invalid number of arguments (expected 1, got 0)`},
		{`log2("foo")`, `invalid argument for log2 (type string)`},
		{`int()`, `invalid number of arguments (expected 1, got 0)`},
		{`int(1, 2)`, `invalid number of arguments (expected 1, got 2)`},
		{`float()`, `invalid number of arguments (expected 1, got 0)`},
		{`float(1, 2)`, `invalid number of arguments (expected 1, got 2)`},
		{`int8()`, `invalid number of arguments (expected 1, got 0)`},
		{`uint64(1, 2)`, `invalid number of arguments (expected 1, got 2)`},
		{`int16([1])`, `invalid argument for int16 (type []interface {})`},
		{`int8(128)`, `128 overflows int8`},
		{`int8(-129)`, `-129 overflows int8`},
		{`uint8(-1)`, `-1 overflows uint8`},
		{`uint16(70000)`, `70000 overflows uint16`},
		{`int32(1e10)`, `1e+10 overflows int32`},
		{`uint(-0.5 - 1)`, `-1.5 overflows uint`},
		{`float32(1e300)`, `1e+300 overflows float32`},
		{`uint8("256")`, `invalid operation: uint8(256)`},
		{`int64("abc")`, `invalid operation: int64(abc)`},
		{`string(1, 2)`, `too many arguments to call string`},
		{`trim()`, `not enough arguments to call trim`},
		{`max()`, `not enough arguments to call max`},
		{`max(1, "2")`, `invalid argument for max (type string)`},
		{`max([1, "2"])`, `invalid argument for max (type string)`},
		{`min()`, `not enough arguments to call min`},
		{`min(1, "2")`, `invalid argument for min (type string)`},
		{`min([1, "2"])`, `invalid argument for min (type string)`},
		{`median(1..9, "t")`, "invalid argument for median (type string)"},
		{`mean("s", 1..9)`, "invalid argument for mean (type string)"},
		{`duration("error")`, `invalid duration`},
		{`date("error")`, `invalid date`},
		{`get()`, `invalid number of arguments (expected 2, got 0)`},
		{`get(1, 2)`, `type int does not support indexing`},
		{`take([1, 2, 3], -1)`, "cannot take negative number of elements (got -1)"},
		{`bitnot("1")`, "cannot use string as argument (type int) to call bitnot  (1:8)"},
		{`bitand("1", 1)`, "cannot use string as argument (type int) to call bitand  (1:8)"},
		{`"10" | bitor(1)`, "cannot use string as argument (type int) to call bitor  (1:1)"},
		{`bitshr("5", 1)`, "cannot use string as argument (type int) to call bitshr  (1:8)"},
		{`bitshr(-5, -2)`, "invalid operation: negative shift count -2 (type int) (1:1)"},
		{`bitshl(1, -1)`, "invalid operation: negative shift count -1 (type int) (1:1)"},
		{`bitushr(-5, -2)`, "invalid operation: negative shift count -2 (type int) (1:1)"},
		{`now(nil)`, "invalid number of arguments (expected 0, got 1)"},
		{`date(nil)`, "interface {} is nil, not string (1:1)"},
		{`timezone(nil)`, "cannot use nil as argument (type string) to call timezone (1:10)"},
		{`flatten([1, 2], [3, 4])`, "invalid number of arguments (expected 1, got 2)"},
		{`flatten(1)`, "cannot flatten int"},
		{`fromJSON("5e2482")`, "cannot unmarshal number"},
		{`merge()`, "invalid number of arguments (expected at least 2, got 0)"},
		{`merge({"a": 1})`, "invalid number of arguments (expected at least 2, got 1)"},
		{`merge(1, {"a": 1})`, "cannot merge int"},
		{`merge({"a": 1}, 2)`, "cannot merge int"},
		{`fromPairs([[[1, 2], 3]])`, "cannot use []interface {} as a key for fromPairs: type is not comparable"},
	}
	for _, test := range errorTests {
		t.Run(test.input, func(t *testing.T) {
			program, err := expr.Compile(test.input)
			if err != nil {
				assert.Error(t, err)
				assert.Contains(t, err.Error(), test.err)
			} else {
				_, err = expr.Run(program, nil)
				assert.Error(t, err)
				assert.Contains(t, err.Error(), test.err)
			}
		})
	}
}

// The checker does not check arguments of a call on an unknown value, so a
// builtin with a wrong number of arguments there must fail with a clean error.
func TestBuiltin_wrong_number_of_arguments_unchecked(t *testing.T) {
	env := map[string]any{"fn": func() any { return nil }}
	tests := []struct {
		input string
		err   string
	}{
		{`fn().N(join())`, "invalid number of arguments for join (expected 1 or 2, got 0)"},
		{`fn().N(indexOf("a"))`, "invalid number of arguments for indexOf (expected 2, got 1)"},
		{`fn().N(repeat("a"))`, "invalid number of arguments for repeat (expected 2, got 1)"},
		{`fn().N(toJSON())`, "invalid number of arguments for toJSON (expected 1, got 0)"},
		{`fn().N(date())`, "invalid number of arguments for date (expected at least 1, got 0)"},
		{`fn().N(upper())`, "invalid number of arguments for upper (expected 1, got 0)"},
		{`fn().N(max())`, "invalid number of arguments for max (expected at least 1, got 0)"},
		{`fn().N(min())`, "invalid number of arguments for min (expected at least 1, got 0)"},
		{`fn().N(mean())`, "invalid number of arguments for mean (expected at least 1, got 0)"},
		{`fn().N(median())`, "invalid number of arguments for median (expected at least 1, got 0)"},
		{`fn().N(first())`, "invalid number of arguments for first (expected 1, got 0)"},
		{`fn().N(last())`, "invalid number of arguments for last (expected 1, got 0)"},
	}
	for _, test := range tests {
		t.Run(test.input, func(t *testing.T) {
			program, err := expr.Compile(test.input, expr.Env(env))
			require.NoError(t, err)

			_, err = expr.Run(program, env)
			require.Error(t, err)
			assert.Equal(t, test.err, strings.Split(err.Error(), " (1:")[0])
		})
	}
}

// Extra arguments of a Fast builtin in an unchecked call must not stay on the
// stack and leak into the surrounding expression.
func TestBuiltin_fast_extra_arguments_unchecked(t *testing.T) {
	env := map[string]any{
		"x":  "X",
		"fn": func() any { return identity{} },
	}
	program, err := expr.Compile(`x + fn().N(upper("a", "b"))`, expr.Env(env))
	require.NoError(t, err)

	out, err := expr.Run(program, env)
	require.NoError(t, err)
	assert.Equal(t, "XB", out)
}

type identity struct{}

func (identity) N(v any) any { return v }

func TestBuiltin_date_location_only(t *testing.T) {
	_, err := expr.Compile(`date(timezone("UTC"))`)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid number of arguments (expected at least 2, got 1)")
}

func TestBuiltin_env_not_callable(t *testing.T) {
	code := `$env(''matches'i'?t:get().UTC())`
	env := map[string]any{"t": 1}

	_, err := expr.Compile(code, expr.Env(env))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "is not callable")
}

func TestBuiltin_types(t *testing.T) {
	env := map[string]any{
		"num":           42,
		"str":           "foo",
		"ArrayOfString": []string{"foo", "bar", "baz"},
		"ArrayOfInt":    []int{1, 2, 3},
	}

	tests := []struct {
		input string
		want  reflect.Kind
	}{
		{`get(ArrayOfString, 0)`, reflect.String},
		{`get(ArrayOfInt, 0)`, reflect.Int},
		{`first(ArrayOfString)`, reflect.String},
		{`first(ArrayOfInt)`, reflect.Int},
		{`last(ArrayOfString)`, reflect.String},
		{`last(ArrayOfInt)`, reflect.Int},
		{`get($env, 'str')`, reflect.String},
		{`get($env, 'num')`, reflect.Int},
		{`get($env, 'ArrayOfString')`, reflect.Slice},
	}

	for _, test := range tests {
		t.Run(test.input, func(t *testing.T) {
			tree, err := parser.Parse(test.input)
			require.NoError(t, err)

			rtype, err := checker.Check(tree, conf.New(env))
			require.NoError(t, err)
			require.True(t, rtype.Kind() == test.want, fmt.Sprintf("expected %s, got %s", test.want, rtype.Kind()))
		})
	}
}

func TestBuiltin_memory_limits(t *testing.T) {
	tests := []struct {
		input string
	}{
		{`repeat("\xc4<\xc4\xc4\xc4",10009999990)`},
	}

	for _, test := range tests {
		t.Run(test.input, func(t *testing.T) {
			timeout := make(chan bool, 1)
			go func() {
				time.Sleep(time.Second)
				timeout <- true
			}()

			done := make(chan bool, 1)
			go func() {
				_, err := expr.Eval(test.input, nil)
				assert.Error(t, err)
				assert.Contains(t, err.Error(), "memory budget exceeded")
				done <- true
			}()

			select {
			case <-done:
				// Success.
			case <-timeout:
				t.Fatal("timeout")
			}
		})
	}
}

func TestBuiltin_allow_builtins_override(t *testing.T) {
	t.Run("via env var", func(t *testing.T) {
		for _, name := range builtin.Names {
			t.Run(name, func(t *testing.T) {
				env := map[string]any{
					name: "hello world",
				}
				program, err := expr.Compile(name, expr.Env(env))
				require.NoError(t, err)

				out, err := expr.Run(program, env)
				require.NoError(t, err)
				assert.Equal(t, "hello world", out)
			})
		}
	})
	t.Run("via env func", func(t *testing.T) {
		for _, name := range builtin.Names {
			t.Run(name, func(t *testing.T) {
				env := map[string]any{
					name: func() int { return 1 },
				}
				program, err := expr.Compile(fmt.Sprintf("%s()", name), expr.Env(env))
				require.NoError(t, err)

				out, err := expr.Run(program, env)
				require.NoError(t, err)
				assert.Equal(t, 1, out)
			})
		}
	})
	t.Run("via expr.Function", func(t *testing.T) {
		for _, name := range builtin.Names {
			t.Run(name, func(t *testing.T) {
				fn := expr.Function(name,
					func(params ...any) (any, error) {
						return 42, nil
					},
					new(func() int),
				)
				program, err := expr.Compile(fmt.Sprintf("%s()", name), fn)
				require.NoError(t, err)

				out, err := expr.Run(program, nil)
				require.NoError(t, err)
				assert.Equal(t, 42, out)
			})
		}
	})
	t.Run("via expr.Function as pipe", func(t *testing.T) {
		for _, name := range builtin.Names {
			t.Run(name, func(t *testing.T) {
				fn := expr.Function(name,
					func(params ...any) (any, error) {
						return 42, nil
					},
					new(func(s string) int),
				)
				program, err := expr.Compile(fmt.Sprintf("'str' | %s()", name), fn)
				require.NoError(t, err)

				out, err := expr.Run(program, nil)
				require.NoError(t, err)
				assert.Equal(t, 42, out)
			})
		}
	})
}

func TestBuiltin_override_and_still_accessible(t *testing.T) {
	env := map[string]any{
		"len": func() int { return 42 },
		"all": []int{1, 2, 3},
	}

	program, err := expr.Compile(`::all(all, #>0) && len() == 42 && ::len(all) == 3`, expr.Env(env))
	require.NoError(t, err)

	out, err := expr.Run(program, env)
	require.NoError(t, err)
	assert.Equal(t, true, out)
}

func TestBuiltin_DisableBuiltin(t *testing.T) {
	t.Run("via env", func(t *testing.T) {
		for _, b := range builtin.Builtins {
			if b.Predicate {
				continue // TODO: allow to disable predicates
			}
			t.Run(b.Name, func(t *testing.T) {
				env := map[string]any{
					b.Name: func() int { return 42 },
				}
				program, err := expr.Compile(b.Name+"()", expr.Env(env), expr.DisableBuiltin(b.Name))
				require.NoError(t, err)

				out, err := expr.Run(program, env)
				require.NoError(t, err)
				assert.Equal(t, 42, out)
			})
		}
	})
	t.Run("via expr.Function", func(t *testing.T) {
		for _, b := range builtin.Builtins {
			if b.Predicate {
				continue // TODO: allow to disable predicates
			}
			t.Run(b.Name, func(t *testing.T) {
				fn := expr.Function(b.Name,
					func(params ...any) (any, error) {
						return 42, nil
					},
					new(func() int),
				)
				program, err := expr.Compile(b.Name+"()", fn, expr.DisableBuiltin(b.Name))
				require.NoError(t, err)

				out, err := expr.Run(program, nil)
				require.NoError(t, err)
				assert.Equal(t, 42, out)
			})
		}
	})
}

func TestBuiltin_DisableAllBuiltins(t *testing.T) {
	_, err := expr.Compile(`len("foo")`, expr.Env(nil), expr.DisableAllBuiltins())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unknown name len")
}

func TestBuiltin_DisableBuiltin_predicates(t *testing.T) {
	env := map[string]any{"xs": []int{1, 2, 3}}
	for _, name := range []string{"all", "none", "any", "one", "filter", "map", "count", "sum", "find", "findIndex", "findLast", "findLastIndex", "groupBy", "sortBy", "reduce"} {
		t.Run(name, func(t *testing.T) {
			code := name + "(xs, # > 0)"
			_, err := expr.Compile(code, expr.Env(env), expr.DisableBuiltin(name))
			require.Error(t, err)
			assert.Contains(t, err.Error(), "unknown name "+name)

			_, err = expr.Compile(code, expr.Env(env), expr.DisableAllBuiltins())
			require.Error(t, err)
			assert.Contains(t, err.Error(), "unknown name "+name)

			_, err = expr.Compile(code, expr.Env(env), expr.DisableAllBuiltins(), expr.EnableBuiltin(name))
			require.NoError(t, err)
		})
	}
}

func TestBuiltin_EnableBuiltin(t *testing.T) {
	t.Run("via env", func(t *testing.T) {
		env := map[string]any{
			"repeat": func() string { return "repeat" },
		}
		program, err := expr.Compile(`len(repeat())`, expr.Env(env), expr.DisableAllBuiltins(), expr.EnableBuiltin("len"))
		require.NoError(t, err)

		out, err := expr.Run(program, env)
		require.NoError(t, err)
		assert.Equal(t, 6, out)
	})
	t.Run("via expr.Function", func(t *testing.T) {
		fn := expr.Function("repeat",
			func(params ...any) (any, error) {
				return "repeat", nil
			},
			new(func() string),
		)
		program, err := expr.Compile(`len(repeat())`, fn, expr.DisableAllBuiltins(), expr.EnableBuiltin("len"))
		require.NoError(t, err)

		out, err := expr.Run(program, nil)
		require.NoError(t, err)
		assert.Equal(t, 6, out)
	})
}

func TestBuiltin_type(t *testing.T) {
	type Foo struct{}
	var b any = 1
	var a any = &b
	tests := []struct {
		obj  any
		want string
	}{
		{nil, "nil"},
		{true, "bool"},
		{1, "int"},
		{int8(1), "int"},
		{uint(1), "uint"},
		{1.0, "float"},
		{float32(1.0), "float"},
		{"string", "string"},
		{[]string{"foo", "bar"}, "array"},
		{map[string]any{"foo": "bar"}, "map"},
		{func() {}, "func"},
		{time.Now(), "time.Time"},
		{time.Second, "time.Duration"},
		{Foo{}, "github.com/expr-lang/expr/builtin_test.Foo"},
		{struct{}{}, "struct"},
		{a, "int"},
	}
	for _, test := range tests {
		t.Run(test.want, func(t *testing.T) {
			env := map[string]any{
				"obj": test.obj,
			}
			program, err := expr.Compile(`type(obj)`, expr.Env(env))
			require.NoError(t, err)

			out, err := expr.Run(program, env)
			require.NoError(t, err)
			assert.Equal(t, test.want, out)
		})
	}
}

func TestBuiltin_reverse(t *testing.T) {
	env := map[string]any{
		"ArrayOfString": []string{"foo", "bar", "baz"},
		"ArrayOfInt":    []int{2, 1, 3},
		"ArrayOfFloat":  []float64{3.0, 2.0, 1.0},
		"ArrayOfFoo":    []mock.Foo{{Value: "c"}, {Value: "a"}, {Value: "b"}},
	}
	tests := []struct {
		input string
		want  any
	}{
		{`reverse([])`, []any{}},
		{`reverse(ArrayOfInt)`, []any{3, 1, 2}},
		{`reverse(ArrayOfFloat)`, []any{1.0, 2.0, 3.0}},
		{`reverse(ArrayOfFoo)`, []any{mock.Foo{Value: "b"}, mock.Foo{Value: "a"}, mock.Foo{Value: "c"}}},
		{`reverse([[1,2], [2,2]])`, []any{[]any{2, 2}, []any{1, 2}}},
		{`reverse(reverse([[1,2], [2,2]]))`, []any{[]any{1, 2}, []any{2, 2}}},
		{`reverse([{"test": true}, {id:4}, {name: "value"}])`, []any{map[string]any{"name": "value"}, map[string]any{"id": 4}, map[string]any{"test": true}}},
	}

	for _, test := range tests {
		t.Run(test.input, func(t *testing.T) {
			program, err := expr.Compile(test.input, expr.Env(env))
			require.NoError(t, err)

			out, err := expr.Run(program, env)
			require.NoError(t, err)
			assert.Equal(t, test.want, out)
		})
	}
}

func TestBuiltin_sort(t *testing.T) {
	env := map[string]any{
		"ArrayOfString": []string{"foo", "bar", "baz"},
		"ArrayOfInt":    []int{3, 2, 1},
		"ArrayOfFloat":  []float64{3.0, 2.0, 1.0},
		"ArrayOfFoo":    []mock.Foo{{Value: "c"}, {Value: "a"}, {Value: "b"}},
	}
	tests := []struct {
		input string
		want  any
	}{
		{`sort([])`, []any{}},
		{`sort(ArrayOfInt)`, []any{1, 2, 3}},
		{`sort(ArrayOfFloat)`, []any{1.0, 2.0, 3.0}},
		{`sort(ArrayOfInt, 'desc')`, []any{3, 2, 1}},
		{`sortBy(ArrayOfFoo, .Value)`, []any{mock.Foo{Value: "a"}, mock.Foo{Value: "b"}, mock.Foo{Value: "c"}}},
		{`sortBy([{id: "a"}, {id: "b"}], .id, "desc")`, []any{map[string]any{"id": "b"}, map[string]any{"id": "a"}}},
	}

	for _, test := range tests {
		t.Run(test.input, func(t *testing.T) {
			program, err := expr.Compile(test.input, expr.Env(env))
			require.NoError(t, err)

			out, err := expr.Run(program, env)
			require.NoError(t, err)
			assert.Equal(t, test.want, out)
		})
	}
}

func TestBuiltin_sort_i64(t *testing.T) {
	env := map[string]any{
		"array": []int{1, 2, 3},
		"i64":   int64(1),
	}

	program, err := expr.Compile(`sort(map(array, i64))`, expr.Env(env))
	require.NoError(t, err)

	out, err := expr.Run(program, env)
	require.NoError(t, err)
	assert.Equal(t, []any{int64(1), int64(1), int64(1)}, out)
}

func TestBuiltin_bitOpsFunc(t *testing.T) {
	tests := []struct {
		input string
		want  int
	}{
		{`bitnot(156)`, -157},
		{`bitand(bitnot(156), 255)`, 99},
		{`bitor(987, -123)`, -33},
		{`bitxor(15, 32)`, 47},
		{`bitshl(39, 3)`, 312},
		{`bitshr(5, 1)`, 2},
		{`bitushr(-5, 2)`, int((math.MaxUint - 4) >> 2)}, // uint(-5) >> 2
		{`bitnand(35, 9)`, 34},
	}

	for _, test := range tests {
		t.Run(test.input, func(t *testing.T) {
			program, err := expr.Compile(test.input, expr.Env(nil))
			require.NoError(t, err)

			out, err := expr.Run(program, nil)
			fmt.Printf("%v : %v", test.input, out)
			require.NoError(t, err)
			assert.Equal(t, test.want, out)
		})
	}
}

type customInt int

func Test_int_unwraps_underlying_value(t *testing.T) {
	env := map[string]any{
		"customInt": customInt(42),
	}
	program, err := expr.Compile(`int(customInt) == 42`, expr.Env(env))
	require.NoError(t, err)

	out, err := expr.Run(program, env)
	require.NoError(t, err)
	assert.Equal(t, true, out)
}

func TestBuiltin_with_deref(t *testing.T) {
	x := 42
	arr := []int{1, 2, 3}
	arrStr := []string{"1", "2", "3"}
	m := map[string]any{"a": 1, "b": 2}
	jsonString := `["1"]`
	str := "1,2,3"
	env := map[string]any{
		"x":      &x,
		"arr":    &arr,
		"arrStr": &arrStr,
		"m":      &m,
		"json":   &jsonString,
		"str":    &str,
	}

	tests := []struct {
		input string
		want  any
	}{
		{`all(arr, # > 0)`, true},
		{`none(arr, # < 0)`, true},
		{`any(arr, # > 0)`, true},
		{`one(arr, # > 2)`, true},
		{`filter(arr, # > 0)`, []any{1, 2, 3}},
		{`map(arr, # * #)`, []any{1, 4, 9}},
		{`count(arr, # > 0)`, 3},
		{`sum(arr)`, 6},
		{`find(arr, # > 0)`, 1},
		{`findIndex(arr, # > 1)`, 1},
		{`findLast(arr, # > 0)`, 3},
		{`findLastIndex(arr, # > 0)`, 2},
		{`groupBy(arr, # % 2 == 0)`, map[any][]any{false: {1, 3}, true: {2}}},
		{`sortBy(arr, -#)`, []any{3, 2, 1}},
		{`reduce(arr, # + #acc, x)`, 6 + 42},
		{`ceil(x)`, 42.0},
		{`floor(x)`, 42.0},
		{`round(x)`, 42.0},
		{`int(x)`, 42},
		{`float(x)`, 42.0},
		{`abs(x)`, 42},
		{`first(arr)`, 1},
		{`last(arr)`, 3},
		{`take(arr, 1)`, []int{1}},
		{`take(arr, x)`, []int{1, 2, 3}},
		{`'a' in keys(m)`, true},
		{`1 in values(m)`, true},
		{`len(arr)`, 3},
		{`type(arr)`, "array"},
		{`type(m)`, "map"},
		{`reverse(arr)`, []any{3, 2, 1}},
		{`uniq(arr)`, []any{1, 2, 3}},
		{`concat(arr, arr)`, []any{1, 2, 3, 1, 2, 3}},
		{`flatten([arr, [arr]])`, []any{1, 2, 3, 1, 2, 3}},
		{`flatten(arr)`, []any{1, 2, 3}},
		{`toJSON(arr)`, "[\n  1,\n  2,\n  3\n]"},
		{`fromJSON(json)`, []any{"1"}},
		{`split(str, ",")`, []string{"1", "2", "3"}},
		{`join(arrStr, ",")`, "1,2,3"},
	}

	for _, test := range tests {
		t.Run(test.input, func(t *testing.T) {
			program, err := expr.Compile(test.input, expr.Env(env))
			require.NoError(t, err)
			println(program.Disassemble())

			out, err := expr.Run(program, env)
			require.NoError(t, err)
			assert.Equal(t, test.want, out)

			out, err = expr.Eval(test.input, env)
			require.NoError(t, err)
			assert.Equal(t, test.want, out)
		})
	}
}

func TestBuiltin_flatten_recursion(t *testing.T) {
	var s []any
	s = append(s, &s) // s contains a pointer to itself

	env := map[string]any{
		"arr": s,
	}

	program, err := expr.Compile("flatten(arr)", expr.Env(env))
	require.NoError(t, err)

	_, err = expr.Run(program, env)
	require.Error(t, err)
	assert.Contains(t, err.Error(), builtin.ErrorMaxDepth.Error())
}

func TestBuiltin_flatten_recursion_slice(t *testing.T) {
	s := make([]any, 1)
	s[0] = s

	env := map[string]any{
		"arr": s,
	}

	program, err := expr.Compile("flatten(arr)", expr.Env(env))
	require.NoError(t, err)

	_, err = expr.Run(program, env)
	require.Error(t, err)
	assert.Contains(t, err.Error(), builtin.ErrorMaxDepth.Error())
}

func TestBuiltin_numerical_recursion(t *testing.T) {
	s := make([]any, 1)
	s[0] = s

	env := map[string]any{
		"arr": s,
	}

	tests := []string{
		"max(arr)",
		"min(arr)",
		"mean(arr)",
		"median(arr)",
	}

	for _, input := range tests {
		t.Run(input, func(t *testing.T) {
			program, err := expr.Compile(input, expr.Env(env))
			require.NoError(t, err)

			_, err = expr.Run(program, env)
			require.Error(t, err)
			assert.Contains(t, err.Error(), builtin.ErrorMaxDepth.Error())
		})
	}
}

func TestBuiltin_recursion_custom_max_depth(t *testing.T) {
	originalMaxDepth := builtin.MaxDepth
	defer func() {
		builtin.MaxDepth = originalMaxDepth
	}()

	// Set a small depth limit
	builtin.MaxDepth = 2

	// Create a deeply nested array (depth 5)
	// [1, [2, [3, [4, [5]]]]]
	arr := []any{1, []any{2, []any{3, []any{4, []any{5}}}}}

	env := map[string]any{
		"arr": arr,
	}

	t.Run("flatten exceeds max depth", func(t *testing.T) {
		program, err := expr.Compile("flatten(arr)", expr.Env(env))
		require.NoError(t, err)

		_, err = expr.Run(program, env)
		require.Error(t, err)
		assert.Contains(t, err.Error(), builtin.ErrorMaxDepth.Error())
	})

	t.Run("flatten within max depth", func(t *testing.T) {
		// Depth 2: [1, [2]]
		shallowArr := []any{1, []any{2}}
		envShallow := map[string]any{"arr": shallowArr}
		program, err := expr.Compile("flatten(arr)", expr.Env(envShallow))
		require.NoError(t, err)

		_, err = expr.Run(program, envShallow)
		require.NoError(t, err)
	})
}

func TestAbs_UnsignedIntegers(t *testing.T) {
	// Test that abs() correctly handles unsigned integers
	// Unsigned integers are always non-negative, so abs() should return them unchanged
	tests := []struct {
		name  string
		env   map[string]any
		expr  string
		want  any
	}{
		{"uint", map[string]any{"x": uint(42)}, "abs(x)", uint(42)},
		{"uint8", map[string]any{"x": uint8(42)}, "abs(x)", uint8(42)},
		{"uint16", map[string]any{"x": uint16(42)}, "abs(x)", uint16(42)},
		{"uint32", map[string]any{"x": uint32(42)}, "abs(x)", uint32(42)},
		{"uint64", map[string]any{"x": uint64(42)}, "abs(x)", uint64(42)},
		{"uint zero", map[string]any{"x": uint(0)}, "abs(x)", uint(0)},
		{"uint8 zero", map[string]any{"x": uint8(0)}, "abs(x)", uint8(0)},
		{"uint16 zero", map[string]any{"x": uint16(0)}, "abs(x)", uint16(0)},
		{"uint32 zero", map[string]any{"x": uint32(0)}, "abs(x)", uint32(0)},
		{"uint64 zero", map[string]any{"x": uint64(0)}, "abs(x)", uint64(0)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			program, err := expr.Compile(tt.expr, expr.Env(tt.env))
			require.NoError(t, err)

			result, err := expr.Run(program, tt.env)
			require.NoError(t, err)
			assert.Equal(t, tt.want, result)
		})
	}
}

func TestReverseRemainingBudget(t *testing.T) {
	reverse := builtin.Builtins[builtin.Index["reverse"]].Safe
	tests := []struct {
		name     string
		input    any
		limit    uint
		want     []any
		exceeded bool
	}{
		{"slice_below", []int{1, 2, 3}, 2, nil, true},
		{"slice_exact", []int{1, 2, 3}, 3, nil, true},
		{"slice_above", []int{1, 2, 3}, 4, []any{3, 2, 1}, false},
		{"array_exact", [3]string{"a", "b", "c"}, 3, nil, true},
		{"array_above", [3]string{"a", "b", "c"}, 4, []any{"c", "b", "a"}, false},
		{"nil_slice_zero", []int(nil), 0, nil, true},
		{"nil_slice_one", []int(nil), 1, []any{}, false},
		{"empty_array_zero", [0]int{}, 0, nil, true},
		{"empty_array_one", [0]int{}, 1, []any{}, false},
		{"interface_slice", []any{nil, "a", 1}, 4, []any{1, "a", nil}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, mem, err := reverse(tt.limit, tt.input)
			if tt.exceeded {
				if !errors.Is(err, budget.ErrExceeded) || got != nil || mem != 0 {
					t.Fatalf("got (%v,%d,%v), want nil,0,budget error", got, mem, err)
				}
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
			require.Equal(t, uint(len(tt.want)), mem)
		})
	}
	for _, args := range [][]any{nil, {1, 2}, {1}, {nil}} {
		_, _, err := reverse(0, args...)
		if err == nil || errors.Is(err, budget.ErrExceeded) {
			t.Errorf("invalid arguments %v: %v", args, err)
		}
	}
}

func TestBuiltin_number_conversions_from_env(t *testing.T) {
	env := map[string]any{
		"u64": uint64(300),
		"i64": int64(-5),
		"f32": float32(2.5),
		"big": uint64(math.MaxUint64),
		"any": any(int8(7)),
	}
	tests := []struct {
		input string
		want  any
	}{
		{`uint16(u64)`, uint16(300)},
		{`int32(i64)`, int32(-5)},
		{`float64(f32)`, 2.5},
		{`int(int8(any))`, 7},
		{`uint64(big)`, uint64(math.MaxUint64)},
	}
	for _, test := range tests {
		t.Run(test.input, func(t *testing.T) {
			out, err := expr.Eval(test.input, env)
			require.NoError(t, err)
			assert.Equal(t, test.want, out)
		})
	}

	errorTests := []struct {
		input string
		err   string
	}{
		{`uint8(u64)`, `300 overflows uint8`},
		{`uint(i64)`, `-5 overflows uint`},
		{`int64(big)`, `18446744073709551615 overflows int64`},
	}
	for _, test := range errorTests {
		t.Run(test.input, func(t *testing.T) {
			_, err := expr.Eval(test.input, env)
			require.Error(t, err)
			assert.Contains(t, err.Error(), test.err)
		})
	}
}
