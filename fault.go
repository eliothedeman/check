package check

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"math/rand"
	"sync"
	"sync/atomic"
	"time"
)

// errLock guards errCfgMap itself. It is never held while a fault sleeps.
var errLock sync.RWMutex

type errFactory = func(string) error

// ErrFault is the error wrapped by every fault that has no explicit WithError.
var ErrFault = errors.New("fault")

func defaultErrFactory(txt string) error {
	return fmt.Errorf("%w: %s", ErrFault, txt)
}

// globalSeed is the seed that configs created without WithSeed derive from.
// It defaults to the current time and can be replaced with Seed.
var globalSeed atomic.Int64

func init() {
	globalSeed.Store(time.Now().UnixNano())
}

// Seed sets the global seed. Fault points configured afterwards with ErrCfg,
// and without WithSeed, draw from a source derived from this seed and a hash
// of their name, so the same seed replays the same fired/not-fired sequence
// per name regardless of the order in which points were configured.
// Points that are already configured keep the source they were created with.
func Seed(seed int64) {
	globalSeed.Store(seed)
}

// FaultSeed returns the current global seed. Log it when a test fails so the
// run can be replayed with Seed.
func FaultSeed() int64 {
	return globalSeed.Load()
}

// nameSeed derives a per-name seed from the global seed and an FNV hash of name.
func nameSeed(seed int64, name string) int64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(name))
	return seed ^ int64(h.Sum64())
}

// probScale is 2^63: the number of distinct values rand.Source.Int63 returns.
const probScale = float64(1 << 63)

type errCfg struct {
	// probability is the fire threshold: a draw d fires when uint64(d) < probability.
	// Draws lie in [0, 2^63), so 0 never fires and 1<<63 always fires.
	probability uint64
	errFactory
	// errSet reports whether WithError or WithErrorFunc was given.
	errSet bool
	// panicSet reports whether WithPanic was given; when it is, a fired point
	// panics with panicValue instead of returning an error.
	panicSet   bool
	panicValue any
	// delay is slept when the fault fires; delaySet reports whether Delay was given.
	delay    time.Duration
	delaySet bool
	// seeded reports whether WithSeed was given.
	seeded bool
	// Occurrence controls. after is the number of initial checks that are
	// ineligible; every, when positive, makes only checks whose 1-based index
	// is a multiple of it eligible; times, when timesSet, caps the number of
	// fires over the point's lifetime.
	after    int64
	every    int64
	times    int64
	timesSet bool
	// httpFault is the HTTP-level fault attached with HTTP. The zero value
	// means none. See http.go.
	httpFault HTTPFault

	// mu guards dice and the occurrence counters, which are not safe for
	// concurrent use.
	mu   sync.Mutex
	dice rand.Source
	// occurrence is the 1-based index of checks seen since configuration and
	// fires is how many of them fired. They are deliberately separate from the
	// stats counters: ErrResetStats neither rewinds After/Every nor replenishes
	// a Times budget.
	occurrence int64
	fires      int64
	checks     atomic.Int64
	passes     atomic.Int64
	fails      atomic.Int64
}

// check records one check and reports whether it fires. Occurrence controls
// are evaluated first, under mu, and only an eligible check draws from the
// probability source, so Times is exact even when many goroutines check at
// once.
func (e *errCfg) check() bool {
	NotNil(e)
	e.checks.Add(1)
	e.mu.Lock()
	defer e.mu.Unlock()
	e.occurrence++
	index := e.occurrence
	if !e.eligibleLocked(index) || uint64(e.dice.Int63()) >= e.probability {
		e.fails.Add(1)
		return false
	}
	e.fires++
	e.passes.Add(1)
	return true
}

// eligibleLocked reports whether the 1-based check index may fire. e.mu must be
// held.
func (e *errCfg) eligibleLocked(index int64) bool {
	if index <= e.after {
		return false
	}
	if e.every > 0 && index%e.every != 0 {
		return false
	}
	return !e.timesSet || e.fires < e.times
}

var errCfgMap = map[string]*errCfg{}

// ErrCondition is the signature of a function that builds a fault's error.
type ErrCondition = func(string) error

// ErrPoint is a fault injection point. It returns nil unless a fault was
// configured for name with ErrCfg and fired on this call. A fault with Delay
// sleeps before returning. A fault with WithPanic panics instead of returning.
// Use ErrPointCtx to bound a Delay with a context.
func ErrPoint(name string) error {
	return ErrPointCtx(context.Background(), name)
}

