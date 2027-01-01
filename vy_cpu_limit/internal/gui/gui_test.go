//go:build gui

package gui

import (
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"vycpulimit/internal/cpufreq"
)

// TestWatcherAvailableProbe exercises the D-Bus watcher probe (APP-R11).
// Whether a watcher exists depends on the session, so the test only
// asserts the probe completes and returns a bool — never panics.
func TestWatcherAvailableProbe(t *testing.T) { // APP-R11
	_ = watcherAvailable()
}

// TestFreqLabel covers the card label formatting used by cur:/min/max rows.
func TestFreqLabel(t *testing.T) { // APP-R05
	if got := freqLabel(1400, "MHz"); got != "1400 MHz" {
		t.Errorf("freqLabel MHz: %q", got)
	}
	if got := freqLabel(50, "%"); got != "50 %" {
		t.Errorf("freqLabel pct: %q", got)
	}
}

// TestCPUCtlRequest covers per-card entry parsing (APP-R06).
func TestCPUCtlRequest(t *testing.T) { // APP-R06
	_ = test.NewApp()
	u := &ui{p: &fakeProvider{pols: []cpufreq.Policy{{CPU: 0, Related: []int{0}}}}}
	c := u.newCPUCtl(0)
	c.minE.SetText("400")
	c.maxE.SetText("3900")
	req, err := c.request()
	if err != nil || *req.Min != 400 || *req.Max != 3900 {
		t.Fatalf("request: %+v, %v", req, err)
	}
	c.maxE.SetText("abc")
	if _, err := c.request(); err == nil {
		t.Error("invalid entry should error")
	}
}

// TestCPUCtlCurLabel covers the live cur label (APP-R08).
func TestCPUCtlCurLabel(t *testing.T) { // APP-R08
	_ = test.NewApp()
	u := &ui{p: &fakeProvider{}}
	c := u.newCPUCtl(0)
	c.setCur(cpufreq.Policy{Cur: 1400, Unit: cpufreq.UnitMHz})
	if c.cur.Text != "cur: 1400 MHz" {
		t.Errorf("cur label: %q", c.cur.Text)
	}
}

// TestBuildDisablesRowsOnAllCPUs covers the All-CPUs toggle (APP-R05).
func TestBuildDisablesRowsOnAllCPUs(t *testing.T) { // APP-R05
	_ = test.NewApp()
	w := test.NewWindow(nil)
	pols := []cpufreq.Policy{
		{CPU: 0, Related: []int{0}, Min: 400, Max: 3900, HardwareMin: 400, HardwareMax: 3900, Unit: cpufreq.UnitMHz},
		{CPU: 1, Related: []int{1}, Min: 400, Max: 3900, HardwareMin: 400, HardwareMax: 3900, Unit: cpufreq.UnitMHz},
	}
	u := newUI(&fakeProvider{pols: pols}, test.NewApp(), w)
	u.version = "9.9.9"
	body := u.build()
	if body == nil || len(u.rows) != 2 {
		t.Fatalf("rows: %d", len(u.rows))
	}
	if u.allCtl == nil || u.allCPUs == nil {
		t.Fatal("All CPUs card missing")
	}
	// header must show app name + version (APP-R14)
	var found bool
	var walk func(o fyne.CanvasObject)
	walk = func(o fyne.CanvasObject) {
		if l, ok := o.(*widget.Label); ok && l.Text == "CPU frequency settings 9.9.9" && l.TextStyle.Bold {
			found = true
		}
		if c, ok := o.(*fyne.Container); ok {
			for _, ch := range c.Objects {
				walk(ch)
			}
		}
	}
	walk(body)
	if !found {
		t.Error("bold header with version not found")
	}
	// toggling All CPUs disables row widgets
	u.allCPUs.SetChecked(true)
	for _, r := range u.rows {
		for _, o := range r.objs {
			if !o.(fyne.Disableable).Disabled() {
				t.Error("row widget not disabled")
			}
		}
	}
	u.allCPUs.SetChecked(false)
	for _, r := range u.rows {
		for _, o := range r.objs {
			if o.(fyne.Disableable).Disabled() {
				t.Error("row widget still disabled")
			}
		}
	}
}

// TestApplySendsGovernorOnlyWhenDifferent covers APP-R07.
func TestApplySendsGovernorOnlyWhenDifferent(t *testing.T) { // APP-R07
	_ = test.NewApp()
	w := test.NewWindow(nil)
	pol := cpufreq.Policy{
		CPU: 0, Related: []int{0}, Min: 400, Max: 3900, Cur: 1400,
		HardwareMin: 400, HardwareMax: 3900, Governor: "powersave",
		Governors: []string{"performance", "powersave"},
		EPP:       "balance_performance", EPPs: []string{"power", "balance_performance"},
		Unit: cpufreq.UnitMHz, Writable: true,
	}
	fp := &fakeProvider{pols: []cpufreq.Policy{pol}}
	u := newUI(fp, test.NewApp(), w)
	u.version = "t"
	u.build()
	u.govSel.SetSelected("performance")
	u.eppSel.SetSelected("balance_performance") // same as current -> not sent
	u.apply()
	if len(fp.applied) != 1 {
		t.Fatalf("applies: %+v", fp.applied)
	}
	got := fp.applied[0]
	if got.Governor == nil || *got.Governor != "performance" {
		t.Errorf("governor should be sent: %+v", got)
	}
	if got.EPP != nil {
		t.Errorf("epp equal to current must not be sent: %+v", got)
	}
}
