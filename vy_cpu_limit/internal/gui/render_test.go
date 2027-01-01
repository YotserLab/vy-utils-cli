//go:build gui

package gui

import (
	"image/png"
	"os"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"

	"vycpulimit/internal/cpufreq"
)

type fakeProvider struct {
	pols    []cpufreq.Policy
	applied []cpufreq.Request
}

func (f *fakeProvider) Policies() ([]cpufreq.Policy, error) {
	return f.pols, nil
}
func (f *fakeProvider) Apply(_ int, req cpufreq.Request) error {
	f.applied = append(f.applied, req)
	return nil
}

func TestRender(t *testing.T) {
	var pols []cpufreq.Policy
	for i := 0; i < 8; i++ {
		pols = append(pols, cpufreq.Policy{
			CPU:         i,
			Related:     []int{i},
			Driver:      "intel_pstate",
			Governor:    "powersave",
			Governors:   []string{"performance", "powersave"},
			Min:         400,
			Max:         3900,
			Cur:         1400,
			HardwareMin: 400,
			HardwareMax: 3900,
			EPP:         "balance_performance",
			EPPs:        []string{"default", "performance", "balance_performance", "balance_power", "power"},
			Unit:        cpufreq.UnitMHz,
			Writable:    true,
		})
	}
	a := test.NewApp()
	w := test.NewWindow(nil)
	u := newUI(&fakeProvider{pols: pols}, a, w)
	w.SetContent(u.build())
	w.Resize(fyne.NewSize(640, 620))
	img := w.Canvas().Capture()
	if img.Bounds().Dx() != 640 || img.Bounds().Dy() != 620 {
		t.Fatalf("unexpected canvas size %v", img.Bounds())
	}
	f, err := os.Create("/tmp/vycpulimit-gui.png")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}
