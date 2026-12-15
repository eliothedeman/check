package check

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"reflect"
	"regexp"
	"strings"
)

// jsonNumber holds the exact rational form of a decoded JSON number. It is a
// distinct type so it never compares equal to a JSON string with the same text.
type jsonNumber string

// True panics if b is false.
func True(b bool, msg ...string) {
	if !b {
		panic(panicMsg("expected true, got false", msg))
	}
}

// False panics if b is true.
func False(b bool, msg ...string) {
	if b {
		panic(panicMsg("expected false, got true", msg))
	}
}

// Zero panics if v is not the zero value of its dynamic type. An untyped nil
// counts as zero, as do typed nil pointers, maps, slices, channels and funcs.
// An empty but non-nil slice or map is not zero.
func Zero(v any, msg ...string) {
	if v == nil {
		return
	}
	if !reflect.ValueOf(v).IsZero() {
		panic(panicMsg(fmt.Sprintf("expected zero value, got %v", v), msg))
	}
}

// NotZero panics if v is the zero value of its dynamic type. An untyped nil
// counts as zero, as do typed nil pointers, maps, slices, channels and funcs.
// An empty but non-nil slice or map is not zero.
func NotZero(v any, msg ...string) {
	if v == nil {
		panic(panicMsg("expected non-zero value, got zero", msg))
	}
	if reflect.ValueOf(v).IsZero() {
		panic(panicMsg("expected non-zero value, got zero", msg))
	}
}

// valueLen returns the length of v, or false if v's kind has no length.
// An invalid value, such as an untyped nil, has length zero.
func valueLen(v any) (int, bool) {
	rv := reflect.ValueOf(v)
	if !rv.IsValid() {
		return 0, true
	}
	switch rv.Kind() {
	case reflect.String, reflect.Slice, reflect.Array, reflect.Map, reflect.Chan:
		return rv.Len(), true
	}
	return 0, false
}

func unsupportedLen(v any, msg []string) {
	panic(panicMsg(fmt.Sprintf("Len: expected string, slice, array, map or chan, got %T", v), msg))
}

// Len panics if the length of v is not n. v must be a string, slice, array,
// map or channel; an untyped nil has length zero. The panic message includes
// the actual length.
func Len(v any, n int, msg ...string) {
	got, ok := valueLen(v)
	if !ok {
		unsupportedLen(v, msg)
	}
	if got != n {
		panic(panicMsg(fmt.Sprintf("len(%v) = %d, want %d", v, got, n), msg))
	}
}

// Empty panics if v does not have length zero. It accepts the same kinds as
// Len.
func Empty(v any, msg ...string) {
	Len(v, 0, msg...)
}

// NotEmpty panics if v has length zero. It accepts the same kinds as Len.
func NotEmpty(v any, msg ...string) {
	got, ok := valueLen(v)
	if !ok {
		unsupportedLen(v, msg)
	}
	if got == 0 {
		panic(panicMsg(fmt.Sprintf("len(%v) = 0, want non-zero", v), msg))
	}
}

// MapContains panics if m does not contain key, or if the value stored at key
// is not value. The message says which of the two cases failed.
func MapContains[K comparable, V comparable](m map[K]V, key K, value V, msg ...string) {
	got, ok := m[key]
	if !ok {
		panic(panicMsg(fmt.Sprintf("missing key %v in %v", key, m), msg))
	}
	if got != value {
		panic(panicMsg(fmt.Sprintf("map[%v] = %v, want %v", key, got, value), msg))
	}
}

// MapContainsKey panics if m does not contain key.
func MapContainsKey[K comparable, V any](m map[K]V, key K, msg ...string) {
	if _, ok := m[key]; !ok {
		panic(panicMsg(fmt.Sprintf("missing key %v in %v", key, m), msg))
	}
}

// MapNotContainsKey panics if m contains key.
func MapNotContainsKey[K comparable, V any](m map[K]V, key K, msg ...string) {
	if v, ok := m[key]; ok {
		panic(panicMsg(fmt.Sprintf("unexpected key %v = %v in %v", key, v, m), msg))
	}
}

// SliceNotContains panics if v is found in s.
func SliceNotContains[T comparable](s []T, v T, msg ...string) {
	for _, x := range s {
		if x == v {
			panic(panicMsg(fmt.Sprintf("%v found in %v", v, s), msg))
		}
	}
}

// SliceContainsAll panics if any value from want is missing from s. Values are
// compared as a set, so duplicates in want are ignored and an empty want
// passes. The message reports the first missing value.
func SliceContainsAll[T comparable](s, want []T, msg ...string) {
	have := make(map[T]struct{}, len(s))
	for _, x := range s {
		have[x] = struct{}{}
	}
	for _, x := range want {
		if _, ok := have[x]; !ok {
			panic(panicMsg(fmt.Sprintf("%v missing from %v", x, s), msg))
		}
	}
}

