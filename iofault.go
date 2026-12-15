package check

import (
	"io"
)

// FaultReader wraps r so that every Read is gated by the fault point name.
//
// Read first calls ErrPoint(name) exactly once. If that returns an error, Read
// returns (0, err) and does not call the underlying reader. If ErrPoint returns
// nil, Read reads from the underlying reader. A fault that only has Delay
// therefore sleeps in ErrPoint and then the read goes through, and a panic
// raised by the fault point (for example a WithPanic fault) propagates to the
// caller.
//
// The point is looked up on every operation, so configuring or removing it
// after the wrapper was created takes effect on the next Read. The fault point
// is checked once per Read, never once per byte.
//
// The wrapper itself is immutable, so concurrent Reads are safe if the
// underlying reader is. FaultReader panics if r is nil, including a typed nil
// boxed in the io.Reader interface.
func FaultReader(name string, r io.Reader) io.Reader {
	NotNil(r, "FaultReader: reader")
	return &ioFaultReader{name: name, r: r}
}

// ioFaultReader is the wrapper returned by FaultReader.
type ioFaultReader struct {
	name string
	r    io.Reader
}

// Read gates reading from the underlying reader on the fault point.
func (f *ioFaultReader) Read(p []byte) (int, error) {
	if err := ErrPoint(f.name); err != nil {
		return 0, err
	}
	return f.r.Read(p)
}

// FaultWriter wraps w so that every Write is gated by the fault point name.
//
// Write first calls ErrPoint(name) exactly once. If that returns an error,
// Write returns (0, err) and does not call the underlying writer. If ErrPoint
// returns nil, the bytes are written through. A fault that only has Delay
// therefore sleeps in ErrPoint and then the write goes through, and a panic
// raised by the fault point propagates to the caller.
//
// The point is looked up on every operation, so configuring or removing it
// after the wrapper was created takes effect on the next Write. The fault
// point is checked once per Write, never once per byte.
//
// The wrapper itself is immutable, so concurrent Writes are safe if the
// underlying writer is. FaultWriter panics if w is nil, including a typed nil
// boxed in the io.Writer interface.
func FaultWriter(name string, w io.Writer) io.Writer {
	NotNil(w, "FaultWriter: writer")
	return &ioFaultWriter{name: name, w: w}
}

// ioFaultWriter is the wrapper returned by FaultWriter.
type ioFaultWriter struct {
	name string
	w    io.Writer
}

// Write gates writing to the underlying writer on the fault point.
func (f *ioFaultWriter) Write(p []byte) (int, error) {
	if err := ErrPoint(f.name); err != nil {
		return 0, err
	}
	return f.w.Write(p)
}

// FaultReadCloser wraps rc so that every Read is gated by the fault point name.
//
// Read behaves exactly like FaultReader.Read: it calls ErrPoint(name) once and,
// if that returns an error, returns (0, err) without calling the underlying
// reader. Close calls the underlying Close directly and does not consult the
// fault point, because the fault point models an I/O operation and not a
// lifecycle event. Close still forwards the underlying Close's error.
//
// The point is looked up on every Read, so configuring or removing it after the
// wrapper was created takes effect on the next Read.
//
// The wrapper itself is immutable, so concurrent operations are safe if the
// underlying read closer is. FaultReadCloser panics if rc is nil, including a
// typed nil boxed in the io.ReadCloser interface.
func FaultReadCloser(name string, rc io.ReadCloser) io.ReadCloser {
	NotNil(rc, "FaultReadCloser: read closer")
	return &ioFaultReadCloser{name: name, rc: rc}
}

// ioFaultReadCloser is the wrapper returned by FaultReadCloser.
type ioFaultReadCloser struct {
	name string
	rc   io.ReadCloser
}

// Read gates reading from the underlying read closer on the fault point.
func (f *ioFaultReadCloser) Read(p []byte) (int, error) {
	if err := ErrPoint(f.name); err != nil {
		return 0, err
	}
	return f.rc.Read(p)
}

// Close closes the underlying read closer without consulting the fault point.
func (f *ioFaultReadCloser) Close() error {
	return f.rc.Close()
}
