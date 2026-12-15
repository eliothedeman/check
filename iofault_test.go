package check

import (
	"errors"
	"sync"
	"testing"
	"time"
)

// ioCountReader counts how often Read is called and serves fixed data.
type ioCountReader struct {
	reads int
	data  string
}

func (c *ioCountReader) Read(p []byte) (int, error) {
	c.reads++
	return copy(p, c.data), nil
}

// ioCountWriter counts how often Write is called and records the bytes.
type ioCountWriter struct {
	writes int
	buf    []byte
}

func (w *ioCountWriter) Write(p []byte) (int, error) {
	w.writes++
	w.buf = append(w.buf, p...)
	return len(p), nil
}

// ioStaticReader fills every buffer without any state, so it can be read from
// concurrently.
type ioStaticReader struct{}

func (ioStaticReader) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = 'x'
	}
	return len(p), nil
}

// ioPanicValue runs f and returns the value it panicked with, or nil if f
// returned normally.
func ioPanicValue(f func()) (v any) {
	defer func() { v = recover() }()
	f()
	return nil
}

// ioReadCloser counts reads and closes and optionally fails Close.
type ioReadCloser struct {
	reads    int
	closes   int
	closeErr error
}

func (r *ioReadCloser) Read(p []byte) (int, error) {
	r.reads++
	return copy(p, "data"), nil
}

func (r *ioReadCloser) Close() error {
	r.closes++
	return r.closeErr
}

func TestFaultReader(t *testing.T) {
	t.Run("always faults without reading", func(t *testing.T) {
		WithFaults(t)
		ErrCfg("io.read.always")

		src := &ioCountReader{data: "hello"}
		r := FaultReader("io.read.always", src)
		n, err := r.Read(make([]byte, 8))
		Eq(n, 0)
		ErrIs(err, ErrFault)
		Eq(src.reads, 0)

		stats := ErrStats("io.read.always")
		Eq(stats.Checks, int64(1))
		Eq(stats.Fired, int64(1))
	})

	t.Run("WithError returns the exact error", func(t *testing.T) {
		WithFaults(t)
		sentinel := errors.New("disk read failed")
		ErrCfg("io.read.sentinel", WithError(sentinel))

		src := &ioCountReader{data: "hello"}
		r := FaultReader("io.read.sentinel", src)
		n, err := r.Read(make([]byte, 8))
		Eq(n, 0)
		if err != sentinel {
			t.Fatalf("err = %v, want exact sentinel %v", err, sentinel)
		}
		Eq(src.reads, 0)
	})

	t.Run("Prob zero passes through", func(t *testing.T) {
		WithFaults(t)
		ErrCfg("io.read.prob0", Prob(0.0))

		src := &ioCountReader{data: "hello"}
		r := FaultReader("io.read.prob0", src)
		buf := make([]byte, 8)
		n, err := r.Read(buf)
		NoErr(err)
		Eq(n, 5)
		Eq(string(buf[:n]), "hello")
		Eq(src.reads, 1)

		stats := ErrStats("io.read.prob0")
		Eq(stats.Checks, int64(1))
		Eq(stats.Fired, int64(0))
	})

	t.Run("Prob one faults", func(t *testing.T) {
		WithFaults(t)
		ErrCfg("io.read.prob1", Prob(1.0))

		src := &ioCountReader{data: "hello"}
		r := FaultReader("io.read.prob1", src)
		n, err := r.Read(make([]byte, 8))
		Eq(n, 0)
		ErrIs(err, ErrFault)
		Eq(src.reads, 0)
	})

	t.Run("Delay sleeps then reads through", func(t *testing.T) {
		WithFaults(t)
		const delay = 25 * time.Millisecond
		ErrCfg("io.read.delay", Delay(delay))

		src := &ioCountReader{data: "hello"}
		r := FaultReader("io.read.delay", src)
		buf := make([]byte, 8)
		start := time.Now()
		n, err := r.Read(buf)
		elapsed := time.Since(start)
		NoErr(err)
		Eq(n, 5)
		Eq(string(buf[:n]), "hello")
		Eq(src.reads, 1)
		if elapsed < delay {
			t.Fatalf("elapsed = %v, want at least %v", elapsed, delay)
		}
	})

	t.Run("Delay and WithError sleeps then fails without reading", func(t *testing.T) {
		WithFaults(t)
		const delay = 25 * time.Millisecond
		sentinel := errors.New("slow failure")
		ErrCfg("io.read.delayerr", Delay(delay), WithError(sentinel))

		src := &ioCountReader{data: "hello"}
		r := FaultReader("io.read.delayerr", src)
		start := time.Now()
		n, err := r.Read(make([]byte, 8))
		elapsed := time.Since(start)
		Eq(n, 0)
		if err != sentinel {
			t.Fatalf("err = %v, want exact sentinel %v", err, sentinel)
		}
		Eq(src.reads, 0)
		if elapsed < delay {
			t.Fatalf("elapsed = %v, want at least %v", elapsed, delay)
		}
	})

	t.Run("configuration after construction takes effect", func(t *testing.T) {
		WithFaults(t)
		src := &ioCountReader{data: "hello"}
		r := FaultReader("io.read.late", src)

		buf := make([]byte, 8)
		n, err := r.Read(buf)
		NoErr(err)
		Eq(n, 5)
		Eq(src.reads, 1)

		sentinel := errors.New("late fault")
		ErrCfg("io.read.late", WithError(sentinel))
		n, err = r.Read(buf)
		Eq(n, 0)
		if err != sentinel {
			t.Fatalf("err = %v, want exact sentinel %v", err, sentinel)
		}
		Eq(src.reads, 1)

		ErrRemove("io.read.late")
		n, err = r.Read(buf)
		NoErr(err)
		Eq(n, 5)
		Eq(src.reads, 2)
	})

	t.Run("panic fault propagates", func(t *testing.T) {
		WithFaults(t)
		const panicText = "io fault panic"
		ErrCfg("io.read.panic", WithPanic(panicText))

		src := &ioCountReader{data: "hello"}
		r := FaultReader("io.read.panic", src)
		v := ioPanicValue(func() { _, _ = r.Read(make([]byte, 8)) })
		s, ok := v.(string)
		if !ok {
			t.Fatalf("panic value = %v (%T), want string %q", v, v, panicText)
		}
		Eq(s, panicText)
		Eq(src.reads, 0)
	})

	t.Run("nil reader panics", func(t *testing.T) {
		Panics(func() { FaultReader("io.read.nil", nil) })
		var src *ioCountReader
		Panics(func() { FaultReader("io.read.nil", src) })
	})
}

