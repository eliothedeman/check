package check

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

type assertErr struct{ code int }

func (e *assertErr) Error() string { return fmt.Sprintf("assert error %d", e.code) }

type timeout interface{ Timeout() bool }

type timeoutErr struct{}

func (timeoutErr) Error() string { return "timeout" }
func (timeoutErr) Timeout() bool { return true }

func TestTrue(t *testing.T) {
	True(true)
	Panics(func() { True(false) })
	msg := panicText(t, func() { True(false, "ctx") })
	if !strings.HasPrefix(msg, "ctx: ") || !strings.Contains(msg, "expected true") {
		t.Fatalf("message = %q", msg)
	}
}

func TestFalse(t *testing.T) {
	False(false)
	Panics(func() { False(true) })
	msg := panicText(t, func() { False(true, "ctx") })
	if !strings.HasPrefix(msg, "ctx: ") || !strings.Contains(msg, "expected false") {
		t.Fatalf("message = %q", msg)
	}
}

func TestZero(t *testing.T) {
	var (
		p  *int
		m  map[string]int
		s  []int
		c  chan int
		fn func()
	)
	zeros := map[string]any{
		"untyped":         nil,
		"bool":            false,
		"int":             0,
		"uint":            uint(0),
		"float":           0.0,
		"complex":         complex(0, 0),
		"string":          "",
		"struct":          struct{ N int }{},
		"array":           [2]int{},
		"ptr":             p,
		"map":             m,
		"slice":           s,
		"chan":            c,
		"func":            fn,
		"typed-nil-error": error((*nilErr)(nil)),
	}
	for name, v := range zeros {
		t.Run(name, func(t *testing.T) { Zero(v) })
	}

	nonZeros := map[string]any{
		"bool":   true,
		"int":    1,
		"string": "x",
		"struct": struct{ N int }{N: 1},
		"ptr":    &struct{}{},
		"map":    map[string]int{},
		"slice":  []int{},
		"chan":   make(chan int),
		"func":   func() {},
	}
	for name, v := range nonZeros {
		t.Run(name, func(t *testing.T) { Panics(func() { Zero(v) }) })
	}

	msg := panicText(t, func() { Zero("x", "ctx") })
	if !strings.HasPrefix(msg, "ctx: ") || !strings.Contains(msg, "expected zero value") {
		t.Fatalf("message = %q", msg)
	}
}

func TestNotZero(t *testing.T) {
	NotZero(1)
	NotZero("x")
	NotZero([]int{})
	NotZero(map[string]int{})
	NotZero(make(chan int))
	NotZero(&struct{}{})

	Panics(func() { NotZero(nil) })
	Panics(func() { NotZero(0) })
	Panics(func() { NotZero("") })
	Panics(func() { NotZero([]int(nil)) })

	msg := panicText(t, func() { NotZero(0, "ctx") })
	if !strings.HasPrefix(msg, "ctx: ") || !strings.Contains(msg, "expected non-zero value") {
		t.Fatalf("message = %q", msg)
	}
}

func TestLen(t *testing.T) {
	Len("abc", 3)
	Len("", 0)
	Len([]int{1, 2}, 2)
	Len([]int(nil), 0)
	Len([2]int{}, 2)
	Len(map[string]int{"a": 1}, 1)
	Len(map[string]int(nil), 0)
	Len(make(chan int), 0)
	Len(nil, 0)

	msg := panicText(t, func() { Len([]int{1, 2}, 3, "ctx") })
	if !strings.HasPrefix(msg, "ctx: ") || !strings.Contains(msg, "= 2, want 3") {
		t.Fatalf("message = %q", msg)
	}
	msg = panicText(t, func() { Len("abc", 0) })
	if !strings.Contains(msg, "= 3, want 0") {
		t.Fatalf("message = %q", msg)
	}

	msg = panicText(t, func() { Len(42, 1, "ctx") })
	if !strings.HasPrefix(msg, "ctx: ") || !strings.Contains(msg, "Len:") || !strings.Contains(msg, "int") {
		t.Fatalf("unsupported kind message = %q", msg)
	}
	Panics(func() { Len(struct{}{}, 0) })
}

