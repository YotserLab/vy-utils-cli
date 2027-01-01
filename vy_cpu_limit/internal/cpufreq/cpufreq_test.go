//go:build linux

package cpufreq

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// fakeSysfs builds a sysfs-like tree with two policy domains:
// cpu0-3 (shared related_cpus) and cpu4.
func fakeSysfs(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	mk := func(cpu int, files map[string]string) {
		dir := filepath.Join(root, "cpu"+strconv.Itoa(cpu), "cpufreq")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		base := map[string]string{
			"scaling_min_freq":                         "400000",
			"scaling_max_freq":                         "4200000",
			"cpuinfo_min_freq":                         "400000",
			"cpuinfo_max_freq":                         "4200000",
			"scaling_cur_freq":                         "2100000",
			"scaling_driver":                           "intel_pstate",
			"scaling_governor":                         "powersave",
			"scaling_available_governors":              "performance powersave",
			"energy_performance_available_preferences": "performance balance_performance balance_power power",
			"energy_performance_preference":            "balance_performance",
		}
		merged := map[string]string{}
		for k, v := range base {
			merged[k] = v
		}
		for k, v := range files {
			merged[k] = v
		}
		for k, v := range merged {
			if err := os.WriteFile(filepath.Join(dir, k), []byte(v), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	for i := 0; i < 4; i++ {
		mk(i, map[string]string{"related_cpus": "0-3"})
	}
	mk(4, map[string]string{"related_cpus": "4", "cpuinfo_max_freq": "4500000"})
	return root
}

func read(t *testing.T, root, cpu, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, cpu, "cpufreq", name))
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(b))
}

// POL-R01, POL-R02, POL-R11
func TestPoliciesDedupesRelatedCPUs(t *testing.T) {
	p := newSysfsProvider(fakeSysfs(t))
	pols, err := p.Policies()
	if err != nil {
		t.Fatal(err)
	}
	if len(pols) != 2 {
		t.Fatalf("want 2 domains, got %d: %+v", len(pols), pols)
	}
	if pols[0].CPU != 0 || len(pols[0].Related) != 4 {
		t.Fatalf("unexpected first domain: %+v", pols[0])
	}
	if pols[1].CPU != 4 || pols[1].Related[0] != 4 {
		t.Fatalf("unexpected second domain: %+v", pols[1])
	}
	if pols[0].Min != 400 || pols[0].Max != 4200 || pols[0].Cur != 2100 {
		t.Fatalf("freqs not converted to MHz: %+v", pols[0])
	}
	if pols[0].Governor != "powersave" || len(pols[0].Governors) != 2 {
		t.Fatalf("governor parse: %+v", pols[0])
	}
	if pols[0].EPP != "balance_performance" || len(pols[0].EPPs) != 4 {
		t.Fatalf("epp parse: %+v", pols[0])
	}
}

func i64(v int64) *int64 { return &v }
func s(v string) *string { return &v }

// POL-R08, LIM-R06
func TestApplySingleDomain(t *testing.T) {
	root := fakeSysfs(t)
	p := newSysfsProvider(root)
	if err := p.Apply(4, Request{Min: i64(1000), Max: i64(3000)}); err != nil {
		t.Fatal(err)
	}
	if got := read(t, root, "cpu4", "scaling_min_freq"); got != "1000000" {
		t.Fatalf("min not written: %s", got)
	}
	if got := read(t, root, "cpu4", "scaling_max_freq"); got != "3000000" {
		t.Fatalf("max not written: %s", got)
	}
	if got := read(t, root, "cpu0", "scaling_min_freq"); got != "400000" {
		t.Fatalf("cpu0 domain must be untouched, min=%s", got)
	}
}

// POL-R08, POL-R10
func TestApplyAllDomains(t *testing.T) {
	root := fakeSysfs(t)
	p := newSysfsProvider(root)
	if err := p.Apply(-1, Request{Governor: s("performance")}); err != nil {
		t.Fatal(err)
	}
	for _, cpu := range []string{"cpu0", "cpu4"} {
		if got := read(t, root, cpu, "scaling_governor"); got != "performance" {
			t.Fatalf("%s governor=%s", cpu, got)
		}
	}
}

