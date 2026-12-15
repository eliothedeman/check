# Changelog

## v0.7.0 — 2026-12-14

There are no behaviour changes to existing APIs in this release: every addition
is a new identifier. `ErrResetStats` leaves the occurrence controls alone — it
zeroes only the reported stats, so a `Times` budget is not replenished and
`After`/`Every` keep their position.

### Toolchain

- The module now requires Go 1.27 (`go.mod` declares `go 1.27.5`).

### Added

- **Assertions.**
  - `True(b)` / `False(b)`.
  - `Zero(v)` / `NotZero(v)`, which compare against the zero value of `v`'s
    dynamic type. Typed nil pointers, maps, slices, channels and funcs are zero;
    an empty but non-nil slice or map is not.
  - `Len(v, n)`, `Empty(v)` and `NotEmpty(v)` for strings, slices, arrays, maps
    and channels.
  - `MapContains(m, key, value)`, `MapContainsKey(m, key)` and
    `MapNotContainsKey(m, key)`.
  - `SliceNotContains(s, v)`, `SliceContainsAll(s, want)` (set semantics:
    duplicates in `want` and an empty `want` pass) and
    `SliceEqUnordered(a, b)` (multiset semantics: duplicate counts must match).
  - `Regexp(s, pattern)` and `NotRegexp(s, pattern)`; an invalid pattern panics
    with the compile error.
  - `JSONEq(a, b)`, which compares decoded JSON values with exact numeric
    comparison, so key order and whitespace do not matter and large integers
    are not rounded (`1`, `1.0` and `1e0` are equal).
  - `Error(err)` (a typed nil error counts as nil), `ErrAs(err, &target)` for
    `errors.As`, `NotPanics(f)` and `IsNot[T](x)`.
- **Fault controls.**
  - `Once()` (= `Times(1)`), `Times(n)` (a lifetime fire budget, exact under
    concurrent checks), `After(n)` (the first `n` checks are ineligible) and
    `Every(n)` (only 1-based multiples of `n` are eligible).
  - `WithPanic(v)` panics with `v` after any `Delay`, instead of returning an
    error. It wins over `WithError` and `WithErrorFunc`, and `FaultTransport` /
    `FaultHandler` ignore it.
  - `WithErrorFunc(f)` returns `f(name)` exactly when the fault fires.
  - The occurrence controls compose with each other and with `Prob` and the
    other options. An ineligible check does not draw from the probability
    source, and a `Times` budget counts fires, not checks; once spent, later
    checks neither fire nor draw.
- **Fault introspection.** `FaultInfo{Name, Stats}`, `FaultNames()`, `Faults()`
  (both sorted) and `ErrUnused()`, which names configured points with
  `Checks == 0`.
- **I/O fault injection.** `FaultReader(name, r)`, `FaultWriter(name, w)` and
  `FaultReadCloser(name, rc)` consult the fault point once per operation. A
  fault error means the underlying `Read` or `Write` was not called; a
  `Delay`-only fault sleeps and then passes through; `Close` bypasses the point.
- **Examples.** `example_assert_extra_test.go`, `example_iofault_test.go` and
  `example_fault_extra_test.go`, plus README coverage of the new API.

## v0.6.0 — 2026-11-18

### Behaviour changes

- **`Nil` and `NotNil` understand typed nils.** A nil pointer, map, slice,
  channel, func or interface held in an `any` now counts as nil. Before,
  `NotNil((*T)(nil))` passed and `Nil((*T)(nil))` panicked, because the boxed
  value is not `== nil`. `Must` and the new `NoErr` follow the same rule, so an
  error interface holding a nil pointer no longer panics.
- **Failure messages changed wording.**
  - `LTE` printed `a >= b`. It now prints `a <= b`.
  - `Nil` printed `x != <nil>`. It now prints `expected nil, got x`.
  - `NotNil` printed `<nil> == <nil>`. It now prints `expected non-nil`.
  Code that matches on these strings needs updating.

### Added

- `NoErr(err)` and `ErrContains(err, substr)`.
- `InDelta(a, b, delta)` for tolerance comparison of any integer or float type,
  including `time.Duration`, with the `Number` constraint. NaN is never within
  a delta.