func TestEmpty(t *testing.T) {
	Empty("")
	Empty([]int{})
	Empty([]int(nil))
	Empty(map[string]int{})
	Empty(nil)

	Panics(func() { Empty("x") })
	Panics(func() { Empty([]int{1}) })
	Panics(func() { Empty(map[string]int{"a": 1}) })

	msg := panicText(t, func() { Empty("x", "ctx") })
	if !strings.HasPrefix(msg, "ctx: ") || !strings.Contains(msg, "want 0") {
		t.Fatalf("message = %q", msg)
	}
	Panics(func() { Empty(42) })
}

func TestNotEmpty(t *testing.T) {
	NotEmpty("x")
	NotEmpty([]int{0})
	NotEmpty(map[string]int{"a": 1})
	ch := make(chan int, 1)
	ch <- 1
	NotEmpty(ch)

	Panics(func() { NotEmpty("") })
	Panics(func() { NotEmpty(nil) })
	Panics(func() { NotEmpty([]int(nil)) })

	msg := panicText(t, func() { NotEmpty("", "ctx") })
	if !strings.HasPrefix(msg, "ctx: ") || !strings.Contains(msg, "want non-zero") {
		t.Fatalf("message = %q", msg)
	}
	Panics(func() { NotEmpty(42) })
}

func TestMapContains(t *testing.T) {
	m := map[string]int{"a": 1}
	MapContains(m, "a", 1)

	msg := panicText(t, func() { MapContains(m, "b", 1, "ctx") })
	if !strings.HasPrefix(msg, "ctx: ") || !strings.Contains(msg, "missing key b") {
		t.Fatalf("missing key message = %q", msg)
	}

	msg = panicText(t, func() { MapContains(m, "a", 2, "ctx") })
	if !strings.HasPrefix(msg, "ctx: ") || !strings.Contains(msg, "map[a] = 1, want 2") {
		t.Fatalf("wrong value message = %q", msg)
	}
	if strings.Contains(msg, "missing key") {
		t.Fatalf("wrong value message mentions a missing key: %q", msg)
	}
}

func TestMapContainsKey(t *testing.T) {
	m := map[string]int{"a": 1}
	MapContainsKey(m, "a")
	Panics(func() { MapContainsKey(map[string]int(nil), "missing") })

	msg := panicText(t, func() { MapContainsKey(m, "b", "ctx") })
	if !strings.HasPrefix(msg, "ctx: ") || !strings.Contains(msg, "missing key b") {
		t.Fatalf("message = %q", msg)
	}
}

func TestMapNotContainsKey(t *testing.T) {
	m := map[string]int{"a": 1}
	MapNotContainsKey(m, "b")
	MapNotContainsKey(map[string]int(nil), "b")

	msg := panicText(t, func() { MapNotContainsKey(m, "a", "ctx") })
	if !strings.HasPrefix(msg, "ctx: ") || !strings.Contains(msg, "unexpected key a") {
		t.Fatalf("message = %q", msg)
	}
}

func TestSliceNotContains(t *testing.T) {
	SliceNotContains([]int{1, 2}, 3)
	SliceNotContains([]int(nil), 1)

	msg := panicText(t, func() { SliceNotContains([]int{1, 2}, 2, "ctx") })
	if !strings.HasPrefix(msg, "ctx: ") || !strings.Contains(msg, "2 found in") {
		t.Fatalf("message = %q", msg)
	}
}

func TestSliceContainsAll(t *testing.T) {
	SliceContainsAll([]int{1, 2, 3}, []int{2, 1})
	SliceContainsAll([]int{1, 2, 3}, nil)
	SliceContainsAll([]int{1, 2, 3}, []int{1, 1, 2})
	SliceContainsAll[int](nil, nil)

	msg := panicText(t, func() { SliceContainsAll([]int{1, 2}, []int{2, 3}, "ctx") })
	if !strings.HasPrefix(msg, "ctx: ") || !strings.Contains(msg, "3 missing from") {
		t.Fatalf("message = %q", msg)
	}
}

