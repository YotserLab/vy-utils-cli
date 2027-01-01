//go:build gui

// gui_test.go — headless GUI tests via the fyne test driver (GUI-R01..R06).
package main

import (
	"strings"
	"testing"

	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
)

func TestWatcherAvailableProbe(t *testing.T) { // GUI-R05
	_ = watcherAvailable() // must not panic, watcher presence is session-dependent
}

func TestGUIRefreshPopulatesTable(t *testing.T) { // GUI-R01
	stats := fakeStats()
	stubCollect(t, stats, nil)
	_ = test.NewApp()
	u := newGUI(test.NewApp(), test.NewWindow(nil), opts{sortKey: "port"})
	u.refresh()
	rows, _ := u.table.Length()
	if rows != len(u.socks)+1 { // +1 sticky header
		t.Fatalf("rows = %d, want %d", rows, len(u.socks)+1)
	}
	if len(u.socks) != len(stats)-1 { // PRT-R09 drops the ghost row
		t.Fatalf("socks = %d, want %d", len(u.socks), len(stats)-1)
	}
	if u.status.Text == "" {
		t.Error("status bar empty after refresh")
	}
}

func TestGUIFilterBarApplies(t *testing.T) { // GUI-R02
	stubCollect(t, fakeStats(), nil)
	_ = test.NewApp()
	u := newGUI(test.NewApp(), test.NewWindow(nil), opts{sortKey: "port"})
	u.procE.SetText("nonexistent-proc-xyz")
	u.refresh()
	if len(u.socks) != 0 {
		t.Fatalf("proc filter did not empty the list: %d rows", len(u.socks))
	}
	u.procE.SetText("")
	u.listenC.SetChecked(true)
	u.refresh()
	for _, s := range u.socks {
		if s.State != "LISTEN" {
			t.Fatalf("non-LISTEN row survived listen filter: %+v", s)
		}
	}
}

func TestGUIKillButtonGating(t *testing.T) { // GUI-R04
	stats := fakeStats()
	stubCollect(t, stats, nil)
	_ = test.NewApp()
	u := newGUI(test.NewApp(), test.NewWindow(nil), opts{sortKey: "port"})
	u.refresh()
	u.sel = -1
	u.syncKillBtn()
	if !u.killBtn.Disabled() {
		t.Error("Kill enabled with no selection")
	}
	// pick a row with PID > 0
	u.sel = -1
	for i, s := range u.socks {
		if s.PID > 0 {
			u.sel = i
			break
		}
	}
	u.syncKillBtn()
	if u.sel >= 0 && u.killBtn.Disabled() {
		t.Error("Kill disabled for a row with PID")
	}
}

func TestGUITreeToggle(t *testing.T) { // GUI-R03
	stubCollect(t, fakeStats(), nil)
	_ = test.NewApp()
	u := newGUI(test.NewApp(), test.NewWindow(nil), opts{sortKey: "port"})
	u.refresh()
	u.view.SetSelected("Tree")
	if !strings.Contains(u.treeGrid.Text(), "socket(s)") {
		t.Error("tree view did not render the forest")
	}
	u.view.SetSelected("Table")
}

func TestGUIHeaderRow(t *testing.T) { // GUI-R01
	stubCollect(t, fakeStats(), nil)
	_ = test.NewApp()
	u := newGUI(test.NewApp(), test.NewWindow(nil), opts{sortKey: "port"})
	u.refresh()
	c := canvas.NewText("", themeFg())
	u.setCell(widget.TableCellID{Row: 0, Col: 0}, c)
	if c.Text != guiHeaders[0] {
		t.Fatalf("header cell = %q, want %q", c.Text, guiHeaders[0])
	}
}

func TestGUIUnavailableError(t *testing.T) { // GUI-R06
	var b strings.Builder
	reportGUIError("boom", &b)
	if !strings.Contains(b.String(), "GUI unavailable") {
		t.Fatalf("message = %q", b.String())
	}
}

func TestTrayIconIsPNG(t *testing.T) { // GUI-R07
	r := trayIcon()
	c := r.Content()
	if len(c) < 8 || c[0] != 0x89 || string(c[1:4]) != "PNG" {
		t.Fatal("tray icon is not a PNG")
	}
}