- `Contains(s, substr)` and `NotContains(s, substr)` for strings, such as
  streamed frames.
- `Eventually(timeout, interval, cond)` and `Never(d, interval, cond)` for async
  tests. They poll on the calling goroutine and start no goroutines.
- `TB` (the part of `testing.TB` that is needed), `Recover(t)` and `Run(t, f)`.
  `defer check.Recover(t)` turns an assertion panic into `t.Errorf` and
  `t.FailNow` with the file:line of the failing assertion's caller. `Run`
  reports a panic with `t.Errorf` only, so it is safe from any goroutine.
- Doc comments on `Between`, `BetweenInclusive` and `Must`.
- README rewritten to cover the whole API, backed by tested `Example` functions
  (`example_*_test.go`).

## v0.5.0 — 2026-11-18

### Added

- HTTP fault injection, driven by the same fault points as `ErrPoint`
  (`Prob`, `Seed`/`WithSeed`, `Delay`, `ErrStats` and `WithFaults` all apply):
  - `FaultTransport(name, base)` wraps an `http.RoundTripper`.
  - `FaultHandler(name, next)` wraps an `http.Handler`; it works against a real
    `net/http` server, including streaming with `Flush`.
  - `HTTP(fault)` attaches an `HTTPFault` to a point configured with `ErrCfg`.
  - Faults: `FailBeforeHeaders()`, `StatusFault(code)`, `StallHeaders(d)`
    (ends with the request context), `TruncateBody(n)` (`io.ErrUnexpectedEOF`),
    `ResetConn()` (`syscall.ECONNRESET` / TCP RST) and `MalformedSSE(n)`
    (injects `MalformedSSEFrame` into a `text/event-stream` body).
  - A point without an HTTP fault behaves as `FailBeforeHeaders` when reached
    through `FaultTransport` or `FaultHandler`. `ErrPoint` ignores HTTP faults.

## v0.4.0 — 2026-11-18

### Behaviour changes

These change what existing code does. Check them before upgrading.

- **`Catch` semantics (fixes `Catch` ignoring its documented behaviour).**
  - With no catchable errors, `Catch` now catches *every* panic. Before, an
    error-typed panic was re-thrown because of an always-true
    `len(catchable) >= 0` check.
  - The error it returns now carries the panic stack for every panic, including
    string panics such as those from `check.GT`. Before, string panics lost the
    stack. The original error is still wrapped with `%w`.
  - With catchable errors, only error panics matching via `errors.Is` are caught.
    Every other panic, including non-error panics, is now re-panicked with its
    original value. Before, a non-error panic was converted to an error even
    when a catchable list was given.
- **`Prob(0)` never fires.** Before, it could still fire when the source drew 0.
  `Prob(1)` always fires. `Prob(NaN)` now panics like an out-of-range value.
- **Default seed.** The global fault seed is now `time.Now().UnixNano()` at
  package init (was `time.Now().Unix()`), and each fault point derives its own
  source from that seed and a hash of its name. Sequences for a given seed
  differ from earlier releases.
- **Fault points no longer share a random source.** Each config owns its source.
  Re-configuring a point with `ErrCfg` creates a fresh source and zeroes its stats.

### Added

- `Seed(int64)`, `WithSeed(int64)` and `FaultSeed()` for reproducible faults.
- `ErrReset()`, `ErrRemove(name)` and `WithFaults(t)` (with the `Cleanuper`
  interface) to isolate faults between tests.
- `FaultStats`, `ErrStats(name)` and `ErrResetStats(name)` so a test can assert
  that a fault fired.
- `Delay(d)` for latency faults (composes with `Prob`) and
  `ErrPointCtx(ctx, name)`, which ends the delay when `ctx` is done.
- `WithError(err)` to return a specific error from a fault point.
- Doc comments on the fault API.

### Fixed

- Data race on the fault random source: `ErrPoint` drew from one
  `rand.Source` under a read lock. Each config now has its own source behind its
  own mutex.
- Removed the dead, inconsistent `errCfg.err` method.

### CI

- Run `go vet`, `go test -race` and `golangci-lint` in addition to build and
  test. Bump `actions/setup-go` to v5 and read the Go version from `go.mod`.
