//go:build gui

package gui

import (
	"bufio"
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/lang"
	"fyne.io/fyne/v2/widget"

	"github.com/godbus/dbus/v5"

	"vycpulimit/internal/cpufreq"
)

// Run launches the settings window (a clone of the KDE "CPU frequency
// settings" panel) plus a system-tray icon with quick actions.
func Run(p cpufreq.Provider, _ int, version string) (err error) {
	// GLFW panics (panicError) when no display is reachable; surface a
	// friendly error instead of crashing the CLI. APP-R12
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("GUI unavailable: %v (an X11 display is required; check DISPLAY or run inside a desktop session)", r)
		}
	}()
	if _, err := p.Policies(); err != nil {
		return err
	}
	a := app.NewWithID("yotserlab.vycpulimit")
	// fyne's pt-BR bundle is incomplete; fill the keys we use so it
	// stops logging "Translation failure" for every widget.
	_ = lang.AddTranslationsForLocale([]byte(`{
		"(Select one)": "(Selecione)",
		"Apply": "Aplicar",
		"OK": "OK",
		"Cancel": "Cancelar"
	}`), "pt-BR")
	w := a.NewWindow("CPU frequency settings — vycpulimit " + version) // APP-R14
	u := newUI(p, a, w)
	u.version = version
	w.SetContent(u.build())
	w.Resize(fyne.NewSize(640, 620))
	u.installTray()
	w.SetCloseIntercept(func() { // APP-R11
		if u.trayOK {
			w.Hide() // close → tray
		} else {
			u.a.Quit() // no tray: hidden window would strand the process
		}
	})
	w.ShowAndRun()
	return nil
}

type ui struct {
	p       cpufreq.Provider
	a       fyne.App
	w       fyne.Window
	version string
	pols    []cpufreq.Policy // last snapshot, indexed by domain
	helper  *helperProc      // lazy pkexec-elevated apply channel

	allCPUs *widget.Check
	allCtl  *cpuCtl // the "All CPUs" row (cpu = -1)
	rows    []*cpuCtl
	govSel  *widget.Select
	eppSel  *widget.Select
	status  *widget.Label
	loading bool
	trayOK  bool // a real StatusNotifierWatcher answered the probe
}

// cpuCtl is one labelled min/max slider+entry pair. cpu = -1 means the
// request applies to every domain.
type cpuCtl struct {
	cpu  int
	minS *widget.Slider
	maxS *widget.Slider
	minE *widget.Entry
	maxE *widget.Entry
	cur  *widget.Label      // live current frequency, refreshed on a ticker
	objs []fyne.Disableable // controls toggled by the All CPUs checkbox
}

func newUI(p cpufreq.Provider, a fyne.App, w fyne.Window) *ui {
	u := &ui{p: p, a: a, w: w}
	u.pols = u.policies()
	return u
}

func (u *ui) policies() []cpufreq.Policy {
	pols, err := u.p.Policies()
	if err != nil {
		return nil
	}
	return pols
}

// newCPUCtl builds the slider/entry pair for one row (no layout).
func (u *ui) newCPUCtl(cpu int) *cpuCtl {
	c := &cpuCtl{cpu: cpu}
	c.minS = widget.NewSlider(0, 100)
	c.maxS = widget.NewSlider(0, 100)
	c.minS.Step = 1
	c.maxS.Step = 1
	c.minE = newNumEntry()
	c.maxE = newNumEntry()
	c.cur = widget.NewLabelWithStyle("", fyne.TextAlignLeading, fyne.TextStyle{Italic: true})
	u.syncPair(c.minS, c.maxS, c.minE, true)
	u.syncPair(c.maxS, c.minS, c.maxE, false)
	return c
}

// line returns one labelled control line: [name][slider][entry][−][+]
// and collects every interactive widget into c.objs for bulk disable.
func (c *cpuCtl) line(name string, s *widget.Slider, e *widget.Entry) *fyne.Container {
	minus := widget.NewButton("−", func() { s.SetValue(s.Value - 1) })
	plus := widget.NewButton("+", func() { s.SetValue(s.Value + 1) })
	num := container.NewGridWrap(fyne.NewSize(80, e.MinSize().Height), e)
	c.objs = append(c.objs, s, e, minus, plus)
	return container.NewBorder(nil, nil,
		widget.NewLabel(name),
		container.NewHBox(num, minus, plus), s)
}

// card packs the row's min/max lines into a fieldset-like card.
// extra is an optional leading widget (e.g. the All CPUs checkbox).
func (c *cpuCtl) card(title string, extra fyne.CanvasObject) *widget.Card {
	items := []fyne.CanvasObject{}
	if extra != nil {
		items = append(items, extra)
	}
	items = append(items, c.line("Min", c.minS, c.minE), c.line("Max", c.maxS, c.maxE), c.cur)
	return widget.NewCard(title, "", container.NewVBox(items...))
}