// LIM-R05
func TestApplyRaisesMinAboveCurrentMax(t *testing.T) {
	root := fakeSysfs(t)
	p := newSysfsProvider(root)
	// New min (4300) is above current max (4200): max must be raised first.
	if err := p.Apply(4, Request{Min: i64(4300), Max: i64(4400)}); err != nil {
		t.Fatal(err)
	}
	if read(t, root, "cpu4", "scaling_max_freq") != "4400000" ||
		read(t, root, "cpu4", "scaling_min_freq") != "4300000" {
		t.Fatal("crossed limits not applied in safe order")
	}
}

// LIM-R04
func TestApplyRejectsMinAboveMax(t *testing.T) {
	p := newSysfsProvider(fakeSysfs(t))
	if err := p.Apply(4, Request{Min: i64(3000), Max: i64(2000)}); err == nil {
		t.Fatal("want error for min > max")
	}
}

// LIM-R04
func TestApplyRejectsOutOfHardwareRange(t *testing.T) {
	p := newSysfsProvider(fakeSysfs(t))
	if err := p.Apply(4, Request{Max: i64(9999)}); err == nil {
		t.Fatal("want error above hardware max")
	}
}

// LIM-R02
func TestApplyMinOnlyAboveCurrentMaxErrors(t *testing.T) {
	p := newSysfsProvider(fakeSysfs(t))
	err := p.Apply(4, Request{Min: i64(4300)})
	if err == nil || !strings.Contains(err.Error(), "-max") {
		t.Fatalf("want hint to set -max, got %v", err)
	}
}

// LIM-R03
func TestApplyMaxOnlyBelowCurrentMinErrors(t *testing.T) {
	p := newSysfsProvider(fakeSysfs(t))
	err := p.Apply(4, Request{Max: i64(300)})
	if err == nil || !strings.Contains(err.Error(), "-min") {
		t.Fatalf("want hint to set -min, got %v", err)
	}
}

// LIM-R01, LIM-R06
func TestApplyEPP(t *testing.T) {
	root := fakeSysfs(t)
	p := newSysfsProvider(root)
	if err := p.Apply(4, Request{EPP: s("power")}); err != nil {
		t.Fatal(err)
	}
	if got := read(t, root, "cpu4", "energy_performance_preference"); got != "power" {
		t.Fatalf("epp=%s", got)
	}
}

// POL-R09
func TestApplyUnknownCPU(t *testing.T) {
	p := newSysfsProvider(fakeSysfs(t))
	if err := p.Apply(9, Request{Governor: s("performance")}); err == nil {
		t.Fatal("want error for cpu9")
	}
}

// POL-R07
func TestNoPolicies(t *testing.T) {
	p := newSysfsProvider(t.TempDir())
	if _, err := p.Policies(); err == nil {
		t.Fatal("want error on empty sysfs")
	}
}

// T17: backend coverage of units/fallbacks.

func TestPolicyUnitConversionTruncates(t *testing.T) { // POL-R03
	root := fakeSysfs(t)
	dir := filepath.Join(root, "cpu4", "cpufreq")
	if err := os.WriteFile(filepath.Join(dir, "scaling_min_freq"), []byte("400999"), 0o644); err != nil {
		t.Fatal(err)
	}
	p := newSysfsProvider(root)
	pols, err := p.Policies()
	if err != nil {
		t.Fatal(err)
	}
	var pol Policy
	for _, x := range pols {
		if x.CPU == 4 {
			pol = x
		}
	}
	if pol.Min != 400 { // 400999 kHz -> 400 MHz truncated, not rounded
		t.Errorf("truncation: want 400, got %d", pol.Min)
	}
	if pol.Unit != UnitMHz {
		t.Errorf("unit: %q", pol.Unit)
	}
}

