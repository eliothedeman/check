package check

import (
	"slices"
	"testing"
)

func TestFaultNames(t *testing.T) {
	WithFaults(t)
	names := FaultNames()
	if names == nil {
		t.Fatal("FaultNames() = nil, want an empty non-nil slice")
	}
	if len(names) != 0 {
		t.Fatalf("FaultNames() = %v, want empty", names)
	}

	ErrCfg("b")
	ErrCfg("a")
	ErrCfg("c")
	if got, want := FaultNames(), []string{"a", "b", "c"}; !slices.Equal(got, want) {
		t.Fatalf("FaultNames() = %v, want %v", got, want)
	}
}

func TestFaults(t *testing.T) {
	WithFaults(t)
	faults := Faults()
	if faults == nil {
		t.Fatal("Faults() = nil, want an empty non-nil slice")
	}
	if len(faults) != 0 {
		t.Fatalf("Faults() = %v, want empty", faults)
	}

	ErrCfg("b", Prob(0.0))
	ErrCfg("a")
	_ = ErrPoint("a")

	want := []FaultInfo{
		{Name: "a", Stats: FaultStats{Checks: 1, Fired: 1}},
		{Name: "b", Stats: FaultStats{Checks: 0, Fired: 0}},
	}
	got := Faults()
	if !slices.Equal(got, want) {
		t.Fatalf("Faults() = %+v, want %+v", got, want)
	}

	// Faults returns a snapshot, not a live view.
	_ = ErrPoint("a")
	_ = ErrPoint("b")
	if !slices.Equal(got, want) {
		t.Fatalf("a returned FaultInfo changed: %+v", got)
	}
	if got := Faults(); got[0].Stats != (FaultStats{Checks: 2, Fired: 2}) ||
		got[1].Stats != (FaultStats{Checks: 1, Fired: 0}) {
		t.Fatalf("fresh Faults() = %+v, want updated snapshots", got)
	}
}

func TestErrUnused(t *testing.T) {
	WithFaults(t)
	unused := ErrUnused()
	if unused == nil {
		t.Fatal("ErrUnused() = nil, want an empty non-nil slice")
	}
	if len(unused) != 0 {
		t.Fatalf("ErrUnused() = %v, want empty", unused)
	}

	ErrCfg("used")
	ErrCfg("unused")
	if got, want := ErrUnused(), []string{"unused", "used"}; !slices.Equal(got, want) {
		t.Fatalf("ErrUnused() before reaching any point = %v, want %v", got, want)
	}

	_ = ErrPoint("used")
	if got, want := ErrUnused(), []string{"unused"}; !slices.Equal(got, want) {
		t.Fatalf("ErrUnused() after reaching used = %v, want %v", got, want)
	}

	_ = ErrPoint("unused")
	if got := ErrUnused(); len(got) != 0 {
		t.Fatalf("ErrUnused() after reaching every point = %v, want empty", got)
	}
	if ErrUnused() == nil {
		t.Fatal("ErrUnused() = nil after reaching every point, want empty non-nil slice")
	}
}