// fill loads a policy into the row's controls.
func (c *cpuCtl) fill(pol cpufreq.Policy) {
	lo, hi := float64(0), float64(100)
	if pol.HardwareMin >= 0 {
		lo = float64(pol.HardwareMin)
	}
	if pol.HardwareMax > 0 {
		hi = float64(pol.HardwareMax)
	}
	c.minS.Min, c.minS.Max = lo, hi
	c.maxS.Min, c.maxS.Max = lo, hi
	c.minS.SetValue(float64(pol.Min))
	c.maxS.SetValue(float64(pol.Max))
	c.minE.SetText(strconv.FormatInt(pol.Min, 10))
	c.maxE.SetText(strconv.FormatInt(pol.Max, 10))
	c.setCur(pol)
}

// setCur updates only the read-only current-frequency label — safe to
// call from the ticker without clobbering edits in progress. APP-R08
func (c *cpuCtl) setCur(pol cpufreq.Policy) {
	c.cur.SetText("cur: " + freqLabel(pol.Cur, pol.Unit))
}

// request parses the row's entries into a Request (min/max always set).
func (c *cpuCtl) request() (cpufreq.Request, error) {
	min, err1 := strconv.ParseInt(strings.TrimSpace(c.minE.Text), 10, 64)
	max, err2 := strconv.ParseInt(strings.TrimSpace(c.maxE.Text), 10, 64)
	if err1 != nil || err2 != nil {
		return cpufreq.Request{}, fmt.Errorf("%s: invalid frequency values", c.minE.Text+"/"+c.maxE.Text)
	}
	return cpufreq.Request{Min: &min, Max: &max}, nil
}

func (u *ui) syncPair(sl, other *widget.Slider, e *widget.Entry, isMin bool) {
	sl.OnChanged = func(v float64) {
		if u.loading {
			return
		}
		e.SetText(strconv.Itoa(int(v)))
		if isMin && sl.Value > other.Value || !isMin && sl.Value < other.Value {
			other.SetValue(v)
		}
	}
	e.OnChanged = func(txt string) {
		if u.loading {
			return
		}
		if v, err := strconv.ParseFloat(strings.TrimSpace(txt), 64); err == nil {
			u.loading = true
			sl.SetValue(v)
			u.loading = false
		}
	}
}

// loadPolicies refreshes every row from the provider snapshot.
func (u *ui) loadPolicies() {
	pols := u.policies()
	if len(pols) == 0 {
		return
	}
	u.pols = pols
	u.loading = true
	for i, r := range u.rows {
		if i < len(pols) {
			r.fill(pols[i])
		}
	}
	u.allCtl.fill(pols[0])
	u.govSel.Options = pols[0].Governors
	u.govSel.SetSelected(pols[0].Governor)
	if len(pols[0].EPPs) > 0 {
		u.eppSel.Options = pols[0].EPPs
		u.eppSel.SetSelected(pols[0].EPP)
	}
	u.loading = false
	u.refreshStatus()
}

func (u *ui) refreshStatus() {
	if len(u.pols) == 0 {
		return
	}
	p := u.pols[0]
	u.status.SetText(fmt.Sprintf("current: %s | driver: %s", freqLabel(p.Cur, p.Unit), p.Driver))
}

func (u *ui) apply() { // APP-R06, APP-R07
	gov := u.govSel.Selected
	epp := u.eppSel.Selected
	extra := func(pol cpufreq.Policy, req *cpufreq.Request) {
		if gov != "" && gov != pol.Governor {
			req.Governor = &gov
		}
		if epp != "" && epp != pol.EPP {
			req.EPP = &epp
		}
	}

	if u.allCPUs.Checked {
		req, err := u.allCtl.request()
		if err != nil {
			dialog.ShowError(err, u.w)
			return
		}
		extra(u.pols[0], &req)
		if err := u.applyReq(-1, req); err != nil {
			dialog.ShowError(err, u.w)
			return
		}
	} else {
		for i, r := range u.rows {
			req, err := r.request()
			if err != nil {
				dialog.ShowError(fmt.Errorf("cpu%d: %v", r.cpu, err), u.w)
				return
			}
			if i < len(u.pols) {
				extra(u.pols[i], &req)
			}
			if err := u.applyReq(r.cpu, req); err != nil {
				dialog.ShowError(err, u.w)
				return
			}
		}
	}
	u.loadPolicies()
	dialog.ShowInformation("Applied", "CPU frequency policy updated.", u.w)
}

