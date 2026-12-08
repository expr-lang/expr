package builtin

import (
	"encoding"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"sync"

	"github.com/expr-lang/expr/internal/budget"
	"github.com/expr-lang/expr/internal/deref"
)

// sizeMode selects which encoder checkSize follows.
type sizeMode int

const (
	sizeJSON  sizeMode = iota // encoding/json, as in toJSON
	sizePrint                 // fmt's %v, as in string
)

var (
	jsonMarshalerType = reflect.TypeOf((*json.Marshaler)(nil)).Elem()
	textMarshalerType = reflect.TypeOf((*encoding.TextMarshaler)(nil)).Elem()
	stringerType      = reflect.TypeOf((*fmt.Stringer)(nil)).Elem()
	errorType         = reflect.TypeOf((*error)(nil)).Elem()
	formatterType     = reflect.TypeOf((*fmt.Formatter)(nil)).Elem()
)

// checkSize returns budget.ErrExceeded if the output of encoding v is sure to
// be larger than limit bytes. It walks v the way the encoder does: a value
// reachable through several references, such as an array put twice into
// another array, is counted each time. Each value adds the least number of
// bytes the encoder writes for it: one, every byte of a string, and in JSON the
// indentation of its line. The total is a lower bound of the size of the
// output. Every value adds at least one, and the walk stops once the total
// passes limit, so it costs no more than the budget allows.
//
// A string at the top level is not counted, as budget.StringGrowth charges
// only the growth of a string.
func checkSize(v any, limit uint, mode sizeMode) error {
	s := sizer{limit: limit, mode: mode}
	return s.walkAny(v, 0)
}

type sizer struct {
	limit uint
	count uint
	mode  sizeMode
}

func (s *sizer) visit(n uint) error {
	s.count += n
	if s.count > s.limit {
		return budget.ErrExceeded
	}
	return nil
}

// value counts a value at the given depth that takes n bytes on its own.
func (s *sizer) value(n uint, depth int) error {
	if s.mode == sizeJSON {
		// toJSON puts each nested value on its own line, indented by two
		// spaces per level.
		n += 2 * uint(depth)
	}
	return s.visit(n)
}

// walkAny walks the common types of expr values without reflection.
func (s *sizer) walkAny(v any, depth int) error {
	switch v := v.(type) {
	case nil, bool, int, int64, float64:
		return s.value(1, depth)
	case string:
		if depth == 0 {
			return nil
		}
		return s.value(1+uint(len(v)), depth)
	case []any:
		if depth > MaxDepth {
			return ErrorMaxDepth
		}
		if err := s.value(1, depth); err != nil {
			return err
		}
		for _, e := range v {
			if err := s.walkAny(e, depth+1); err != nil {
				return err
			}
		}
		return nil
	case map[string]any:
		if depth > MaxDepth {
			return ErrorMaxDepth
		}
		if err := s.value(1, depth); err != nil {
			return err
		}
		for k, e := range v {
			if err := s.visit(uint(len(k))); err != nil {
				return err
			}
			if err := s.walkAny(e, depth+1); err != nil {
				return err
			}
		}
		return nil
	}
	return s.walk(reflect.ValueOf(v), depth)
}

func (s *sizer) walk(v reflect.Value, depth int) error {
	if depth > MaxDepth {
		return ErrorMaxDepth
	}
	for v.Kind() == reflect.Interface || v.Kind() == reflect.Pointer {
		if v.IsNil() || s.opaque(v) {
			return s.value(1, depth)
		}
		// fmt prints the address of a pointer that is not at the top level.
		if v.Kind() == reflect.Pointer && s.mode == sizePrint && depth > 0 {
			return s.value(1, depth)
		}
		v = v.Elem()
	}
	if !v.IsValid() {
		return s.value(1, depth)
	}
	if v.Kind() == reflect.String {
		if depth == 0 {
			return nil
		}
		return s.value(1+uint(v.Len()), depth)
	}
	if s.mode == sizeJSON && v.Kind() == reflect.Slice && v.Type().Elem().Kind() == reflect.Uint8 {
		// encoding/json writes []byte as one base64 string.
		return s.value(1+uint(v.Len()), depth)
	}
	if err := s.value(1, depth); err != nil {
		return err
	}
	if s.opaque(v) {
		return nil
	}
	switch v.Kind() {
	case reflect.Slice, reflect.Array:
		for i := 0; i < v.Len(); i++ {
			if err := s.walk(v.Index(i), depth+1); err != nil {
				return err
			}
		}
	case reflect.Map:
		it := v.MapRange()
		for it.Next() {
			k := it.Key()
			if k.Kind() == reflect.Interface {
				k = k.Elem()
			}
			if k.Kind() == reflect.String {
				if err := s.visit(uint(k.Len())); err != nil {
					return err
				}
			}
			if err := s.walk(it.Value(), depth+1); err != nil {
				return err
			}
		}
	case reflect.Struct:
		for _, f := range s.info(v.Type()).fields {
			fv := v.Field(f.index)
			if (f.omitEmpty && isEmptyValue(fv)) || (f.omitZero && fv.IsZero()) {
				continue
			}
			if err := s.walk(fv, depth+1); err != nil {
				return err
			}
		}
	}
	return nil
}

