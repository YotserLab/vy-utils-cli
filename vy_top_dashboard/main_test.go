package main

import (
	"bytes"
	"flag"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
)

func TestFmtBytes(t *testing.T) { // TUI-R01 support
	cases := []struct {
		in   uint64
		want string
	}{
		{512, "0.5K"},
		{2048, "2.0K"},
		{3 << 20, "3.0M"},
		{1536 << 20, "1.5G"},
		{2 << 40, "2.0T"},
	}
	for _, c := range cases {
		if got := fmtBytes(c.in); got != c.want {
			t.Errorf("fmtBytes(%d) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestFmtBps(t *testing.T) { // COL-R03 display
	cases := []struct {
		in   float64
		want string
	}{
		{500, "500B/s"},
		{2048, "2.0K/s"},
		{3 << 20, "3.0M/s"},
		{2 << 30, "2.0G/s"},
	}
	for _, c := range cases {
		if got := fmtBps(c.in); got != c.want {
			t.Errorf("fmtBps(%v) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestTruncateRunes(t *testing.T) { // COL-R07
	if got := truncateRunes("hello", 3); got != "hel" {
		t.Errorf("got %q", got)
	}
	if got := truncateRunes("ab", 10); got != "ab" {
		t.Errorf("got %q", got)
	}
	if got := truncateRunes("abc", 4); got != "abc" {
		t.Errorf("got %q", got)
	}
	if got := truncateRunes("x", 0); got != "" {
		t.Errorf("got %q", got)
	}
}

func TestSanitize(t *testing.T) { // COL-R07
	in := "a\nb\tc\x1bd"
	if got := sanitize(in); got != "a b c d" {
		t.Errorf("sanitize = %q", got)
	}
}

func TestTokenizeCmd(t *testing.T) { // TUI-R10
	toks := tokenizeCmd(`/usr/bin/foo -x --opt=1 'a b' ./rel arg`)
	var kinds []string
	var texts []string
	for _, tk := range toks {
		kinds = append(kinds, tk.kind)
		texts = append(texts, tk.text)
	}
	wantKinds := []string{"exe", "sp", "flag", "sp", "flag", "val", "sp", "str", "sp", "path", "sp", "arg"}
	if !reflect.DeepEqual(kinds, wantKinds) {
		t.Errorf("kinds = %v, want %v", kinds, wantKinds)
	}
	joined := ""
	for _, tk := range toks {
		joined += tk.text
	}
	if joined != `/usr/bin/foo -x --opt=1 'a b' ./rel arg` {
		t.Errorf("rejoined = %q", joined)
	}
}

func TestSortProcs(t *testing.T) { // COL-R11
	procs := []procInfo{
		{pid: 3, cpu: 10, mem: 50},
		{pid: 1, cpu: 90, mem: 10},
		{pid: 2, cpu: 50, mem: 90},
	}
	sortProcs(procs, "cpu", true)
	if procs[0].pid != 1 || procs[2].pid != 3 {
		t.Errorf("cpu desc order = %v", procs)
	}
	sortProcs(procs, "mem", false)
	if procs[0].pid != 1 || procs[2].pid != 2 {
		t.Errorf("mem asc order = %v", procs)
	}
	sortProcs(procs, "pid", false)
	if procs[0].pid != 1 || procs[2].pid != 3 {
		t.Errorf("pid asc order = %v", procs)
	}
}

func TestFilteredProcs(t *testing.T) { // COL-R12
	procs := []procInfo{
		{pid: 10, cmd: "/usr/bin/nginx"},
		{pid: 20, cmd: "python worker.py"},
		{pid: 30, cmd: "bash"},
	}
	if n := len(filteredProcs(procs, "")); n != 3 {
		t.Errorf("empty search = %d", n)
	}
	if got := filteredProcs(procs, "NGINX"); len(got) != 1 || got[0].pid != 10 {
		t.Errorf("search NGINX = %v", got)
	}
	if got := filteredProcs(procs, "20"); len(got) != 1 || got[0].pid != 20 {
		t.Errorf("search pid 20 = %v", got)
	}
}

func TestFixScroll(t *testing.T) { // TUI-R06
	u := &uiState{selected: 50, offset: 40}
	u.fixScroll(20, 10)
	if u.selected != 19 || u.offset != 19 {
		t.Errorf("selected=%d offset=%d", u.selected, u.offset)
	}
	u = &uiState{selected: 0, offset: 5}
	u.fixScroll(20, 10)
	if u.offset != 0 {
		t.Errorf("offset=%d", u.offset)
	}
	u = &uiState{}
	u.fixScroll(0, 10)
	if u.selected != 0 || u.offset != 0 {
		t.Errorf("empty: selected=%d offset=%d", u.selected, u.offset)
	}
}

// TestCollectSmoke exercises a real collection cycle (linux CI/dev host).
func TestCollectSmoke(t *testing.T) { // COL-R01, COL-R08
	c := newCollector()
	st := c.collect()
	if st == nil || len(st.procs) == 0 {
		t.Skip("no process table available in this environment")
	}
	st2 := c.collect()
	if st2.collected <= 0 {
		t.Error("collect duration not recorded")
	}
	_ = st2
}

// --- T08: TUI paths via tcell simulation screen ---

func simScreen(t *testing.T, w, h int) tcell.SimulationScreen {
	t.Helper()
	s := tcell.NewSimulationScreen("UTF-8")
	if err := s.Init(); err != nil {
		t.Fatal(err)
	}
	s.SetSize(w, h)
	t.Cleanup(s.Fini)
	return s
}

func TestDrawTooSmall(t *testing.T) { // TUI-R02
	s := simScreen(t, 40, 8)
	draw(s, &snapshot{}, &uiState{}, 0)
	s.Show()
	cells, w, _ := s.GetContents()
	var first string
	for _, c := range cells[:w] {
		first += string(c.Runes)
	}
	if !strings.Contains(first, "too small") {
		t.Errorf("want too-small notice, got %q", first)
	}
}

func TestDrawFullFrame(t *testing.T) { // TUI-R01, TUI-R03, TUI-R09
	s := simScreen(t, 100, 30)
	st := &snapshot{
		host: "h1", uptime: time.Hour * 26, ntasks: 3,
		cpus: []float64{10, 60, 90, 5, 20}, memPct: 55, memUsed: 1 << 30,
		swapPct: 10, disks: []diskInfo{{dev: "sda1", pct: 70}},
		rxBps: 2048, txBps: 512,
		procs: []procInfo{{pid: 1, user: "root", cpu: 99, cmd: "init -a"},
			{pid: 2, user: "can", cmd: "vim x.go"}},
	}
	ui := &uiState{sortKey: "cpu", reverse: true}
	draw(s, st, ui, 1)
	s.Show()
	cells, fw, _ := s.GetContents()
	var flat string
	for i, c := range cells {
		flat += string(c.Runes)
		if (i+1)%fw == 0 {
			flat += "\n"
		}
	}
	for _, want := range []string{"UPTIME", "LOAD", "CPU", "Mem", "Net", "PID", "collect"} {
		if !strings.Contains(flat, want) {
			t.Errorf("frame missing %q", want)
		}
	}
}

func TestHandleKeyQuitSortReverse(t *testing.T) { // TUI-R05
	ui := &uiState{sortKey: "cpu", reverse: true}
	st := &snapshot{procs: []procInfo{{pid: 1}}}
	key := func(r rune) *tcell.EventKey { return tcell.NewEventKey(tcell.KeyRune, r, tcell.ModNone) }
	if !handleKey(ui, key('q'), st) {
		t.Error("q should request quit")
	}
	handleKey(ui, key('s'), st)
	if ui.sortKey != "mem" {
		t.Errorf("s should cycle to mem, got %q", ui.sortKey)
	}
	handleKey(ui, key('s'), st)
	if ui.sortKey != "pid" {
		t.Errorf("s should cycle to pid, got %q", ui.sortKey)
	}
	handleKey(ui, key('r'), st)
	if ui.reverse {
		t.Error("r should toggle reverse off")
	}
	handleKey(ui, key('/'), st)
	if !ui.searching || ui.search != "" {
		t.Error("/ should enter empty search mode")
	}
	if handleKey(ui, tcell.NewEventKey(tcell.KeyCtrlC, 0, tcell.ModNone), st) != true {
		t.Error("Ctrl+C should quit")
	}
}

func TestHandleKeyNavAndEsc(t *testing.T) { // TUI-R06, TUI-R13
	ui := &uiState{}
	st := &snapshot{procs: make([]procInfo, 30)}
	down := tcell.NewEventKey(tcell.KeyDown, 0, tcell.ModNone)
	for i := 0; i < 3; i++ {
		handleKey(ui, down, st)
	}
	if ui.selected != 3 {
		t.Errorf("3xDown = %d", ui.selected)
	}
	handleKey(ui, tcell.NewEventKey(tcell.KeyEnd, 0, tcell.ModNone), st)
	if ui.selected != 29 {
		t.Errorf("End = %d", ui.selected)
	}
	handleKey(ui, tcell.NewEventKey(tcell.KeyHome, 0, tcell.ModNone), st)
	if ui.selected != 0 || ui.offset != 0 {
		t.Errorf("Home = sel %d off %d", ui.selected, ui.offset)
	}
	handleKey(ui, tcell.NewEventKey(tcell.KeyPgDn, 0, tcell.ModNone), st)
	if ui.selected != 10 {
		t.Errorf("PgDn = %d", ui.selected)
	}
	ui.search = "abc"
	handleKey(ui, tcell.NewEventKey(tcell.KeyEscape, 0, tcell.ModNone), st)
	if ui.search != "" {
		t.Error("Esc should clear the filter")
	}
}

func TestSearchKey(t *testing.T) { // TUI-R07
	ui := &uiState{searching: true}
	typeRune := func(r rune) { searchKey(ui, tcell.NewEventKey(tcell.KeyRune, r, tcell.ModNone)) }
	typeRune('g')
	typeRune('o')
	if ui.search != "go" {
		t.Fatalf("search = %q", ui.search)
	}
	searchKey(ui, tcell.NewEventKey(tcell.KeyBackspace2, 0, tcell.ModNone))
	if ui.search != "g" {
		t.Errorf("backspace = %q", ui.search)
	}
	searchKey(ui, tcell.NewEventKey(tcell.KeyEnter, 0, tcell.ModNone))
	if ui.searching {
		t.Error("Enter should leave search mode")
	}
	ui.searching = true
	searchKey(ui, tcell.NewEventKey(tcell.KeyEscape, 0, tcell.ModNone))
	if ui.search != "" || ui.searching {
		t.Error("Esc should clear and leave search")
	}
	ui.searching = true
	if !searchKey(ui, tcell.NewEventKey(tcell.KeyCtrlC, 0, tcell.ModNone)) {
		t.Error("Ctrl+C in search should quit")
	}
}

func TestKillSelectedBounds(t *testing.T) { // TUI-R08
	st := &snapshot{procs: []procInfo{{pid: 1}}}
	killSelected(st, -1)
	killSelected(st, 5) // out of range: no panic
}

// --- T09: collector state ---

func TestCollectProcsPrunesStalePIDs(t *testing.T) { // COL-R04
	c := newCollector()
	c.procs[424242424] = nil
	st := &snapshot{}
	c.collectProcs(st)
	if _, ok := c.procs[424242424]; ok {
		t.Error("stale pid should be pruned")
	}
	if len(st.procs) == 0 {
		t.Skip("no processes visible")
	}
	for pid, p := range c.procs {
		if p == nil {
			t.Errorf("cached process %d is nil", pid)
		}
	}
}

func TestProcCmdAndUser(t *testing.T) { // COL-R05, COL-R06, COL-R07
	c := newCollector()
	st := c.collect()
	if len(st.procs) == 0 {
		t.Skip("no processes")
	}
	for _, p := range st.procs {
		if p.user == "" {
			t.Error("user should never be empty (? fallback)")
		}
		if strings.ContainsRune(p.user, '/') || strings.ContainsRune(p.user, '\\') {
			t.Errorf("domain prefix not stripped: %q", p.user)
		}
		if p.cmd == "" {
			t.Error("cmd should never be empty")
		}
		for _, r := range p.cmd {
			if r < 0x20 || r == 0x7f {
				t.Errorf("unsanitized control char in cmd %q", p.cmd)
			}
		}
	}
}

func TestCollectDiskAndNTasks(t *testing.T) { // COL-R09, COL-R10
	c := newCollector()
	st := c.collect()
	if st.ntasks <= 0 {
		t.Error("ntasks should count live pids")
	}
	for _, d := range st.disks {
		if len([]rune(d.dev)) > 6 {
			t.Errorf("dev name not truncated: %q", d.dev)
		}
		if d.total == 0 {
			t.Errorf("disk %s total=0", d.dev)
		}
	}
}

func TestTopMemByCmdCap(t *testing.T) { // COL-R08
	procs := []procInfo{
		{cmd: "a", rss: 10}, {cmd: "a", rss: 5}, {cmd: "b", rss: 7},
		{cmd: "c", rss: 3}, {cmd: "d", rss: 2}, {cmd: "e", rss: 1}, {cmd: "f", rss: 1},
	}
	top := topMemByCmd(procs, 5)
	if len(top) != 5 {
		t.Fatalf("cap 5, got %d", len(top))
	}
	if top[0].name != "a" || top[0].rss != 15 {
		t.Errorf("aggregation wrong: %+v", top[0])
	}
	for i := 1; i < len(top); i++ {
		if top[i].rss > top[i-1].rss {
			t.Error("not sorted desc")
		}
	}
}

func TestTokenizeCmdKinds(t *testing.T) { // TUI-R04, TUI-R10
	toks := tokenizeCmd(`vim -u=NONE 'a b' /tmp/x`)
	kinds := map[string]bool{}
	for _, tk := range toks {
		kinds[tk.kind] = true
	}
	if toks[0].kind != "exe" {
		t.Errorf("first token should be exe, got %q (%q)", toks[0].kind, toks[0].text)
	}
	for _, want := range []string{"exe", "flag", "val", "str", "path"} {
		if !kinds[want] {
			t.Errorf("missing kind %q in %v", want, toks)
		}
	}
	if len(toks) > 40 {
		t.Error("token cap exceeded")
	}
}

func TestDrawCmdStyles(t *testing.T) { // TUI-R04
	s := simScreen(t, 60, 5)
	drawCmd(s, 0, 0, "vim -f x", 50, false)
	s.Show()
	cells, _, _ := s.GetContents()
	if cells[0].Style != stBarHigh { // exe = red accent
		t.Errorf("exe style: %v", cells[0].Style)
	}
	drawCmd(s, 0, 1, "vim -f x", 50, true)
	s.Show()
	cells, _, _ = s.GetContents()
	if cells[60].Style != stSelected { // selected row overrides
		t.Errorf("selected style: %v", cells[60].Style)
	}
}

func TestFlagDefaults(t *testing.T) { // TUI-R11
	for _, tc := range []struct{ name, def string }{
		{"i", "1s"}, {"sort", "cpu"}, {"v", "0"},
	} {
		f := flag.Lookup(tc.name)
		if f == nil || f.DefValue != tc.def {
			t.Errorf("flag -%s default: want %q, got %+v", tc.name, tc.def, f)
		}
	}
}

func TestUsageText(t *testing.T) { // TUI-R12
	var buf bytes.Buffer
	old := flag.CommandLine.Output()
	flag.CommandLine.SetOutput(&buf)
	defer flag.CommandLine.SetOutput(old)
	usage()
	out := buf.String()
	for _, want := range []string{"vytop", version, "q quit", "Flags:"} {
		if !strings.Contains(out, want) {
			t.Errorf("usage missing %q", want)
		}
	}
}

func TestVersionFlag(t *testing.T) { // TUI-R15
	var buf bytes.Buffer
	printVersion(&buf)
	if got := buf.String(); got != "vytop "+version+"\n" {
		t.Fatalf("version output = %q", got)
	}
}