// applyReq applies via the provider, falling back to a persistent
// pkexec-elevated helper when sysfs is not writable by this user — one
// polkit prompt covers the whole GUI session. APP-R09
func (u *ui) applyReq(cpu int, req cpufreq.Request) error {
	err := u.p.Apply(cpu, req)
	if err == nil || len(u.pols) > 0 && u.pols[0].Writable {
		return err
	}
	h, herr := u.ensureHelper()
	if herr != nil {
		return fmt.Errorf("%v (elevação falhou: %v)", err, herr)
	}
	return h.call(cpu, req)
}

// helperProc is a long-lived `pkexec vycpulimit helper` child answering
// one-line SET requests on stdin with OK/ERR lines on stdout.
type helperProc struct {
	cmd *exec.Cmd
	in  *bufio.Writer
	out *bufio.Reader
}

func (u *ui) ensureHelper() (*helperProc, error) {
	if u.helper != nil && u.helper.alive() {
		return u.helper, nil
	}
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	if _, err := exec.LookPath("pkexec"); err != nil {
		return nil, fmt.Errorf("pkexec não encontrado")
	}
	cmd := exec.Command("pkexec", exe, "helper")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	h := &helperProc{cmd: cmd, in: bufio.NewWriter(stdin), out: bufio.NewReader(stdout)}
	banner, err := h.out.ReadString('\n')
	if err != nil || strings.TrimSpace(banner) != "READY" {
		cmd.Process.Kill()
		return nil, fmt.Errorf("helper não iniciou (%v)", err)
	}
	u.helper = h
	return h, nil
}

func (h *helperProc) alive() bool {
	return h.cmd.ProcessState == nil || !h.cmd.ProcessState.Exited()
}

// call sends one SET line and waits for OK/ERR.
func (h *helperProc) call(cpu int, req cpufreq.Request) error {
	var b strings.Builder
	fmt.Fprintf(&b, "SET cpu=%d", cpu)
	if req.Min != nil {
		fmt.Fprintf(&b, " min=%d", *req.Min)
	}
	if req.Max != nil {
		fmt.Fprintf(&b, " max=%d", *req.Max)
	}
	if req.Governor != nil {
		fmt.Fprintf(&b, " governor=%s", *req.Governor)
	}
	if req.EPP != nil {
		fmt.Fprintf(&b, " epp=%s", *req.EPP)
	}
	b.WriteByte('\n')
	if _, err := h.in.WriteString(b.String()); err != nil {
		return err
	}
	if err := h.in.Flush(); err != nil {
		return err
	}
	resp, err := h.out.ReadString('\n')
	if err != nil {
		return fmt.Errorf("helper morreu: %w", err)
	}
	resp = strings.TrimSpace(resp)
	if resp == "OK" {
		return nil
	}
	return fmt.Errorf("%s", strings.TrimPrefix(resp, "ERR "))
}

func (u *ui) build() fyne.CanvasObject {
	pol := cpufreq.Policy{Unit: cpufreq.UnitMHz}
	if len(u.pols) > 0 {
		pol = u.pols[0]
	}

	// CPU frame: first line is the "All CPUs" checkbox with its own
	// min/max controls; below it one row per policy domain, disabled
	// while the checkbox is on. APP-R05
	u.allCtl = u.newCPUCtl(-1)
	u.allCPUs = widget.NewCheck("All CPUs", func(on bool) {
		for _, r := range u.rows {
			for _, o := range r.objs {
				if on {
					o.Disable()
				} else {
					o.Enable()
				}
			}
		}
	})

	cpuRows := container.NewVBox()
	for _, p := range u.policies() {
		label := fmt.Sprintf("cpu%d", p.CPU)
		if len(p.Related) > 1 {
			label = fmt.Sprintf("cpu%d-%d", p.Related[0], p.Related[len(p.Related)-1])
		}
		r := u.newCPUCtl(p.CPU)
		u.rows = append(u.rows, r)
		cpuRows.Add(r.card(label, nil))
		for _, o := range r.objs {
			o.Disable()
		}
	}
	u.allCPUs.SetChecked(true)

	cpuFrame := container.NewVBox(u.allCtl.card("", u.allCPUs), cpuRows)

	u.govSel = widget.NewSelect(pol.Governors, nil)
	u.eppSel = widget.NewSelect(pol.EPPs, nil)
	u.status = widget.NewLabel("")

	selBox := func(s *widget.Select) *fyne.Container {
		return container.NewGridWrap(fyne.NewSize(210, s.MinSize().Height), s)
	}
	form := widget.NewForm(
		&widget.FormItem{Text: "CPU:", Widget: cpuFrame},
		&widget.FormItem{Text: "Governor:", Widget: selBox(u.govSel)},
	)
	if len(pol.EPPs) > 0 {
		form.Append("EPP:", selBox(u.eppSel))
	}

	apply := widget.NewButton("Apply", u.apply)
	apply.Importance = widget.HighImportance
	header := container.NewBorder(nil, nil, nil, apply,
		container.NewVBox(
			widget.NewLabelWithStyle("CPU frequency settings "+u.version, fyne.TextAlignCenter, fyne.TextStyle{Bold: true}),
			widget.NewLabelWithStyle("Adjust the runtime CPU policies", fyne.TextAlignCenter, fyne.TextStyle{}),
		),
	)
	body := container.NewVBox(
		widget.NewLabelWithStyle("Set CPU Frequency limits", fyne.TextAlignCenter, fyne.TextStyle{Bold: true}),
		form,
	)
	u.loadPolicies()
	return container.NewBorder(
		container.NewPadded(header),
		container.NewVBox(widget.NewSeparator(), container.NewPadded(u.status)),
		nil, nil,
		container.NewVScroll(container.NewPadded(body)))
}

