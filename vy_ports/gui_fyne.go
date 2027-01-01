//go:build gui

// gui_fyne.go — optional Fyne GUI: socket table or hierarchical tree,
// live refresh, kill with confirmation, and a system-tray icon so the
// window can hide instead of quitting (GUI-R01..R07).
package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"
	"github.com/godbus/dbus/v5"
)

// guiHeaders are the fixed table columns, same as the CLI (GUI-R01).
var guiHeaders = []string{"PROTO", "LOCAL", "REMOTE", "STATE", "PID", "USER", "PROCESS"}

// guiUI wires the widgets and the refreshed socket inventory (GUI-R01).
type guiUI struct {
	a      fyne.App
	w      fyne.Window
	o      opts
	socks  []socket
	sel    int // selected row, -1 = none
	trayOK bool

	table    *widget.Table
	treeTxt  *canvas.Text
	view     *widget.RadioGroup
	killBtn  *widget.Button
	sig9     *widget.Check
	portE    *widget.Entry
	procE    *widget.Entry
	protoSel *widget.Select
	listenC  *widget.Check
	sortSel  *widget.Select
	status   *widget.Label
	content  *fyne.Container
}

func newGUI(a fyne.App, w fyne.Window, o opts) *guiUI {
	u := &guiUI{a: a, w: w, o: o, sel: -1}
	u.table = widget.NewTable(
		func() (int, int) { return len(u.socks) + 1, len(guiHeaders) },
		func() fyne.CanvasObject {
			c := canvas.NewText(" ", themeFg())
			c.TextSize = 12
			return c
		},
		func(id widget.TableCellID, c fyne.CanvasObject) {
			u.setCell(id, c.(*canvas.Text))
		},
	)
	u.table.StickyRowCount = 1                         // row 0 = header (GUI-R01)
	u.table.OnSelected = func(id widget.TableCellID) { // GUI-R04
		u.sel = id.Row - 1
		u.syncKillBtn()
	}
	u.table.OnUnselected = func(widget.TableCellID) { u.sel = -1; u.syncKillBtn() }
	for i, wpx := range []float32{80, 290, 290, 120, 90, 90, 320} {
		u.table.SetColumnWidth(i, wpx)
	}

	u.treeTxt = canvas.NewText("", themeFg())
	u.treeTxt.TextStyle = fyne.TextStyle{Monospace: true}
	u.treeTxt.TextSize = 12

	u.view = widget.NewRadioGroup([]string{"Table", "Tree"},
		func(string) { u.refreshView() }) // GUI-R03
	u.view.Horizontal = true
	u.view.SetSelected("Table")

	u.killBtn = widget.NewButton("Kill", u.killSelected)
	u.killBtn.Disable()
	u.sig9 = widget.NewCheck("SIGKILL", nil)

	u.portE = widget.NewEntry()
	u.portE.SetPlaceHolder("port(s)")
	u.procE = widget.NewEntry()
	u.procE.SetPlaceHolder("process")
	u.protoSel = widget.NewSelect(
		[]string{"all", "tcp", "udp", "tcp4", "tcp6", "udp4", "udp6"},
		func(string) { u.refresh() })
	u.listenC = widget.NewCheck("LISTEN only", func(bool) { u.refresh() })
	u.sortSel = widget.NewSelect(
		[]string{"port", "pid", "proto", "proc", "state"},
		func(s string) { u.o.sortKey = s; u.refresh() })
	u.status = widget.NewLabel("")

	// seed the bar from the parsed CLI flags (GUI-R02)
	u.portE.SetText(joinPorts(o.f.ports))
	u.procE.SetText(o.f.proc)
	u.protoSel.SetSelected(def(o.f.proto, "all"))
	u.listenC.SetChecked(o.f.listen)
	u.sortSel.SetSelected(def(o.sortKey, "port"))
	apply := func(string) { u.refresh() }
	u.portE.OnChanged = apply
	u.procE.OnChanged = apply
	return u
}

