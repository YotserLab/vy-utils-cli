//go:build linux

package cpufreq

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
)

// sysfsProvider implements Provider on top of the Linux cpufreq sysfs
// interface. root defaults to /sys/devices/system/cpu and is injectable
// for tests.
type sysfsProvider struct {
	root string
}

func newProvider() Provider { return &sysfsProvider{root: "/sys/devices/system/cpu"} }

// newSysfsProvider builds a provider rooted at an arbitrary sysfs tree.
func newSysfsProvider(root string) Provider { return &sysfsProvider{root: root} }

func (p *sysfsProvider) cpufreqDir(cpu int) string {
	return filepath.Join(p.root, fmt.Sprintf("cpu%d", cpu), "cpufreq")
}

// domains returns policy domains as sorted lists of related CPUs.
// POL-R01, POL-R02, POL-R07, POL-R11
func (p *sysfsProvider) domains() ([][]int, error) {
	entries, err := os.ReadDir(p.root)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var domains [][]int
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		var cpu int
		if n, err := fmt.Sscanf(e.Name(), "cpu%d", &cpu); n != 1 || err != nil {
			continue
		}
		dir := p.cpufreqDir(cpu)
		if st, err := os.Stat(dir); err != nil || !st.IsDir() {
			continue
		}
		related, err := readIntList(filepath.Join(dir, "related_cpus"))
		if err != nil || len(related) == 0 {
			related = []int{cpu}
		}
		sort.Ints(related)
		key := strings.Trim(strings.Join(strings.Fields(fmt.Sprint(related)), ","), "[]")
		if seen[key] {
			continue
		}
		seen[key] = true
		domains = append(domains, related)
	}
	sort.Slice(domains, func(i, j int) bool { return domains[i][0] < domains[j][0] })
	if len(domains) == 0 {
		return nil, errors.New("cpufreq: no cpufreq policies found (driver loaded? intel_pstate/acpi-cpufreq)")
	}
	return domains, nil
}

// POL-R03, POL-R04, POL-R05, POL-R06
func (p *sysfsProvider) policyFor(domain []int) Policy {
	dir := p.cpufreqDir(domain[0])
	pol := Policy{
		CPU:         domain[0],
		Related:     domain,
		Unit:        UnitMHz,
		Min:         readKHz(dir, "scaling_min_freq"),
		Max:         readKHz(dir, "scaling_max_freq"),
		Cur:         firstKHz(dir, "scaling_cur_freq", "cpuinfo_cur_freq"),
		HardwareMin: readKHz(dir, "cpuinfo_min_freq"),
		HardwareMax: readKHz(dir, "cpuinfo_max_freq"),
		Driver:      readStr(dir, "scaling_driver"),
		Governor:    readStr(dir, "scaling_governor"),
		Governors:   readFields(dir, "scaling_available_governors"),
		EPP:         readStr(dir, "energy_performance_preference"),
		EPPs:        readFields(dir, "energy_performance_available_preferences"),
	}
	pol.Writable = syscall.Access(filepath.Join(dir, "scaling_min_freq"), 0x2 /*W_OK*/) == nil
	return pol
}

func (p *sysfsProvider) Policies() ([]Policy, error) {
	doms, err := p.domains()
	if err != nil {
		return nil, err
	}
	pols := make([]Policy, len(doms))
	for i, d := range doms {
		pols[i] = p.policyFor(d)
	}
	return pols, nil
}

// POL-R08, POL-R09, POL-R10
func (p *sysfsProvider) Apply(cpu int, req Request) error {
	doms, err := p.domains()
	if err != nil {
		return err
	}
	var errs []error
	for _, d := range doms {
		if cpu >= 0 && !contains(d, cpu) {
			continue
		}
		if err := p.applyDomain(d, req); err != nil {
			errs = append(errs, fmt.Errorf("cpu%d: %w", d[0], err))
		}
	}
	if cpu >= 0 && len(errs) == 0 {
		for _, d := range doms {
			if contains(d, cpu) {
				return nil
			}
		}
		return fmt.Errorf("cpu%d: no such cpufreq policy", cpu)
	}
	return errors.Join(errs...)
}

