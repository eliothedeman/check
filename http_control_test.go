package check

import (
	"errors"
	"io"
	"net/http"
	"testing"
)

// httpControlNoPanic runs f and fails the test if it panics. It returns
// normally when f did not panic. (Panics asserts that a panic happens, which is
// the opposite of what the HTTP panic-fault tests need.)
func httpControlNoPanic(t *testing.T, f func()) {
	t.Helper()
	defer func() {
		if v := recover(); v != nil {
			t.Fatalf("unexpected panic: %v", v)
		}
	}()
	f()
}

func TestHTTPTimesTransport(t *testing.T) {
	c, url, up := transportSide(t)
	ErrCfg("p", HTTP(StatusFault(503)), Times(1))

	resp, err := get(testCtx(t), c, url)
	if err != nil {
		t.Fatal(err)
	}
	Eq(resp.StatusCode, 503)
	if _, err := readAll(t, resp); err != nil {
		t.Fatal(err)
	}
	Eq(up.hits.Load(), 0, "upstream was called while the fault fired")

	resp, err = get(testCtx(t), c, url)
	if err != nil {
		t.Fatal(err)
	}
	Eq(resp.StatusCode, http.StatusOK)
	body, err := readAll(t, resp)
	if err != nil {
		t.Fatal(err)
	}
	Eq(body, plainBody)
	Eq(up.hits.Load(), 1, "second request should reach upstream")
	Eq(ErrStats("p"), FaultStats{Checks: 2, Fired: 1})
}

func TestHTTPAfterHandler(t *testing.T) {
	c, url, up := handlerSide(t)
	ErrCfg("p", HTTP(StatusFault(503)), After(1))

	resp, err := get(testCtx(t), c, url)
	if err != nil {
		t.Fatal(err)
	}
	Eq(resp.StatusCode, http.StatusOK)
	body, err := readAll(t, resp)
	if err != nil {
		t.Fatal(err)
	}
	Eq(body, plainBody)

	resp, err = get(testCtx(t), c, url)
	if err != nil {
		t.Fatal(err)
	}
	Eq(resp.StatusCode, 503)
	if _, err := readAll(t, resp); err != nil {
		t.Fatal(err)
	}
	Eq(up.hits.Load(), 1, "only the ineligible request should reach upstream")
	Eq(ErrStats("p"), FaultStats{Checks: 2, Fired: 1})
}

func TestHTTPEveryTransport(t *testing.T) {
	c, url, up := transportSide(t)
	ErrCfg("p", HTTP(StatusFault(503)), Every(2))

	wantStatus := []int{http.StatusOK, 503, http.StatusOK}
	for i, want := range wantStatus {
		resp, err := get(testCtx(t), c, url)
		if err != nil {
			t.Fatalf("request %d: %v", i+1, err)
		}
		if resp.StatusCode != want {
			_ = resp.Body.Close()
			t.Fatalf("request %d status = %d, want %d", i+1, resp.StatusCode, want)
		}
		if _, err := readAll(t, resp); err != nil {
			t.Fatalf("request %d body: %v", i+1, err)
		}
	}
	Eq(up.hits.Load(), 2, "only requests 1 and 3 should reach upstream")
	Eq(ErrStats("p"), FaultStats{Checks: 3, Fired: 1})
}

func TestHTTPPanicIgnoredTransport(t *testing.T) {
	c, url, up := transportSide(t)
	ErrCfg("p", WithPanic("boom"))

	var err error
	httpControlNoPanic(t, func() {
		var resp *http.Response
		resp, err = get(testCtx(t), c, url)
		if resp != nil {
			_ = resp.Body.Close()
		}
	})
	if err == nil {
		t.Fatal("request succeeded, want the FailBeforeHeaders error")
	}
	if !errors.Is(err, ErrFault) {
		t.Errorf("error does not wrap ErrFault: %v", err)
	}
	Eq(up.hits.Load(), 0, "upstream was called")
	Eq(ErrStats("p"), FaultStats{Checks: 1, Fired: 1})
}

func TestHTTPPanicIgnoredHandler(t *testing.T) {
	c, url, up := handlerSide(t)
	ErrCfg("p", WithPanic("boom"))

	var err error
	httpControlNoPanic(t, func() {
		var resp *http.Response
		resp, err = get(testCtx(t), c, url)
		if resp != nil {
			_ = resp.Body.Close()
		}
	})
	if err == nil {
		t.Fatal("request succeeded, want a closed connection")
	}
	if !errors.Is(err, io.EOF) && !isReset(err) {
		t.Errorf("want EOF (or reset), got %v", err)
	}
	Eq(up.hits.Load(), 0, "upstream was called")
	Eq(ErrStats("p"), FaultStats{Checks: 1, Fired: 1})
}