// build lays out a filter row, an actions row, the content (table or
// tree) and the status bar (GUI-R01..R03).
func (u *guiUI) build() fyne.CanvasObject {
	h := u.portE.MinSize().Height + 4
	fixed := func(c fyne.CanvasObject, w float32) fyne.CanvasObject {
		return container.NewGridWrap(fyne.NewSize(w, h), c)
	}
	filters := container.NewHBox(
		fixed(u.portE, 110), fixed(u.procE, 150), fixed(u.protoSel, 90),
		u.listenC, widget.NewLabel("sort:"), fixed(u.sortSel, 110),
	)
	actions := container.NewHBox(
		u.view, layout.NewSpacer(), u.sig9, u.killBtn,
	)
	bar := container.NewVBox(filters, widget.NewSeparator(), actions)
	u.content = container.NewMax(u.table)
	bottom := container.NewHBox(u.status, layout.NewSpacer())
	return container.NewBorder(container.NewPadded(bar),
		container.NewPadded(bottom), nil, nil, u.content)
}

// currentFilters reads the filter bar into the shared filters struct (GUI-R02).
func (u *guiUI) currentFilters() filters {
	f := u.o.f
	f.proc = u.procE.Text
	f.proto = u.protoSel.Selected
	f.listen = u.listenC.Checked
	ports, err := parsePorts(u.portE.Text)
	if err != nil {
		u.status.SetText(err.Error())
		ports = nil
	}
	f.ports = ports
	return f
}

// refresh re-collects and re-renders the active view (GUI-R01, GUI-R02).
func (u *guiUI) refresh() {
	socks, err := collect()
	if err != nil {
		u.status.SetText("collect: " + err.Error())
		return
	}
	f := u.currentFilters()
	socks = applyFilters(socks, f)
	sortSocks(socks, u.o.sortKey)
	u.socks = socks
	u.sel = -1
	u.syncKillBtn()
	u.table.Refresh()
	u.treeTxt.Text = treeString(socks, u.o.exe)
	u.treeTxt.Refresh()
	u.status.SetText(fmt.Sprintf("%d socket(s)", len(socks)))
}

// refreshView swaps table <-> tree without losing the inventory (GUI-R03).
func (u *guiUI) refreshView() {
	if u.content == nil {
		return // still inside newGUI; build() sets the initial view
	}
	if u.view.Selected == "Tree" {
		u.content.Objects = []fyne.CanvasObject{container.NewScroll(u.treeTxt)}
	} else {
		u.content.Objects = []fyne.CanvasObject{u.table}
	}
	u.content.Refresh()
}

// setCell fills one table cell; row 0 is the sticky header (GUI-R01).
func (u *guiUI) setCell(id widget.TableCellID, c *canvas.Text) {
	c.TextSize = 12
	if id.Row == 0 {
		c.Text = guiHeaders[id.Col]
		c.TextStyle = fyne.TextStyle{Bold: true}
		c.Refresh()
		return
	}
	c.TextStyle = fyne.TextStyle{}
	s := u.socks[id.Row-1]
	var v string
	switch id.Col {
	case 0:
		v = s.Proto
	case 1:
		v = addr(s.LAddr, s.LPort)
	case 2:
		v = addr(s.RAddr, s.RPort)
	case 3:
		v = s.State
	case 4:
		v = "-"
		if s.PID > 0 {
			v = fmt.Sprintf("%d", s.PID)
		}
	case 5:
		v = s.User
	case 6:
		v = procCol(s, u.o.exe)
	}
	c.Text = v
	c.Refresh()
}

// syncKillBtn enables Kill only for rows with a resolvable PID (GUI-R04).
func (u *guiUI) syncKillBtn() {
	ok := u.sel >= 0 && u.sel < len(u.socks) && u.socks[u.sel].PID > 0
	if ok {
		u.killBtn.Enable()
	} else {
		u.killBtn.Disable()
	}
}

