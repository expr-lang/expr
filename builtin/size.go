package builtin

import (
	"encoding"
	"encoding/json"
	"fmt"
	"reflect"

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

// checkSize returns budget.ErrExceeded if encoding v visits more than limit
// values. It visits values the way the encoder writes them: a value reachable
// through several references, such as an array put twice into another array,
// is counted each time. The encoder writes at least one byte for each value,
// so the count is a lower bound of the size of the output. The walk stops
// after limit values, so it costs no more than the budget allows.
func checkSize(v any, limit uint, mode sizeMode) error {
	s := sizer{limit: limit, mode: mode}
	return s.walk(reflect.ValueOf(v), 0)
}

type sizer struct {
	limit uint
	count uint
	mode  sizeMode
}

func (s *sizer) visit() error {
	s.count++
	if s.count > s.limit {
		return budget.ErrExceeded
	}
	return nil
}

func (s *sizer) walk(v reflect.Value, depth int) error {
	if depth > MaxDepth {
		return ErrorMaxDepth
	}
	for v.Kind() == reflect.Interface || v.Kind() == reflect.Pointer {
		if v.IsNil() || s.opaque(v.Type()) {
			return s.visit()
		}
		// fmt prints the address of a pointer that is not at the top level.
		if v.Kind() == reflect.Pointer && s.mode == sizePrint && depth > 0 {
			return s.visit()
		}
		v = v.Elem()
	}
	if !v.IsValid() {
		return s.visit()
	}
	if err := s.visit(); err != nil {
		return err
	}
	if s.opaque(v.Type()) {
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
			if err := s.visit(); err != nil {
				return err
			}
			if err := s.walk(it.Value(), depth+1); err != nil {
				return err
			}
		}
	case reflect.Struct:
		t := v.Type()
		for i := 0; i < v.NumField(); i++ {
			if s.mode == sizeJSON {
				f := t.Field(i)
				if (!f.IsExported() && !f.Anonymous) || f.Tag.Get("json") == "-" {
					continue
				}
			}
			if err := s.walk(v.Field(i), depth+1); err != nil {
				return err
			}
		}
	}
	return nil
}

// opaque reports whether the encoder writes values of type t with their own
// methods, whose output checkSize cannot predict.
func (s *sizer) opaque(t reflect.Type) bool {
	if s.mode == sizeJSON {
		return t.Implements(jsonMarshalerType) || t.Implements(textMarshalerType)
	}
	return t.Implements(stringerType) || t.Implements(errorType) || t.Implements(formatterType)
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
			if err := s.visit(); err != nil {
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
