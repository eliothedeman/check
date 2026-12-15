package check_test

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/eliothedeman/check"
)

// A FaultReader consults its fault point before every read. Here the point
// always returns io.ErrUnexpectedEOF, so the payload is never read.
func ExampleFaultReader() {
	defer check.ErrReset()

	check.ErrCfg("disk.read", check.WithError(io.ErrUnexpectedEOF))
	r := check.FaultReader("disk.read", strings.NewReader("payload"))

	_, err := r.Read(make([]byte, 7))
	fmt.Println(errors.Is(err, io.ErrUnexpectedEOF))

	// Output:
	// true
}
