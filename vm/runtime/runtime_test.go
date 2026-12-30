package runtime

import (
	"reflect"
	"testing"
	"time"

	"github.com/expr-lang/expr/internal/testify/require"
)

type Namer interface {
	Name() string
}

type IntHolder interface {
	Int() int
}

type ConcreteWithName struct {
	Title string
}

func (ConcreteWithName) Name() string { return "" }

type ConcreteWithSkippedField struct {
	Title string `expr:"-"`
}

func (ConcreteWithSkippedField) Name() string { return "" }

type ConcreteEmptyStruct struct{}

func (ConcreteEmptyStruct) Name() string { return "" }

type ConcreteInt int

func (ConcreteInt) Int() int { return 0 }

type ConcreteWithEmbeddedInterface struct {
	Namer
}

func (ConcreteWithEmbeddedInterface) Int() int { return 0 }

type EmbeddedInterfaceOnly struct {
	Namer
}

type EmbeddedNilPointerOnly struct {
	*ConcreteWithName
}

type EmbeddedStructWithInterface struct {
	EmbeddedInterfaceOnly
}

type EmbeddedIntHolder struct {
	IntHolder
}

type PlainStruct struct {
	Title string
}

func TestFetchFromEmbeddedInterfaces(t *testing.T) {
	tests := []struct {
		name      string
		input     any
		fieldName string
		want      any
		ok        bool
	}{
		{
			name:      "no anonymous fields",
			input:     PlainStruct{Title: "ignored"},
			fieldName: "Title",
			ok:        false,
		},
		{
			name: "embedded interface with field on concrete struct",
			input: EmbeddedInterfaceOnly{
				Namer: ConcreteWithName{Title: "hello"},
			},
			fieldName: "Title",
			want:      "hello",
			ok:        true,
		},
		{
			name: "embedded interface, concrete missing field",
			input: EmbeddedInterfaceOnly{
				Namer: ConcreteWithName{Title: "hello"},
			},
			fieldName: "Missing",
			ok:        false,
		},
		{
			name: "embedded interface holding pointer to struct",
			input: EmbeddedInterfaceOnly{
				Namer: &ConcreteWithName{Title: "pointer"},
			},
			fieldName: "Title",
			want:      "pointer",
			ok:        true,
		},
		{
			name:      "embedded interface with nil concrete value",
			input:     EmbeddedInterfaceOnly{Namer: nil},
			fieldName: "Title",
			ok:        false,
		},
		{
			name:      "embedded nil pointer to struct",
			input:     EmbeddedNilPointerOnly{ConcreteWithName: nil},
			fieldName: "Title",
			ok:        false,
		},
		{
			name: "embedded struct containing embedded interface with field",
			input: EmbeddedStructWithInterface{
				EmbeddedInterfaceOnly: EmbeddedInterfaceOnly{
					Namer: ConcreteWithName{Title: "nested"},
				},
			},
			fieldName: "Title",
			want:      "nested",
			ok:        true,
		},
		{
			name: "embedded interface whose concrete embeds another interface",
			input: EmbeddedIntHolder{
				IntHolder: ConcreteWithEmbeddedInterface{
					Namer: ConcreteWithName{Title: "deep"},
				},
			},
			fieldName: "Title",
			want:      "deep",
			ok:        true,
		},
		{
			name: "embedded interface with non-struct concrete value",
			input: EmbeddedIntHolder{
				IntHolder: ConcreteInt(5),
			},
			fieldName: "Title",
			ok:        false,
		},
		{
			name: "field is skipped via expr:\"-\" tag",
			input: EmbeddedInterfaceOnly{
				Namer: ConcreteWithSkippedField{Title: "hidden"},
			},
			fieldName: "Title",
			ok:        false,
		},
		{
			name: "embedded interface with empty concrete struct, recurses to nothing",
			input: EmbeddedInterfaceOnly{
				Namer: ConcreteEmptyStruct{},
			},
			fieldName: "Title",
			ok:        false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := FetchFromEmbeddedInterfaces(reflect.ValueOf(tt.input), tt.fieldName)
			require.Equal(t, tt.ok, ok)
			if tt.ok {
				require.Equal(t, tt.want, got)
			}
		})
	}
}

type nilEmbeddedInner struct{ Deep int }

type nilEmbeddedOuter struct{ *nilEmbeddedInner }

// A field behind a nil embedded pointer exists, but can't be read.
func TestStructField_nilEmbeddedPointer(t *testing.T) {
	require.True(t, In("Deep", nilEmbeddedOuter{&nilEmbeddedInner{Deep: 1}}))
	require.Equal(t, 1, Fetch(nilEmbeddedOuter{&nilEmbeddedInner{Deep: 1}}, "Deep"))

	require.True(t, In("Deep", nilEmbeddedOuter{}))
	func() {
		defer func() {
			require.Equal(t, "cannot fetch Deep from runtime.nilEmbeddedOuter", recover())
		}()
		Fetch(nilEmbeddedOuter{}, "Deep")
	}()
	_, ok := StructField(reflect.ValueOf(nilEmbeddedOuter{}), "Deep")
	require.False(t, ok)
}

func TestEqual_slicesWithoutGeneratedCase(t *testing.T) {
	t1 := time.Date(2024, 1, 1, 1, 0, 0, 0, time.FixedZone("x", 3600))
	t2 := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)

	tests := []struct {
		name string
		a, b any
		want bool
	}{
		{"bool slice equal", []bool{true, false}, []any{true, false}, true},
		{"bool slice reversed operands", []any{true, false}, []bool{true, false}, true},
		{"bool slice different", []bool{true}, []any{false}, false},
		{"bool slices", []bool{true}, []bool{true}, true},
		{"bool slice length", []bool{true}, []any{true, true}, false},
		{"nested typed slice", [][]int{{1}, {2, 3}}, []any{[]any{1}, []any{2, 3}}, true},
		{"nested typed slice mixed numbers", [][]int{{1}}, []any{[]any{1.0}}, true},
		{"nested typed slice different", [][]int{{1}}, []any{[]any{2}}, false},
		{"time slice same instant", []time.Time{t1}, []any{t2}, true},
		{"time slice different", []time.Time{t1}, []any{t2.Add(time.Second)}, false},
		{"array of bool", [1]bool{true}, []any{true}, true},
		{"slice and non-slice", []bool{true}, true, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, Equal(tt.a, tt.b))
		})
	}
}

func TestEqual_cyclicNestedSlice(t *testing.T) {
	cycle := func() [][]any {
		inner := make([]any, 1)
		outer := [][]any{inner}
		inner[0] = outer
		return outer
	}
	a, b := cycle(), cycle()
	require.True(t, Equal(a, a))
	require.True(t, Equal(a, b))
}