func TestFaultWriter(t *testing.T) {
	t.Run("fault does not touch the underlying writer", func(t *testing.T) {
		WithFaults(t)
		sentinel := errors.New("disk write failed")
		ErrCfg("io.write.fault", WithError(sentinel))

		dst := &ioCountWriter{}
		w := FaultWriter("io.write.fault", dst)
		n, err := w.Write([]byte("hello"))
		Eq(n, 0)
		if err != sentinel {
			t.Fatalf("err = %v, want exact sentinel %v", err, sentinel)
		}
		Eq(dst.writes, 0)
		Eq(len(dst.buf), 0)
	})

	t.Run("pass through writes correctly", func(t *testing.T) {
		WithFaults(t)
		ErrCfg("io.write.pass", Prob(0.0))
		dst := &ioCountWriter{}
		w := FaultWriter("io.write.pass", dst)
		n, err := w.Write([]byte("hello"))
		NoErr(err)
		Eq(n, 5)
		Eq(dst.writes, 1)
		Eq(string(dst.buf), "hello")
		stats := ErrStats("io.write.pass")
		Eq(stats.Checks, int64(1))
		Eq(stats.Fired, int64(0))
	})

	t.Run("Delay sleeps then writes through", func(t *testing.T) {
		WithFaults(t)
		const delay = 25 * time.Millisecond
		ErrCfg("io.write.delay", Delay(delay))

		dst := &ioCountWriter{}
		w := FaultWriter("io.write.delay", dst)
		start := time.Now()
		n, err := w.Write([]byte("hello"))
		elapsed := time.Since(start)
		NoErr(err)
		Eq(n, 5)
		Eq(string(dst.buf), "hello")
		if elapsed < delay {
			t.Fatalf("elapsed = %v, want at least %v", elapsed, delay)
		}
	})

	t.Run("panic fault propagates", func(t *testing.T) {
		WithFaults(t)
		const panicText = "io write panic"
		ErrCfg("io.write.panic", WithPanic(panicText))

		dst := &ioCountWriter{}
		w := FaultWriter("io.write.panic", dst)
		v := ioPanicValue(func() { _, _ = w.Write([]byte("hello")) })
		s, ok := v.(string)
		if !ok {
			t.Fatalf("panic value = %v (%T), want string %q", v, v, panicText)
		}
		Eq(s, panicText)
		Eq(dst.writes, 0)
	})

	t.Run("nil writer panics", func(t *testing.T) {
		Panics(func() { FaultWriter("io.write.nil", nil) })
		var dst *ioCountWriter
		Panics(func() { FaultWriter("io.write.nil", dst) })
	})
}