// killSelected confirms in a dialog, then reuses the CLI kill path so
// resolution happens on a fresh collect (GUI-R04, PRT-R06/R08).
func (u *guiUI) killSelected() {
	if u.sel < 0 || u.sel >= len(u.socks) {
		return
	}
	s := u.socks[u.sel]
	sig := "SIGTERM"
	if u.sig9.Checked {
		sig = "SIGKILL"
	}
	msg := fmt.Sprintf("Send %s to PID %d (%s) bound to %s:%d?",
		sig, s.PID, s.Proc, s.LAddr, s.LPort)
	dialog.ShowConfirm("Kill process", msg, func(ok bool) {
		if !ok {
			return
		}
		var buf strings.Builder
		killPort(uint16(s.LPort), true, u.sig9.Checked,
			strings.NewReader(""), false, &buf)
		u.refresh()
		out := strings.TrimSpace(buf.String())
		if out == "" {
			out = "done"
		}
		dialog.ShowInformation("Kill result", out, u.w)
	}, u.w)
}

// tick drives the refresh interval (GUI-R01).
func (u *guiUI) tick() {
	for range time.Tick(u.o.inter) {
		fyne.Do(u.refresh)
	}
}

// installTray registers the tray icon only when a real
// StatusNotifierWatcher answers the probe (GUI-R05, GUI-R07).
func (u *guiUI) installTray() {
	desk, ok := u.a.(desktop.App)
	if !ok {
		return
	}
	u.trayOK = watcherAvailable()
	if !u.trayOK {
		return
	}
	desk.SetSystemTrayIcon(trayIcon())
	desk.SetSystemTrayMenu(fyne.NewMenu("vyport",
		fyne.NewMenuItem("Show", func() { u.w.Show(); u.w.RequestFocus() }),
		fyne.NewMenuItemSeparator(),
		fyne.NewMenuItem("Refresh", func() { fyne.Do(u.refresh) }),
		fyne.NewMenuItem("Quit", func() { u.a.Quit() }),
	))
}

// watcherAvailable probes the session bus for a StatusNotifierWatcher
// that really implements the spec — some sessions (e.g. MATE) own a
// watcher-looking name without exporting the interface (GUI-R05).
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

// trayIcon renders a small "port grid" PNG in-process (GUI-R07).
func trayIcon() fyne.Resource {
	const size = 64
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	bg := color.RGBA{0x1a, 0x1a, 0x2e, 0xff}
	draw.Draw(img, img.Bounds(), &image.Uniform{bg}, image.Point{}, draw.Src)
	teal := color.RGBA{0x2a, 0xa1, 0xa0, 0xff}
	for r := 0; r < 3; r++ {
		for c := 0; c < 3; c++ {
			x0, y0 := 10+c*16, 10+r*16
			draw.Draw(img, image.Rect(x0, y0, x0+10, y0+10),
				&image.Uniform{teal}, image.Point{}, draw.Src)
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return fyne.NewStaticResource("tray.png", buf.Bytes())
}

// guiRun opens the window; a GLFW/display failure becomes a friendly
// error with exit 1 instead of a raw panic (GUI-R01, GUI-R06).
func guiRun(o opts, errW io.Writer) (code int) {
	defer func() {
		if r := recover(); r != nil {
			reportGUIError(r, errW)
			code = 1
		}
	}()
	a := app.NewWithID("yotserlab.vyport")
	w := a.NewWindow("vyport " + version)
	u := newGUI(a, w, o)
	w.SetContent(u.build())
	w.Resize(fyne.NewSize(1240, 680))
	u.installTray()
	w.SetCloseIntercept(func() { // GUI-R05
		if u.trayOK {
			w.Hide()
		} else {
			u.a.Quit()
		}
	})
	u.refresh()
	go u.tick()
	w.ShowAndRun()
	return 0
}

// reportGUIError turns a GLFW/display panic into a friendly message (GUI-R06).
func reportGUIError(r any, errW io.Writer) {
	fmt.Fprintf(errW, "vyport: GUI unavailable: %v "+
		"(an X11 display is required; check DISPLAY)\n", r)
}

func def(v, d string) string {
	if v == "" {
		return d
	}
	return v
}

func joinPorts(ps []uint16) string {
	var b []string
	for _, p := range ps {
		b = append(b, fmt.Sprintf("%d", p))
	}
	return strings.Join(b, ",")
}

func themeFg() color.Color { return color.RGBA{0xdd, 0xdd, 0xdd, 0xff} }