// opaque reports whether the encoder writes v with its own methods, whose
// output checkSize cannot predict.
func (s *sizer) opaque(v reflect.Value) bool {
	t := v.Type()
	if t.NumMethod() == 0 {
		return false
	}
	// fmt calls the methods of values it can get as an interface only, so
	// not of unexported struct fields.
	return s.info(t).opaque && (s.mode == sizeJSON || v.CanInterface())
}

// typeInfo is what checkSize needs to know about a type in one sizeMode.
type typeInfo struct {
	opaque bool        // the encoder writes values of the type with their own methods
	fields []fieldInfo // the struct fields the encoder writes
}

type fieldInfo struct {
	index     int
	omitEmpty bool // encoding/json skips the field if it is empty
	omitZero  bool // encoding/json skips the field if it is zero
}

type typeKey struct {
	t    reflect.Type
	mode sizeMode
}

var typeInfos sync.Map // typeKey -> *typeInfo

func (s *sizer) info(t reflect.Type) *typeInfo {
	key := typeKey{t, s.mode}
	if info, ok := typeInfos.Load(key); ok {
		return info.(*typeInfo)
	}
	info := &typeInfo{}
	if s.mode == sizeJSON {
		info.opaque = t.Implements(jsonMarshalerType) || t.Implements(textMarshalerType)
	} else {
		info.opaque = t.Implements(stringerType) || t.Implements(errorType) || t.Implements(formatterType)
	}
	if t.Kind() == reflect.Struct {
		for i := 0; i < t.NumField(); i++ {
			f := t.Field(i)
			field := fieldInfo{index: i}
			if s.mode == sizeJSON {
				// encoding/json writes exported fields and the fields of
				// embedded structs.
				if !f.IsExported() && (!f.Anonymous || deref.Type(f.Type).Kind() != reflect.Struct) {
					continue
				}
				tag := f.Tag.Get("json")
				if tag == "-" {
					continue
				}
				_, opts, _ := strings.Cut(tag, ",")
				for opts != "" {
					var opt string
					opt, opts, _ = strings.Cut(opts, ",")
					field.omitEmpty = field.omitEmpty || opt == "omitempty"
					field.omitZero = field.omitZero || opt == "omitzero"
				}
			}
			info.fields = append(info.fields, field)
		}
	}
	typeInfos.Store(key, info)
	return info
}

// isEmptyValue reports whether encoding/json treats v as empty for omitempty.
func isEmptyValue(v reflect.Value) bool {
	switch v.Kind() {
	case reflect.Array, reflect.Map, reflect.Slice, reflect.String:
		return v.Len() == 0
	case reflect.Bool,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr,
		reflect.Float32, reflect.Float64,
		reflect.Interface, reflect.Pointer:
		return v.IsZero()
	}
	return false
}

// flattenSize returns the number of values flatten(v) returns, or
// budget.ErrExceeded if flattening v visits more than limit arrays and values.
func flattenSize(v reflect.Value, limit uint) (uint, error) {
	s := sizer{limit: limit}
	var leaves uint
	var walk func(v reflect.Value, depth int) error
	walk = func(v reflect.Value, depth int) error {
		if depth > MaxDepth {
			return ErrorMaxDepth
		}
		for i := 0; i < v.Len(); i++ {
			if err := s.visit(1); err != nil {
				return err
			}
			e := deref.Value(v.Index(i))
			if e.Kind() == reflect.Array || e.Kind() == reflect.Slice {
				if err := walk(e, depth+1); err != nil {
					return err
				}
			} else {
				leaves++
			}
		}
		return nil
	}
	if err := walk(v, 0); err != nil {
		return 0, err
	}
	return leaves, nil
}
