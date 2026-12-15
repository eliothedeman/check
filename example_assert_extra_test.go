package check_test

import (
	"fmt"

	"github.com/eliothedeman/check"
)

type notFoundError struct{ id int }

func (e *notFoundError) Error() string { return fmt.Sprintf("not found: %d", e.id) }

// True and False assert on booleans directly.
func ExampleTrue() {
	check.True(1 < 2)
	check.False(2 < 1)
	fmt.Println("ok")

	// Output:
	// ok
}

// JSONEq compares decoded JSON, so key order and whitespace do not matter.
func ExampleJSONEq() {
	check.JSONEq(`{"a":1,"b":[2,3]}`, `{"b":[2,3],"a":1}`)
	check.JSONEq("{\n  \"a\": 1\n}", `{"a":1}`)
	fmt.Println("equal")

	// Output:
	// equal
}

// MapContains checks a key and its value; the other map helpers check presence.
func ExampleMapContains() {
	m := map[string]int{"a": 1, "b": 2}
	check.MapContains(m, "a", 1)
	check.MapContainsKey(m, "b")
	check.MapNotContainsKey(m, "c")
	fmt.Println("found")

	// Output:
	// found
}

// Len, Empty, NotEmpty, Zero and NotZero assert on size and zero values.
func ExampleLen() {
	check.Len([]int{1, 2, 3}, 3)
	check.Empty("")
	check.NotEmpty([]int{0})
	check.Zero(0)
	check.NotZero("x")
	fmt.Println("sized")

	// Output:
	// sized
}

// ErrAs assigns a wrapped error to a target of the wanted type.
func ExampleErrAs() {
	err := fmt.Errorf("load: %w", &notFoundError{id: 7})
	var target *notFoundError
	check.ErrAs(err, &target)
	fmt.Println(target.id)

	// Output:
	// 7
}
