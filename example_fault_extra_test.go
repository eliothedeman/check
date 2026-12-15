package check_test

import (
	"fmt"
	"io"

	"github.com/eliothedeman/check"
)

// Once is Times(1): the point fires on its first check only.
func ExampleOnce() {
	check.ErrReset()
	defer check.ErrReset()

	check.ErrCfg("once", check.Once())
	for range 3 {
		fmt.Println(check.ErrPoint("once") != nil)
	}
	fmt.Printf("%+v\n", check.ErrStats("once"))

	check.ErrCfg("twice", check.Times(2))
	for range 3 {
		fmt.Println(check.ErrPoint("twice") != nil)
	}
	fmt.Printf("%+v\n", check.ErrStats("twice"))

	// Output:
	// true
	// false
	// false
	// {Checks:3 Fired:1}
	// true
	// true
	// false
	// {Checks:3 Fired:2}
}

// After skips the first checks; Every makes only multiples eligible.
func ExampleAfter() {
	check.ErrReset()
	defer check.ErrReset()

	check.ErrCfg("after", check.After(2))
	for range 4 {
		fmt.Println(check.ErrPoint("after") != nil)
	}

	check.ErrCfg("every", check.Every(2))
	for range 4 {
		fmt.Println(check.ErrPoint("every") != nil)
	}

	// Output:
	// false
	// false
	// true
	// true
	// false
	// true
	// false
	// true
}

// WithPanic panics with its value after any Delay, and wins over WithError.
func ExampleWithPanic() {
	check.ErrReset()
	defer check.ErrReset()

	check.ErrCfg("boom", check.WithPanic("disk full"), check.WithError(io.ErrUnexpectedEOF))
	func() {
		defer func() { fmt.Println(recover()) }()
		_ = check.ErrPoint("boom")
	}()

	// Output:
	// disk full
}

// ErrUnused names the configured points that were never checked; Faults
// returns every point with its stats.
func ExampleErrUnused() {
	check.ErrReset()
	defer check.ErrReset()

	check.ErrCfg("db.query")
	check.ErrCfg("cache.get")
	_ = check.ErrPoint("db.query")

	fmt.Println(check.FaultNames())
	fmt.Println(check.ErrUnused())
	for _, f := range check.Faults() {
		fmt.Println(f.Name, f.Stats.Checks)
	}

	// Output:
	// [cache.get db.query]
	// [cache.get]
	// cache.get 0
	// db.query 1
}
