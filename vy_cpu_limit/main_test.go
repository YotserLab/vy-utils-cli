package main

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"vycpulimit/internal/cpufreq"
)

// fakeProvider implements cpufreq.Provider in memory.
type fakeProvider struct {
	pols     []cpufreq.Policy
	polErr   error
	applyErr error
	applied  []applyCall
}

type applyCall struct {
	cpu int
	req cpufreq.Request
}

func (f *fakeProvider) Policies() ([]cpufreq.Policy, error) { return f.pols, f.polErr }
func (f *fakeProvider) Apply(cpu int, req cpufreq.Request) error {
	f.applied = append(f.applied, applyCall{cpu, req})
	return f.applyErr
}

func fakePols() []cpufreq.Policy {
	return []cpufreq.Policy{
		{CPU: 0, Related: []int{0, 1, 2, 3}, Driver: "intel_pstate", Governor: "powersave",
			Governors: []string{"performance", "powersave"}, Min: 400, Max: 4200, Cur: 2100,
			HardwareMin: 400, HardwareMax: 4200, EPP: "balance_performance",
			EPPs: []string{"performance", "balance_performance"}, Unit: cpufreq.UnitMHz, Writable: true},
		{CPU: 4, Related: []int{4}, Driver: "intel_pstate", Governor: "powersave",
			Min: 400, Max: 4500, Cur: 2200, Unit: cpufreq.UnitMHz, Writable: true},
	}
}

func TestRunNoArgs(t *testing.T) { // APP-R01
	var out, errOut bytes.Buffer
	if code := run(nil, nil, &out, &errOut); code != 0 {
		t.Fatalf("exit %d", code)
	}
	for _, want := range []string{"vycpulimit " + version, "Usage:", "status", "set"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in:\n%s", want, out.String())
		}
	}
	for _, args := range [][]string{{"-h"}, {"help"}, {"-version"}, {"version"}} {
		out.Reset()
		if code := run(args, nil, &out, &errOut); code != 0 {
			t.Errorf("%v: exit %d", args, code)
		}
		if !strings.Contains(out.String(), "vycpulimit "+version) {
			t.Errorf("%v: header missing", args)
		}
	}
}

func TestRunUnknownCommand(t *testing.T) { // APP-R04
	var out, errOut bytes.Buffer
	if code := run([]string{"bogus"}, nil, &out, &errOut); code != 1 {
		t.Fatalf("want 1, got %d", code)
	}
	if !strings.Contains(errOut.String(), "vycpulimit: unknown command") {
		t.Errorf("stderr: %q", errOut.String())
	}
}

func TestParseCPU(t *testing.T) { // APP-R02
	for _, tc := range []struct {
		in   string
		want int
		err  bool
	}{
		{"all", -1, false}, {"", -1, false}, {"0", 0, false}, {"7", 7, false},
		{"-1", 0, true}, {"x", 0, true}, {"1.5", 0, true},
	} {
		got, err := parseCPU(tc.in)
		if tc.err != (err != nil) || (!tc.err && got != tc.want) {
			t.Errorf("parseCPU(%q) = %d, %v (want %d, err=%v)", tc.in, got, err, tc.want, tc.err)
		}
	}
}

func TestVerbosityFlagStacks(t *testing.T) { // APP-R02
	var v int
	for _, inc := range []int{1, 2, 3} {
		if err := (verbosityFlag{&v, inc}).Set(""); err != nil {
			t.Fatal(err)
		}
	}
	if v != 6 {
		t.Errorf("-v -vv -vvv should stack to 6, got %d", v)
	}
}

func TestCmdStatusTable(t *testing.T) { // APP-R04
	var buf bytes.Buffer
	if err := cmdStatus(&fakeProvider{pols: fakePols()}, nil, &buf); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, want := range []string{"GOVERNOR", "cpu0-3", "cpu4", "powersave", "400 MHz", "2100 MHz", "balance_performance", "intel_pstate"} {
		if !strings.Contains(out, want) {
			t.Errorf("status missing %q:\n%s", want, out)
		}
	}
}

func TestCmdStatusJSON(t *testing.T) { // APP-R04
	var buf bytes.Buffer
	err := cmdStatus(&fakeProvider{pols: fakePols()}, []string{"-json"}, &buf)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), `"cpu":0`) || !strings.Contains(buf.String(), `"cpu":4`) {
		t.Errorf("json out: %s", buf.String())
	}
	buf.Reset()
	if err := cmdStatus(&fakeProvider{pols: fakePols()}, []string{"-json", "-cpu", "4"}, &buf); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(buf.String(), `"cpu":0`) {
		t.Errorf("-cpu 4 filter leaked cpu0: %s", buf.String())
	}
}

func TestCmdStatusProviderError(t *testing.T) { // APP-R04
	var buf bytes.Buffer
	err := cmdStatus(&fakeProvider{polErr: errors.New("no sysfs")}, nil, &buf)
	if err == nil || !strings.Contains(err.Error(), "no sysfs") {
		t.Errorf("want provider error, got %v", err)
	}
}

