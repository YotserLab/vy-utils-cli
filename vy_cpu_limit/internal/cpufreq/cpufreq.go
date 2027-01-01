// Package cpufreq abstracts the platform mechanism used to inspect and
// change the runtime CPU frequency policy (min/max limits, governor and,
// when available, the energy-performance preference).
//
// Each supported platform provides a Provider implementation:
//   - Linux:   cpufreq sysfs (/sys/devices/system/cpu/cpu*/cpufreq)
//   - Windows: powercfg processor throttling settings
//   - others:  an Unsupported provider reporting ErrUnsupported
package cpufreq

import "errors"

// ErrUnsupported is returned on platforms without a real backend. POL-R15
var ErrUnsupported = errors.New("cpufreq: platform not supported")

// UnitMHz indicates limits are expressed in MHz.
// UnitPercent indicates limits are expressed as a percentage of the
// processor's maximum performance (Windows powercfg throttling).
const (
	UnitMHz     = "MHz"
	UnitPercent = "%"
)

// Policy describes one CPU frequency policy domain. On Linux a policy
// domain is the set of CPUs sharing a cpufreq policy (related_cpus);
// on Windows there is a single system-wide domain.
type Policy struct {
	CPU         int      `json:"cpu"`       // representative (lowest) CPU number of the domain
	Related     []int    `json:"related"`   // all CPUs sharing this policy
	Driver      string   `json:"driver"`    // e.g. intel_pstate, acpi-cpufreq ("" when unknown)
	Governor    string   `json:"governor"`  // current scaling governor
	Governors   []string `json:"governors"` // available governors
	Min         int64    `json:"min"`       // current minimum limit, in Unit
	Max         int64    `json:"max"`       // current maximum limit, in Unit
	Cur         int64    `json:"cur"`       // current frequency (-1 when unavailable)
	HardwareMin int64    `json:"hw_min"`    // hardware lower bound (-1 when unknown)
	HardwareMax int64    `json:"hw_max"`    // hardware upper bound (-1 when unknown)
	EPP         string   `json:"epp"`       // energy performance preference ("" when n/a)
	EPPs        []string `json:"epps"`      // available EPP values
	Unit        string   `json:"unit"`      // UnitMHz or UnitPercent
	Writable    bool     `json:"writable"`  // whether limits look writable (e.g. running as root)
}

// Request carries optional changes to a policy. Nil fields are left alone.
type Request struct {
	Min      *int64
	Max      *int64
	Governor *string
	EPP      *string
}

// Provider is the platform backend (Strategy pattern). Implementations
// must be safe for sequential use from a single goroutine.
type Provider interface {
	// Policies returns the current policy of every policy domain,
	// ordered by representative CPU.
	Policies() ([]Policy, error)
	// Apply changes the policy of one CPU (the domain containing it)
	// or of every domain when cpu < 0. Errors on individual domains
	// are collected: Apply keeps applying to the remaining domains and
	// returns an error joining all failures.
	Apply(cpu int, req Request) error
}

// New returns the Provider for the running platform.
func New() Provider { return newProvider() }

// Clamp coerces v into [lo, hi]; unknown bounds (< 0) are ignored.
func Clamp(v, lo, hi int64) int64 {
	if lo >= 0 && v < lo {
		return lo
	}
	if hi >= 0 && v > hi {
		return hi
	}
	return v
}