func TestSliceEqUnordered(t *testing.T) {
	SliceEqUnordered([]int{1, 2, 2}, []int{2, 1, 2})
	SliceEqUnordered([]int{1, 1}, []int{1, 1})
	SliceEqUnordered(nil, []int{})
	SliceEqUnordered([]string{"a"}, []string{"a"})

	msg := panicText(t, func() { SliceEqUnordered([]int{1, 2}, []int{1, 2, 3}, "ctx") })
	if !strings.HasPrefix(msg, "ctx: ") || !strings.Contains(msg, "lengths differ") {
		t.Fatalf("length message = %q", msg)
	}

	msg = panicText(t, func() { SliceEqUnordered([]int{1, 2, 2}, []int{1, 1, 2}, "ctx") })
	if !strings.HasPrefix(msg, "ctx: ") || !strings.Contains(msg, "1 has no match") {
		t.Fatalf("multiset message = %q", msg)
	}
}

func TestRegexp(t *testing.T) {
	Regexp("abc123", `[0-9]+`)
	Regexp("", `^$`)

	msg := panicText(t, func() { Regexp("abc", `[0-9]+`, "ctx") })
	if !strings.HasPrefix(msg, "ctx: ") || !strings.Contains(msg, `"abc" does not match`) || !strings.Contains(msg, `"[0-9]+"`) {
		t.Fatalf("message = %q", msg)
	}

	msg = panicText(t, func() { Regexp("abc", "(", "ctx") })
	if !strings.HasPrefix(msg, "ctx: ") || !strings.Contains(msg, "invalid pattern") {
		t.Fatalf("compile message = %q", msg)
	}
}

func TestNotRegexp(t *testing.T) {
	NotRegexp("abc", `[0-9]+`)
	NotRegexp("", `\d`)

	msg := panicText(t, func() { NotRegexp("abc123", `[0-9]+`, "ctx") })
	if !strings.HasPrefix(msg, "ctx: ") || !strings.Contains(msg, `"abc123" matches pattern`) {
		t.Fatalf("message = %q", msg)
	}

	msg = panicText(t, func() { NotRegexp("abc", "(", "ctx") })
	if !strings.HasPrefix(msg, "ctx: ") || !strings.Contains(msg, "invalid pattern") {
		t.Fatalf("compile message = %q", msg)
	}
}

func TestJSONEq(t *testing.T) {
	JSONEq(`{"a":1,"b":[2,3]}`, `{"b":[2,3],"a":1}`)
	JSONEq("{\n  \"a\": 1\n}", `{"a":1}`)
	JSONEq(`{"a":{"b":null}}`, `{ "a" : { "b" : null } }`)
	JSONEq(`[1,2,3]`, `[1, 2, 3]`)
	JSONEq(`null`, `null`)

	msg := panicText(t, func() { JSONEq(`{"a":1}`, `{"a":2}`, "ctx") })
	if !strings.HasPrefix(msg, "ctx: ") || !strings.Contains(msg, "JSON values differ") {
		t.Fatalf("message = %q", msg)
	}

	msg = panicText(t, func() { JSONEq(`{"a":`, `{}`, "ctx") })
	if !strings.HasPrefix(msg, "ctx: ") || !strings.Contains(msg, "invalid JSON in a") {
		t.Fatalf("invalid a message = %q", msg)
	}

	msg = panicText(t, func() { JSONEq(`{}`, `{`, "ctx") })
	if !strings.HasPrefix(msg, "ctx: ") || !strings.Contains(msg, "invalid JSON in b") {
		t.Fatalf("invalid b message = %q", msg)
	}
}

func TestJSONEqExactNumbers(t *testing.T) {
	JSONEq(`1`, `1.0`)
	JSONEq(`1`, `1e0`)
	JSONEq(`1e3`, `1000`)
	JSONEq(`1e400`, `1e400`)
	JSONEq(`1e400`, `10e399`)
	JSONEq(`0`, `-0`)
	JSONEq(`{"n":[1,2.50,3e2]}`, `{"n":[1.00,25e-1,300]}`)

	msg := panicText(t, func() { JSONEq(`9007199254740993`, `9007199254740992`, "ctx") })
	if !strings.HasPrefix(msg, "ctx: ") || !strings.Contains(msg, "JSON values differ") {
		t.Fatalf("large integer message = %q", msg)
	}

	Panics(func() { JSONEq(`1e400`, `1e399`) })
	Panics(func() { JSONEq(`"1"`, `1`) })

	msg = panicText(t, func() { JSONEq(`{} {}`, `{}`, "ctx") })
	if !strings.HasPrefix(msg, "ctx: ") || !strings.Contains(msg, "invalid JSON in a: unexpected trailing data") {
		t.Fatalf("trailing a message = %q", msg)
	}

	msg = panicText(t, func() { JSONEq(`{}`, `{} x`, "ctx") })
	if !strings.HasPrefix(msg, "ctx: ") || !strings.Contains(msg, "invalid JSON in b: unexpected trailing data") {
		t.Fatalf("trailing b message = %q", msg)
	}
}