// SliceEqUnordered panics if a and b are not equal as multisets, so duplicate
// values must match in count.
func SliceEqUnordered[T comparable](a, b []T, msg ...string) {
	if len(a) != len(b) {
		panic(panicMsg(fmt.Sprintf("slice lengths differ: %d != %d\n  a: %v\n  b: %v", len(a), len(b), a, b), msg))
	}
	counts := make(map[T]int, len(a))
	for _, x := range a {
		counts[x]++
	}
	for _, x := range b {
		if counts[x] == 0 {
			panic(panicMsg(fmt.Sprintf("%v has no match in %v", x, a), msg))
		}
		counts[x]--
	}
}

// Regexp panics if s does not match pattern. An invalid pattern panics with a
// message naming the pattern and the compile error.
func Regexp(s, pattern string, msg ...string) {
	re, err := regexp.Compile(pattern)
	if err != nil {
		panic(panicMsg(fmt.Sprintf("Regexp: invalid pattern %q: %v", pattern, err), msg))
	}
	if !re.MatchString(s) {
		panic(panicMsg(fmt.Sprintf("%q does not match pattern %q", s, pattern), msg))
	}
}

// NotRegexp panics if s matches pattern. An invalid pattern panics with a
// message naming the pattern and the compile error.
func NotRegexp(s, pattern string, msg ...string) {
	re, err := regexp.Compile(pattern)
	if err != nil {
		panic(panicMsg(fmt.Sprintf("NotRegexp: invalid pattern %q: %v", pattern, err), msg))
	}
	if re.MatchString(s) {
		panic(panicMsg(fmt.Sprintf("%q matches pattern %q", s, pattern), msg))
	}
}

// decodeJSON decodes a single JSON value, keeping numbers exact via
// json.Number, and rejects any trailing data after that value.
func decodeJSON(s string) (any, error) {
	dec := json.NewDecoder(strings.NewReader(s))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			return nil, errors.New("unexpected trailing data")
		}
		return nil, fmt.Errorf("unexpected trailing data: %w", err)
	}
	return v, nil
}

// canonicalJSON rewrites every json.Number as an exact rational string and
// walks slices and objects. Other values are returned unchanged.
func canonicalJSON(v any) any {
	switch x := v.(type) {
	case json.Number:
		if r, ok := new(big.Rat).SetString(string(x)); ok {
			return jsonNumber(r.RatString())
		}
		return jsonNumber(x)
	case []any:
		for i := range x {
			x[i] = canonicalJSON(x[i])
		}
		return x
	case map[string]any:
		for k := range x {
			x[k] = canonicalJSON(x[k])
		}
		return x
	}
	return v
}

// JSONEq panics if a and b do not decode to deeply equal JSON values. Numbers
// are compared exactly, so 1, 1.0 and 1e0 are equal while large integers that
// differ beyond float64 precision are not. Object key order and whitespace do
// not matter. Invalid JSON, including trailing data, panics with the side that
// failed to parse and the parse error.
func JSONEq(a, b string, msg ...string) {
	av, err := decodeJSON(a)
	if err != nil {
		panic(panicMsg(fmt.Sprintf("JSONEq: invalid JSON in a: %v", err), msg))
	}
	bv, err := decodeJSON(b)
	if err != nil {
		panic(panicMsg(fmt.Sprintf("JSONEq: invalid JSON in b: %v", err), msg))
	}
	ca, cb := canonicalJSON(av), canonicalJSON(bv)
	if !reflect.DeepEqual(ca, cb) {
		panic(panicMsg(fmt.Sprintf("JSON values differ\n  a: %s\n  b: %s", a, b), msg))
	}
}

// Error panics if err is nil. A typed nil error, such as a nil pointer stored
// in an error interface, counts as nil.
func Error(err error, msg ...string) {
	if isNil(err) {
		panic(panicMsg("expected an error, got nil", msg))
	}
}

// ErrAs panics if target is nil, if target does not point to an error type or
// interface, or if err cannot be assigned to target using errors.As. The
// message includes err and the target type.
func ErrAs[T any](err error, target *T, msg ...string) {
	if target == nil {
		panic(panicMsg("ErrAs: target must not be nil", msg))
	}
	elem := reflect.TypeOf(target).Elem()
	errorType := reflect.TypeOf((*error)(nil)).Elem()
	if elem.Kind() != reflect.Interface && !elem.Implements(errorType) {
		panic(panicMsg(fmt.Sprintf("ErrAs: target must point to an error type or interface, got %T", target), msg))
	}
	if !errors.As(err, target) {
		var zero T
		panic(panicMsg(fmt.Sprintf("%v is not %T", err, zero), msg))
	}
}

// NotPanics panics if f panics. The message includes the recovered value.
func NotPanics(f func(), msg ...string) {
	defer func() {
		if r := recover(); r != nil {
			panic(panicMsg(fmt.Sprintf("unexpected panic: %v", r), msg))
		}
	}()
	f()
}

// IsNot panics if a is of type T.
func IsNot[T any](a any, msg ...string) {
	if _, ok := a.(T); ok {
		var want T
		panic(panicMsg(fmt.Sprintf("%v == %T", a, want), msg))
	}
}