func TestPolicyMissingFieldsSurfaceNegative(t *testing.T) { // POL-R04
	root := t.TempDir()
	dir := filepath.Join(root, "cpu0", "cpufreq")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	pols, err := newSysfsProvider(root).Policies()
	if err != nil {
		t.Fatal(err)
	}
	pol := pols[0]
	for name, v := range map[string]int64{"Min": pol.Min, "Max": pol.Max, "Cur": pol.Cur, "HwMin": pol.HardwareMin, "HwMax": pol.HardwareMax} {
		if v != -1 {
			t.Errorf("%s: want -1 for missing file, got %d", name, v)
		}
	}
	if pol.Driver != "" || pol.Governor != "" || pol.EPP != "" || pol.Governors != nil || pol.EPPs != nil {
		t.Errorf("missing strings/fields should be empty: %+v", pol)
	}
	if pol.Writable {
		t.Error("Writable should be false without scaling_min_freq")
	}
}

func TestCurFallsBackToCpuinfo(t *testing.T) { // POL-R05
	root := fakeSysfs(t)
	dir := filepath.Join(root, "cpu4", "cpufreq")
	if err := os.Remove(filepath.Join(dir, "scaling_cur_freq")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "cpuinfo_cur_freq"), []byte("1800000"), 0o644); err != nil {
		t.Fatal(err)
	}
	pols, err := newSysfsProvider(root).Policies()
	if err != nil {
		t.Fatal(err)
	}
	if pols[1].Cur != 1800 {
		t.Errorf("cur fallback: want 1800, got %d", pols[1].Cur)
	}
}

func TestWritableReflectsAccess(t *testing.T) { // POL-R06
	root := fakeSysfs(t)
	pols, err := newSysfsProvider(root).Policies()
	if err != nil {
		t.Fatal(err)
	}
	for _, pol := range pols {
		if !pol.Writable {
			t.Errorf("cpu%d should be writable in tmpfs", pol.CPU)
		}
	}
	if err := os.Chmod(filepath.Join(root, "cpu4", "cpufreq", "scaling_min_freq"), 0o444); err != nil {
		t.Fatal(err)
	}
	if os.Geteuid() == 0 {
		t.Skip("root ignores W_OK")
	}
	pols, _ = newSysfsProvider(root).Policies()
	if pols[1].Writable {
		t.Error("cpu4 should report Writable=false on 0444 file")
	}
}

func TestReadIntListCpulist(t *testing.T) { // POL-R02
	f := filepath.Join(t.TempDir(), "list")
	if err := os.WriteFile(f, []byte("0-3,8, x, 10-11\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := readIntList(f)
	if err != nil {
		t.Fatal(err)
	}
	want := []int{0, 1, 2, 3, 8, 10, 11}
	if len(got) != len(want) {
		t.Fatalf("got %v want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v want %v", got, want)
		}
	}
	if _, err := readIntList(filepath.Join(t.TempDir(), "gone")); err == nil {
		t.Error("missing file should error")
	}
}

func TestApplyEmptyRequestIsNoop(t *testing.T) { // LIM-R08
	root := fakeSysfs(t)
	p := newSysfsProvider(root)
	if err := p.Apply(-1, Request{}); err != nil {
		t.Fatalf("empty apply: %v", err)
	}
	if got := read(t, root, "cpu0", "scaling_min_freq"); got != "400000" {
		t.Errorf("min changed on no-op: %s", got)
	}
	if got := read(t, root, "cpu0", "scaling_governor"); got != "powersave" {
		t.Errorf("governor changed on no-op: %s", got)
	}
}

func TestApplyJoinsDomainErrors(t *testing.T) { // POL-R10
	root := fakeSysfs(t)
	if err := os.Chmod(filepath.Join(root, "cpu4", "cpufreq", "scaling_min_freq"), 0o444); err != nil {
		t.Fatal(err)
	}
	if os.Geteuid() == 0 {
		t.Skip("root ignores permission bits")
	}
	p := newSysfsProvider(root)
	min := int64(500)
	err := p.Apply(-1, Request{Min: &min})
	if err == nil || !strings.Contains(err.Error(), "cpu4") {
		t.Fatalf("want joined cpu4 error, got %v", err)
	}
	if got := read(t, root, "cpu0", "scaling_min_freq"); got != "500000" {
		t.Error("cpu0 should still have been written despite cpu4 failing")
	}
}