func TestError(t *testing.T) {
	Error(errors.New("boom"))
	Error(fmt.Errorf("wrap: %w", errors.New("boom")))

	var e *nilErr
	var typedNilErr error = e
	Panics(func() { Error(typedNilErr) })

	msg := panicText(t, func() { Error(nil, "ctx") })
	if !strings.HasPrefix(msg, "ctx: ") || !strings.Contains(msg, "expected an error, got nil") {
		t.Fatalf("message = %q", msg)
	}
}

func TestErrAs(t *testing.T) {
	err := fmt.Errorf("load: %w", &assertErr{code: 7})
	var target *assertErr
	ErrAs(err, &target)
	if target.code != 7 {
		t.Fatalf("target code = %d", target.code)
	}

	var direct *assertErr
	ErrAs(&assertErr{code: 3}, &direct)
	if direct.code != 3 {
		t.Fatalf("direct code = %d", direct.code)
	}

	var other *nilErr
	Panics(func() { ErrAs(err, &other) })

	msg := panicText(t, func() { ErrAs(err, &other, "ctx") })
	if !strings.HasPrefix(msg, "ctx: ") || !strings.Contains(msg, "load:") || !strings.Contains(msg, "*check.nilErr") {
		t.Fatalf("wrong target message = %q", msg)
	}

	msg = panicText(t, func() { ErrAs[*nilErr](err, nil, "ctx") })
	if !strings.HasPrefix(msg, "ctx: ") || !strings.Contains(msg, "target must not be nil") {
		t.Fatalf("nil target message = %q", msg)
	}

	var missing *assertErr
	Panics(func() { ErrAs[*assertErr](nil, &missing) })

	var n int
	Panics(func() { ErrAs[int](errors.New("x"), &n) })
	msg = panicText(t, func() { ErrAs[int](errors.New("x"), &n, "ctx") })
	if !strings.HasPrefix(msg, "ctx: ") || !strings.Contains(msg, "ErrAs: target must point to an error type or interface") {
		t.Fatalf("non-error target message = %q", msg)
	}

	wrapped := fmt.Errorf("wrap: %w", timeoutErr{})
	var tm timeout
	ErrAs(wrapped, &tm)
	if !tm.Timeout() {
		t.Fatal("ErrAs did not assign the interface target")
	}
}

func TestNotPanics(t *testing.T) {
	NotPanics(func() {})
	NotPanics(func() { _ = 1 + 1 })

	Panics(func() { NotPanics(func() { panic("boom") }) })

	msg := panicText(t, func() { NotPanics(func() { panic("boom") }, "ctx") })
	if !strings.HasPrefix(msg, "ctx: ") || !strings.Contains(msg, "boom") {
		t.Fatalf("message = %q", msg)
	}

	Panics(func() { NotPanics(func() { panic(nil) }) })
	msg = panicText(t, func() { NotPanics(func() { panic(nil) }, "ctx") })
	if !strings.HasPrefix(msg, "ctx: ") || !strings.Contains(msg, "unexpected panic") {
		t.Fatalf("panic(nil) message = %q", msg)
	}
}

func TestIsNot(t *testing.T) {
	IsNot[string](1)
	IsNot[int]("x")
	IsNot[int](nil)
	IsNot[*nilErr](nil)

	Panics(func() { IsNot[int](1) })

	msg := panicText(t, func() { IsNot[int](1, "ctx") })
	if !strings.HasPrefix(msg, "ctx: ") || !strings.Contains(msg, "int") {
		t.Fatalf("message = %q", msg)
	}
}