// applyDomain writes one policy domain in a safe order: governor first
// (governor switches may reset limits), then min/max keeping min <= max
// valid at every intermediate step.
// LIM-R01, LIM-R02, LIM-R03, LIM-R04, LIM-R05, LIM-R06, LIM-R08
func (p *sysfsProvider) applyDomain(domain []int, req Request) error {
	dir := p.cpufreqDir(domain[0])
	if req.Governor != nil {
		if err := writeFile(filepath.Join(dir, "scaling_governor"), *req.Governor); err != nil {
			return fmt.Errorf("governor: %w", err)
		}
	}
	if req.EPP != nil {
		if err := writeFile(filepath.Join(dir, "energy_performance_preference"), *req.EPP); err != nil {
			return fmt.Errorf("epp: %w", err)
		}
	}
	if req.Min == nil && req.Max == nil {
		return nil
	}
	curMin := readRaw(dir, "scaling_min_freq")
	curMax := readRaw(dir, "scaling_max_freq")
	hwMin := readRaw(dir, "cpuinfo_min_freq")
	hwMax := readRaw(dir, "cpuinfo_max_freq")

	wantMin, wantMax := curMin, curMax
	if req.Min != nil {
		wantMin = *req.Min * 1000
	}
	if req.Max != nil {
		wantMax = *req.Max * 1000
	}
	if req.Min != nil && req.Max == nil && wantMin > curMax {
		return fmt.Errorf("min %d MHz above current max %d MHz: set -max too", wantMin/1000, curMax/1000)
	}
	if req.Min == nil && req.Max != nil && wantMax < curMin {
		return fmt.Errorf("max %d MHz below current min %d MHz: set -min too", wantMax/1000, curMin/1000)
	}
	if wantMin > wantMax {
		return fmt.Errorf("min %d MHz above max %d MHz", wantMin/1000, wantMax/1000)
	}
	if hwMin >= 0 && wantMin < hwMin || hwMax >= 0 && wantMax > hwMax {
		return fmt.Errorf("limits out of hardware range [%d, %d] MHz", hwMin/1000, hwMax/1000)
	}

	writeMin := func() error {
		if req.Min == nil {
			return nil
		}
		return writeFile(filepath.Join(dir, "scaling_min_freq"), strconv.FormatInt(wantMin, 10))
	}
	writeMax := func() error {
		if req.Max == nil {
			return nil
		}
		return writeFile(filepath.Join(dir, "scaling_max_freq"), strconv.FormatInt(wantMax, 10))
	}

	// Raising the floor above the current ceiling requires lifting the
	// ceiling first; every other case can safely write min before max.
	if req.Min != nil && req.Max != nil && wantMin > curMax {
		if err := writeMax(); err != nil {
			return fmt.Errorf("max: %w", err)
		}
		if err := writeMin(); err != nil {
			return fmt.Errorf("min: %w", err)
		}
		return nil
	}
	if err := writeMin(); err != nil {
		return fmt.Errorf("min: %w", err)
	}
	if err := writeMax(); err != nil {
		return fmt.Errorf("max: %w", err)
	}
	return nil
}

func contains(s []int, v int) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

func readStr(dir, name string) string {
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func readFields(dir, name string) []string {
	s := readStr(dir, name)
	if s == "" {
		return nil
	}
	return strings.Fields(s)
}

// readIntList parses a Linux cpulist file ("0-3,8" → [0 1 2 3 8]). POL-R02
func readIntList(path string) ([]int, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var out []int
	for _, tok := range strings.Split(strings.TrimSpace(string(b)), ",") {
		lo, hi, _ := strings.Cut(tok, "-")
		a, err1 := strconv.Atoi(strings.TrimSpace(lo))
		if err1 != nil {
			continue
		}
		z := a
		if hi != "" {
			if v, err := strconv.Atoi(strings.TrimSpace(hi)); err == nil {
				z = v
			}
		}
		for i := a; i <= z; i++ {
			out = append(out, i)
		}
	}
	return out, nil
}

// readRaw reads a raw sysfs integer (-1 when unavailable).
func readRaw(dir, name string) int64 {
	v, err := strconv.ParseInt(readStr(dir, name), 10, 64)
	if err != nil {
		return -1
	}
	return v
}

// readKHz reads a kHz value and returns MHz.
func readKHz(dir, name string) int64 {
	if v := readRaw(dir, name); v >= 0 {
		return v / 1000
	}
	return -1
}

func firstKHz(dir string, names ...string) int64 {
	for _, n := range names {
		if v := readKHz(dir, n); v >= 0 {
			return v
		}
	}
	return -1
}

func writeFile(path, content string) error {
	return os.WriteFile(path, []byte(content), 0)
}
