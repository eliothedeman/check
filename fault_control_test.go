package check

import (
	"errors"
	"slices"
	"sync"
	"testing"
	"time"
)

// faultPanic runs f and returns the recovered panic value. panicked is false
// when f returned normally.
func faultPanic(f func()) (v any, panicked bool) {
	panicked = true
	defer func() {
		v = recover()
		if v == nil {
			panicked = false
		}
	}()
	f()
	return v, panicked
}

func TestTimes(t *testing.T) {
	WithFaults(t)
	ErrCfg("times", Times(2))
	for range 5 {
		_ = ErrPoint("times")
	}
	Eq(ErrStats("times"), FaultStats{Checks: 5, Fired: 2})

	ErrCfg("zero", Times(0))
	for range 5 {
		_ = ErrPoint("zero")
	}
	Eq(ErrStats("zero"), FaultStats{Checks: 5, Fired: 0})

	Panics(func() { Times(-1) })
}

func TestOnce(t *testing.T) {
	WithFaults(t)
	ErrCfg("once", Once())
	for range 5 {
		_ = ErrPoint("once")
	}
	Eq(ErrStats("once"), FaultStats{Checks: 5, Fired: 1})
}

func TestAfter(t *testing.T) {
	WithFaults(t)
	ErrCfg("after", After(3))
	got := fireSequence("after", 5)
	want := []bool{false, false, false, true, true}
	if !slices.Equal(got, want) {
		t.Fatalf("After(3) sequence = %v, want %v", got, want)
	}
	Panics(func() { After(-1) })
}

func TestEvery(t *testing.T) {
	WithFaults(t)
	ErrCfg("every", Every(2))
	got := fireSequence("every", 5)
	want := []bool{false, true, false, true, false}
	if !slices.Equal(got, want) {
		t.Fatalf("Every(2) sequence = %v, want %v", got, want)
	}
	Panics(func() { Every(0) })
	Panics(func() { Every(-3) })
}

func TestComposition(t *testing.T) {
	WithFaults(t)

	ErrCfg("after-every", After(2), Every(2))
	got := fireSequence("after-every", 6)
	want := []bool{false, false, false, true, false, true}
	if !slices.Equal(got, want) {
		t.Fatalf("After(2)+Every(2) sequence = %v, want %v", got, want)
	}

	ErrCfg("times-prob", Times(2), Prob(1.0))
	for range 5 {
		_ = ErrPoint("times-prob")
	}
	Eq(ErrStats("times-prob"), FaultStats{Checks: 5, Fired: 2})

	ErrCfg("times-every", Times(2), Every(2))
	got = fireSequence("times-every", 6)
	want = []bool{false, true, false, true, false, false}
	if !slices.Equal(got, want) {
		t.Fatalf("Times(2)+Every(2) sequence = %v, want %v", got, want)
	}
	Eq(ErrStats("times-every"), FaultStats{Checks: 6, Fired: 2})
}

// TestTimesConcurrentExact is only meaningful under `go test -race`.
func TestTimesConcurrentExact(t *testing.T) {
	WithFaults(t)
	ErrCfg("limited", Times(7))
	var wg sync.WaitGroup
	for range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 100 {
				_ = ErrPoint("limited")
			}
		}()
	}
	wg.Wait()
	Eq(ErrStats("limited"), FaultStats{Checks: 1600, Fired: 7})
}