func newNumEntry() *widget.Entry {
	e := widget.NewEntry()
	e.SetPlaceHolder("0")
	return e
}

func freqLabel(v int64, unit string) string {
	if v < 0 {
		return "-"
	}
	return fmt.Sprintf("%d %s", v, unit)
}

func (u *ui) installTray() {
	desk, ok := u.a.(desktop.App)
	if !ok {
		return
	}
	u.trayOK = watcherAvailable()
	if !u.trayOK {
		return // skip SNI registration entirely when nothing can host it
	}
	desk.SetSystemTrayIcon(trayIcon())
	items := []*fyne.MenuItem{
		fyne.NewMenuItem("Settings…", func() { u.w.Show(); u.w.RequestFocus() }),
		fyne.NewMenuItemSeparator(),
	}
	var govs []string
	if len(u.pols) > 0 {
		govs = u.pols[0].Governors
	}
	for _, g := range govs {
		g := g
		items = append(items, fyne.NewMenuItem("Governor: "+g, func() {
			_ = u.applyReq(-1, cpufreq.Request{Governor: &g})
		}))
	}
	items = append(items,
		fyne.NewMenuItemSeparator(),
		fyne.NewMenuItem("Refresh", func() { u.loadPolicies() }),
		fyne.NewMenuItem("Quit", func() { u.a.Quit() }),
	)
	desk.SetSystemTrayMenu(fyne.NewMenu("vycpulimit", items...)) // APP-R13

	go func() { // refresh current-freq labels (never touches the sliders) APP-R08
		for range time.Tick(3 * time.Second) {
			fyne.Do(func() {
				u.pols = u.policies()
				for _, pol := range u.pols {
					for _, r := range u.rows {
						if r.cpu == pol.CPU {
							r.setCur(pol)
						}
					}
				}
				if len(u.pols) > 0 {
					u.allCtl.setCur(u.pols[0])
				}
				u.refreshStatus()
			})
		}
	}()
}

// watcherAvailable probes the session bus for a StatusNotifierWatcher
// that really implements the spec (property IsStatusNotifierHostRegistered).
// Needed because some sessions (e.g. MATE's update-notifier) own a
// watcher-looking bus name without exporting the interface. APP-R11
func watcherAvailable() bool {
	conn, err := dbus.SessionBus()
	if err != nil {
		return false
	}
	names := []string{"org.kde.StatusNotifierWatcher", "org.x.StatusNotifierWatcher"}
	paths := []string{"/StatusNotifierWatcher", "/org/x/StatusNotifierWatcher"}
	for _, name := range names {
		for _, p := range paths {
			obj := conn.Object(name, dbus.ObjectPath(p))
			for _, iface := range names {
				call := obj.Call("org.freedesktop.DBus.Properties.Get", 0,
					iface, "IsStatusNotifierHostRegistered")
				if call.Err == nil {
					return true
				}
			}
		}
	}
	return false
}

// trayIcon renders a small "frequency bars" PNG, no asset file needed.
func trayIcon() fyne.Resource {
	const size = 64
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	bg := color.RGBA{0x1a, 0x1a, 0x2e, 0xff}
	draw.Draw(img, img.Bounds(), &image.Uniform{bg}, image.Point{}, draw.Src)
	teal := color.RGBA{0x2a, 0xa1, 0xa0, 0xff}
	for i, h := range []int{16, 28, 40} {
		x0, w := 10+i*16, 10
		draw.Draw(img, image.Rect(x0, size-12-h, x0+w, size-12),
			&image.Uniform{teal}, image.Point{}, draw.Src)
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return fyne.NewStaticResource("tray.png", buf.Bytes())
}