func TestFaultReadCloser(t *testing.T) {
	t.Run("read faults", func(t *testing.T) {
		WithFaults(t)
		sentinel := errors.New("connection reset")
		ErrCfg("io.rc.read", WithError(sentinel))

		src := &ioReadCloser{}
		rc := FaultReadCloser("io.rc.read", src)
		n, err := rc.Read(make([]byte, 8))
		Eq(n, 0)
		if err != sentinel {
			t.Fatalf("err = %v, want exact sentinel %v", err, sentinel)
		}
		Eq(src.reads, 0)
	})

	t.Run("close forwards and does not check the point", func(t *testing.T) {
		WithFaults(t)
		sentinel := errors.New("close failed")
		ErrCfg("io.rc.close")
		src := &ioReadCloser{closeErr: sentinel}
		rc := FaultReadCloser("io.rc.close", src)

		// A failing Read reaches the point once.
		n, err := rc.Read(make([]byte, 8))
		Eq(n, 0)
		ErrIs(err, ErrFault)
		Eq(src.reads, 0)
		Eq(ErrStats("io.rc.close").Checks, int64(1))

		// Close skips the point and forwards the underlying error.
		err = rc.Close()
		if err != sentinel {
			t.Fatalf("Close err = %v, want exact sentinel %v", err, sentinel)
		}
		Eq(src.closes, 1)
		Eq(ErrStats("io.rc.close").Checks, int64(1))
	})

	t.Run("pass through read", func(t *testing.T) {
		WithFaults(t)
		src := &ioReadCloser{}
		rc := FaultReadCloser("io.rc.pass", src)
		buf := make([]byte, 8)
		n, err := rc.Read(buf)
		NoErr(err)
		Eq(n, 4)
		Eq(string(buf[:n]), "data")
		Eq(src.reads, 1)
	})

	t.Run("nil read closer panics", func(t *testing.T) {
		Panics(func() { FaultReadCloser("io.rc.nil", nil) })
		var src *ioReadCloser
		Panics(func() { FaultReadCloser("io.rc.nil", src) })
	})
}

func TestFaultReaderConcurrent(t *testing.T) {
	WithFaults(t)
	ErrCfg("io.read.concurrent", Prob(0.5))

	const ops = 200
	var wg sync.WaitGroup
	var errs, oks int
	var mu sync.Mutex
	r := FaultReader("io.read.concurrent", ioStaticReader{})
	wg.Add(ops)
	for range ops {
		go func() {
			defer wg.Done()
			buf := make([]byte, 4)
			n, err := r.Read(buf)
			if err != nil {
				ErrIs(err, ErrFault)
				mu.Lock()
				errs++
				mu.Unlock()
				return
			}
			Eq(n, 4)
			mu.Lock()
			oks++
			mu.Unlock()
		}()
	}
	wg.Wait()

	Eq(errs+oks, ops)
	stats := ErrStats("io.read.concurrent")
	Eq(stats.Checks, int64(ops))
	Eq(stats.Fired, int64(errs))
}