func TestWithPanic(t *testing.T) {
	WithFaults(t)

	ErrCfg("panic-string", WithPanic("kaboom"))
	v, ok := faultPanic(func() { _ = ErrPoint("panic-string") })
	if !ok {
		t.Fatal("WithPanic did not panic")
	}
	if v != "kaboom" {
		t.Fatalf("panic value = %v, want kaboom", v)
	}

	sentinel := errors.New("panic error")
	ErrCfg("panic-error", WithPanic(sentinel))
	v, ok = faultPanic(func() { _ = ErrPoint("panic-error") })
	if !ok {
		t.Fatal("WithPanic(error) did not panic")
	}
	if v != sentinel {
		t.Fatalf("panic value = %v, want the configured error", v)
	}

	ErrCfg("panic-delay", WithPanic("slow"), Delay(20*time.Millisecond))
	start := time.Now()
	v, ok = faultPanic(func() { _ = ErrPoint("panic-delay") })
	if el := time.Since(start); el < 20*time.Millisecond {
		t.Errorf("panicked after %v, want >= 20ms", el)
	}
	if !ok || v != "slow" {
		t.Fatalf("panic after Delay = (%v, %v), want (slow, true)", v, ok)
	}

	// The panic wins over an error and over latency-only Delay behavior.
	ErrCfg("panic-wins", WithError(errors.New("nope")), WithPanic("win"))
	v, ok = faultPanic(func() { _ = ErrPoint("panic-wins") })
	if !ok || v != "win" {
		t.Fatalf("panic with WithError = (%v, %v), want (win, true)", v, ok)
	}

	ErrCfg("panic-delay-only", WithPanic("only"), Delay(time.Millisecond))
	v, ok = faultPanic(func() { _ = ErrPoint("panic-delay-only") })
	if !ok || v != "only" {
		t.Fatalf("panic with Delay-only = (%v, %v), want (only, true)", v, ok)
	}

	Panics(func() { WithPanic(nil) })
}

func TestWithErrorFunc(t *testing.T) {
	WithFaults(t)

	sentinel := errors.New("from func")
	var seen []string
	ErrCfg("func", WithErrorFunc(func(name string) error {
		seen = append(seen, name)
		return sentinel
	}))
	if err := ErrPoint("func"); err != sentinel {
		t.Fatalf("err = %v, want exactly the function's error", err)
	}
	if !slices.Equal(seen, []string{"func"}) {
		t.Fatalf("function saw names %v, want [func]", seen)
	}

	// Predicates gate the function just as they gate WithError.
	called := false
	ErrCfg("func-prob-zero", Prob(0.0), WithErrorFunc(func(string) error {
		called = true
		return sentinel
	}))
	for range 10 {
		if err := ErrPoint("func-prob-zero"); err != nil {
			t.Fatal(err)
		}
	}
	if called {
		t.Fatal("WithErrorFunc was called when Prob(0.0) never fired")
	}

	ErrCfg("func-delay", Delay(20*time.Millisecond), WithErrorFunc(func(string) error {
		return sentinel
	}))
	start := time.Now()
	err := ErrPoint("func-delay")
	if el := time.Since(start); el < 20*time.Millisecond {
		t.Errorf("returned after %v, want >= 20ms", el)
	}
	if err != sentinel {
		t.Fatalf("err = %v, want exactly the function's error", err)
	}

	Panics(func() { WithErrorFunc(nil) })
}

func TestResetStatsPreservesTimes(t *testing.T) {
	WithFaults(t)
	ErrCfg("budget", Times(2))
	_ = ErrPoint("budget")
	_ = ErrPoint("budget")
	Eq(ErrStats("budget"), FaultStats{Checks: 2, Fired: 2})

	ErrResetStats("budget")
	Eq(ErrStats("budget"), FaultStats{})
	for range 3 {
		if err := ErrPoint("budget"); err != nil {
			t.Fatalf("Times(2) fired after its budget was spent: %v", err)
		}
	}
	Eq(ErrStats("budget"), FaultStats{Checks: 3, Fired: 0})
}

func TestResetStatsPreservesOccurrenceIndex(t *testing.T) {
	WithFaults(t)
	ErrCfg("after-reset", After(2))
	_ = ErrPoint("after-reset")
	_ = ErrPoint("after-reset")
	ErrResetStats("after-reset")
	if err := ErrPoint("after-reset"); err == nil {
		t.Fatal("ErrResetStats rewound the After counter")
	}
	Eq(ErrStats("after-reset"), FaultStats{Checks: 1, Fired: 1})
}