// ErrPointCtx is ErrPoint with a context. If the fault fires and has a Delay,
// the sleep ends early when ctx is done, and ErrPointCtx returns ctx.Err()
// instead of panicking or returning the fault's error.
func ErrPointCtx(ctx context.Context, name string) error {
	cfg, ok := lookup(name)
	if !ok {
		return nil
	}
	fired, err := cfg.fire(ctx)
	if err != nil {
		return err
	}
	if !fired {
		return nil
	}
	if cfg.panicSet {
		panic(cfg.panicValue)
	}
	if cfg.delaySet && !cfg.errSet {
		return nil
	}
	return cfg.errFactory(name)
}

// lookup returns the config for the fault point name.
func lookup(name string) (*errCfg, bool) {
	errLock.RLock()
	defer errLock.RUnlock()
	cfg, ok := errCfgMap[name]
	return cfg, ok
}

// fire draws once and, when the fault fires, sleeps the configured delay. It
// reports whether the fault fired. If ctx ends during the delay it returns
// (true, ctx.Err()).
func (e *errCfg) fire(ctx context.Context) (bool, error) {
	if !e.check() {
		return false, nil
	}
	if e.delay > 0 {
		t := time.NewTimer(e.delay)
		select {
		case <-t.C:
		case <-ctx.Done():
			t.Stop()
			return true, ctx.Err()
		}
	}
	return true, nil
}

// ErrOpt configures a fault point. See ErrCfg.
type ErrOpt = func(*errCfg)

// Prob takes a probability between 0.0 and 1.0 and applies it to the given error.
// Prob(0) never fires and Prob(1) always fires. It panics if p is NaN or outside [0, 1].
func Prob[T float32 | float64](p T) ErrOpt {
	if p != p {
		panic("Prob: probability is NaN")
	}
	BetweenInclusive(p, 0, 1)
	var prob uint64
	if p >= 1 {
		prob = 1 << 63
	} else {
		prob = uint64(float64(p) * probScale)
	}
	return func(e *errCfg) {
		e.probability = prob
	}
}

// WithSeed seeds this fault point's random source, overriding the global seed.
func WithSeed(seed int64) ErrOpt {
	return func(e *errCfg) {
		e.dice = rand.NewSource(seed)
		e.seeded = true
	}
}

// WithError makes the fault return exactly err (not wrapped) when it fires.
// Without it a fault returns an error wrapping ErrFault. Combined with Delay,
// the fault sleeps and then returns err. If WithPanic is also given the panic
// wins.
func WithError(err error) ErrOpt {
	NotNil(err)
	return func(e *errCfg) {
		e.errFactory = func(string) error { return err }
		e.errSet = true
	}
}

// WithErrorFunc makes the fault return f(name) when it fires. The error is
// returned exactly, not wrapped. It composes with Delay and the predicates
// like WithError; f runs after any Delay. If WithPanic is also given the panic
// wins. WithErrorFunc panics if f is nil.
func WithErrorFunc(f ErrCondition) ErrOpt {
	NotNil(f)
	return func(e *errCfg) {
		e.errFactory = f
		e.errSet = true
	}
}

// WithPanic makes ErrPoint and ErrPointCtx panic with v when the fault fires,
// after any Delay, instead of returning an error. v must be non-nil; WithPanic
// panics if it is nil. A panic wins over WithError and WithErrorFunc, and over
// the latency-only behavior of Delay.
//
// FaultTransport and FaultHandler keep their HTTP semantics and ignore the
// panic: with an HTTP fault they inject it, and without one they fail before
// headers as usual. If the context ends during a Delay, ErrPointCtx returns
// ctx.Err() and does not panic.
func WithPanic(v any) ErrOpt {
	NotNil(v)
	return func(e *errCfg) {
		e.panicValue = v
		e.panicSet = true
	}
}

// Once is Times(1): the fault fires at most once over the point's lifetime.
func Once() ErrOpt {
	return Times(1)
}

// Times makes the fault fire at most n times over the point's lifetime. n == 0
// never fires; a negative n panics. The budget is exact under concurrent
// checks and is not replenished by ErrResetStats.
func Times(n int) ErrOpt {
	if n < 0 {
		panic("Times: n must not be negative")
	}
	return func(e *errCfg) {
		e.times = int64(n)
		e.timesSet = true
	}
}