func TestCmdSetNothing(t *testing.T) { // APP-R03
	var buf bytes.Buffer
	err := cmdSet(&fakeProvider{pols: fakePols()}, nil, &buf)
	if err == nil || !strings.Contains(err.Error(), "nothing to set") {
		t.Errorf("want nothing-to-set error, got %v", err)
	}
}

func TestCmdSetApplies(t *testing.T) { // APP-R03
	p := &fakeProvider{pols: fakePols()}
	var buf bytes.Buffer
	if err := cmdSet(p, []string{"-cpu", "0", "-min", "400", "-max", "3900", "-governor", "performance", "-epp", "power"}, &buf); err != nil {
		t.Fatal(err)
	}
	if len(p.applied) != 1 || p.applied[0].cpu != 0 {
		t.Fatalf("apply calls: %+v", p.applied)
	}
	r := p.applied[0].req
	if *r.Min != 400 || *r.Max != 3900 || *r.Governor != "performance" || *r.EPP != "power" {
		t.Errorf("req: %+v", r)
	}
	if !strings.Contains(buf.String(), "applied to cpu0") {
		t.Errorf("out: %q", buf.String())
	}
}

func TestCmdSetAll(t *testing.T) { // APP-R03
	p := &fakeProvider{pols: fakePols()}
	var buf bytes.Buffer
	if err := cmdSet(p, []string{"-min", "500"}, &buf); err != nil {
		t.Fatal(err)
	}
	if len(p.applied) != 1 || p.applied[0].cpu != -1 || *p.applied[0].req.Min != 500 {
		t.Fatalf("apply calls: %+v", p.applied)
	}
	if !strings.Contains(buf.String(), "applied to all CPUs") {
		t.Errorf("out: %q", buf.String())
	}
}

func TestCmdGovernors(t *testing.T) { // APP-R04
	var buf bytes.Buffer
	if err := cmdGovernors(&fakeProvider{pols: fakePols()}, nil, &buf); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if !strings.Contains(out, "cpu0 governor: powersave") || !strings.Contains(out, "available: performance powersave") {
		t.Errorf("governors out:\n%s", out)
	}
	if !strings.Contains(out, "epp:") {
		t.Errorf("epp line missing:\n%s", out)
	}
}

func TestHelperApplyProtocol(t *testing.T) { // APP-R10
	p := &fakeProvider{}
	if got := helperApply(p, "SET cpu=-1 min=400 max=3900 governor=powersave epp=power"); got != "OK" {
		t.Fatalf("want OK, got %q", got)
	}
	if len(p.applied) != 1 || *p.applied[0].req.Min != 400 || *p.applied[0].req.Max != 3900 {
		t.Fatalf("applied: %+v", p.applied)
	}
	for _, tc := range []struct {
		line, want string
	}{
		{"", "ERR unknown request"},
		{"GET", "ERR unknown request"},
		{"SET cpu=abc", "ERR bad cpu: abc"},
		{"SET min=xyz", "ERR bad min: xyz"},
		{"SET bogus=1", "ERR unknown field: bogus"},
	} {
		if got := helperApply(p, tc.line); !strings.HasPrefix(got, tc.want) {
			t.Errorf("%q -> %q (want prefix %q)", tc.line, got, tc.want)
		}
	}
	p.applyErr = errors.New("sysfs read-only")
	if got := helperApply(p, "SET min=400"); !strings.HasPrefix(got, "ERR sysfs read-only") {
		t.Errorf("apply error -> %q", got)
	}
}

func TestCmdHelperSession(t *testing.T) { // APP-R10
	p := &fakeProvider{}
	in := strings.NewReader("SET cpu=-1 min=400\nSET bogus=1\n")
	var out bytes.Buffer
	if err := cmdHelper(p, in, &out); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if lines[0] != "READY" || lines[1] != "OK" || !strings.HasPrefix(lines[2], "ERR") {
		t.Errorf("helper session:\n%s", out.String())
	}
	// malformed field without '=' is skipped, valid fields still apply
	p.applied = nil
	if got := helperApply(p, "SET noise max=2000"); got != "OK" || len(p.applied) != 1 || *p.applied[0].req.Max != 2000 {
		t.Errorf("skip-noise: %q %+v", got, p.applied)
	}
}

func TestFilterAndFormatters(t *testing.T) { // APP-R02, APP-R04
	pols := fakePols()
	if got := filter(pols, -1); len(got) != 2 {
		t.Errorf("all: %d", len(got))
	}
	if got := filter(pols, 2); len(got) != 1 || got[0].CPU != 0 { // cpu2 lives in the 0-3 domain
		t.Errorf("cpu2: %+v", got)
	}
	if got := filter(pols, 9); got != nil {
		t.Errorf("cpu9: %+v", got)
	}
	if freq(400, cpufreq.UnitMHz) != "400 MHz" || freq(50, cpufreq.UnitPercent) != "50%" || freq(-1, cpufreq.UnitMHz) != "-" {
		t.Error("freq formatting")
	}
	if dash("") != "-" || dash("x") != "x" {
		t.Error("dash")
	}
	if !strings.Contains(policiesJSON(pols), `"cpu":0`) {
		t.Error("policiesJSON")
	}
}
