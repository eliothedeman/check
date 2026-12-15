package check

import "sort"

// FaultInfo is one configured fault point and a snapshot of its stats.
type FaultInfo struct {
	// Name is the point's name as passed to ErrCfg.
	Name string
	// Stats is the point's stats at the time of the snapshot.
	Stats FaultStats
}

// FaultNames returns the names of every configured fault point, sorted. It
// returns an empty, non-nil slice when no points are configured.
func FaultNames() []string {
	cfgs := faultSnapshot()
	names := make([]string, 0, len(cfgs))
	for name := range cfgs {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// Faults returns every configured fault point with a stats snapshot, sorted by
// name. It returns an empty, non-nil slice when no points are configured.
func Faults() []FaultInfo {
	cfgs := faultSnapshot()
	faults := make([]FaultInfo, 0, len(cfgs))
	for name, cfg := range cfgs {
		faults = append(faults, FaultInfo{Name: name, Stats: statsOf(cfg)})
	}
	sort.Slice(faults, func(i, j int) bool { return faults[i].Name < faults[j].Name })
	return faults
}

// ErrUnused returns the names of configured fault points that have never been
// checked, sorted. Use it to assert that a fault test reached every point it
// configured. It returns an empty, non-nil slice when every point was reached
// or none are configured.
func ErrUnused() []string {
	cfgs := faultSnapshot()
	unused := make([]string, 0, len(cfgs))
	for name, cfg := range cfgs {
		if cfg.checks.Load() == 0 {
			unused = append(unused, name)
		}
	}
	sort.Strings(unused)
	return unused
}

// faultSnapshot copies the registry under its read lock. Callers hold no lock
// while reading stats, so a snapshot never blocks a sleeping fault.
func faultSnapshot() map[string]*errCfg {
	errLock.RLock()
	defer errLock.RUnlock()
	cfgs := make(map[string]*errCfg, len(errCfgMap))
	for name, cfg := range errCfgMap {
		cfgs[name] = cfg
	}
	return cfgs
}

// statsOf takes a stats snapshot of cfg. Fired is loaded first so it cannot
// exceed the Checks seen.
func statsOf(cfg *errCfg) FaultStats {
	fired := cfg.passes.Load()
	return FaultStats{Checks: cfg.checks.Load(), Fired: fired}
}