// After makes the first n checks of the point ineligible; only check n+1 and
// later may fire. It composes with Every, Times and the probability predicates.
// A negative n panics.
func After(n int) ErrOpt {
	if n < 0 {
		panic("After: n must not be negative")
	}
	return func(e *errCfg) {
		e.after = int64(n)
	}
}

// Every makes only checks whose 1-based index is a multiple of n eligible. It
// composes with After, Times and the probability predicates. n must be
// positive; Every panics otherwise.
func Every(n int) ErrOpt {
	if n <= 0 {
		panic("Every: n must be positive")
	}
	return func(e *errCfg) {
		e.every = int64(n)
	}
}

// Delay makes the fault sleep for d when it fires. Unless WithError is also
// given, ErrPoint then returns nil, so the fault only adds latency. Combine
// with Prob to delay a fraction of calls.
func Delay(d time.Duration) ErrOpt {
	return func(e *errCfg) {
		e.delay = d
		e.delaySet = true
	}
}

// ErrCfg configures the fault point name, replacing any previous config and
// resetting its stats. With no options the fault always fires and returns an
// error wrapping ErrFault.
func ErrCfg(name string, opts ...ErrOpt) {
	cfg := defaultCfg()
	for _, o := range opts {
		o(cfg)
	}
	if !cfg.seeded {
		cfg.dice = rand.NewSource(nameSeed(FaultSeed(), name))
	}
	errLock.Lock()
	defer errLock.Unlock()
	errCfgMap[name] = cfg
}

// ErrReset removes every configured fault point.
func ErrReset() {
	errLock.Lock()
	defer errLock.Unlock()
	errCfgMap = map[string]*errCfg{}
}

// ErrRemove removes the fault point name. Unknown names are ignored.
func ErrRemove(name string) {
	errLock.Lock()
	defer errLock.Unlock()
	delete(errCfgMap, name)
}

// Cleanuper is satisfied by *testing.T, *testing.B and *testing.F.
type Cleanuper interface {
	Cleanup(func())
}

// WithFaults isolates a test's faults. It saves the current fault points,
// removes them all, and registers a t.Cleanup that restores the saved ones, so
// faults configured by the test do not leak into later tests.
//
// The fault set is one global, so WithFaults must not be used from tests that
// call t.Parallel: parallel tests would see and clobber each other's faults.
func WithFaults(t Cleanuper) {
	errLock.Lock()
	saved := errCfgMap
	errCfgMap = map[string]*errCfg{}
	errLock.Unlock()
	t.Cleanup(func() {
		errLock.Lock()
		defer errLock.Unlock()
		errCfgMap = saved
	})
}

// FaultStats is a snapshot of how often a fault point was reached and fired.
type FaultStats struct {
	// Checks is the number of times the fault point was reached.
	Checks int64
	// Fired is the number of times the fault fired.
	Fired int64
}

// ErrStats returns the stats for the fault point name, or the zero value if it
// is not configured. The two fields are read separately, not as one atomic
// snapshot, so under concurrent use they may be slightly out of step; Fired is
// never greater than Checks.
func ErrStats(name string) FaultStats {
	errLock.RLock()
	cfg, ok := errCfgMap[name]
	errLock.RUnlock()
	if !ok {
		return FaultStats{}
	}
	// Load passes first: passes is incremented after checks, so a later checks
	// load can only be >= the passes seen.
	fired := cfg.passes.Load()
	return FaultStats{Checks: cfg.checks.Load(), Fired: fired}
}

// ErrResetStats zeroes the stats for the fault point name, leaving its config
// in place. Occurrence state is not stats: a Times budget is not replenished
// and After/Every keep their position. Unknown names are ignored.
func ErrResetStats(name string) {
	errLock.RLock()
	cfg, ok := errCfgMap[name]
	errLock.RUnlock()
	if !ok {
		return
	}
	cfg.checks.Store(0)
	cfg.passes.Store(0)
	cfg.fails.Store(0)
}

func defaultCfg() *errCfg {
	cfg := new(errCfg)
	cfg.probability = 1 << 63
	cfg.dice = rand.NewSource(FaultSeed())
	cfg.errFactory = defaultErrFactory
	return cfg
}
