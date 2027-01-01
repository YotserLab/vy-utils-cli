package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const mountstatsFixture = `device rootfs mounted on / with fstype ext4
device 10.0.0.5:/export/data mounted on /mnt/data with fstype nfs4 statvers=1.1
	opts:	rw,soft,timeo=150,vers=4.2
	age:	120
	caps:	caps=0x3ff7f,wtmult=512,dtsize=32768,bsize=0,namlen=255
	nfsver:		4
	sec:		flavor=1,pseudoflavor=65539
	xprt:	tcp 890 1 1 0 10 100 100 8 0 0 0 0
	events:	1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16 17 18 19 20 21 22 23 24 25 42 27
	per-op statistics
		NULL: 0 0 0 0 0 0 0 0 0 0
		READ: 1000 1000 5 0 0 0 5000 0 0 0 0
		WRITE: 0 0 0 0 0 0 0 0 0 0 0
		GETATTR: 10 10 0 10 10 40 40 1 41 0 0
device badhost:/other mounted on /mnt/other with fstype nfs statvers=1.1
	opts:	ro,hard
	xprt:	tcp 890
`

func writeFixture(t *testing.T, data string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "mountstats")
	if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestParseMountstats(t *testing.T) { // MS-R01..MS-R08
	ms := parseMountstats(writeFixture(t, mountstatsFixture))
	if len(ms) != 2 { // MS-R01: only nfs entries
		t.Fatalf("want 2 mounts, got %d", len(ms))
	}
	m := ms[0]
	if m.mnt != "/mnt/data" || m.server != "10.0.0.5" || m.export != "/export/data" { // MS-R02, MS-R03
		t.Fatalf("bad mount fields: %+v", m)
	}
	if !strings.Contains(m.opts, "soft") { // MS-R04
		t.Fatalf("opts not captured: %q", m.opts)
	}
	if m.xprt["proto"] != "tcp" || m.xprt["sends"] != "100" || m.xprt["recvs"] != "100" || m.xprt["badxids"] != "8" { // MS-R05
		t.Fatalf("xprt misparsed: %v", m.xprt)
	}
	if m.events["inoderevalidates"] != 42 { // MS-R06
		t.Fatalf("inoderevalidates: want 42, got %d", m.events["inoderevalidates"])
	}
	read := m.perOp["READ"] // MS-R07
	if len(read) != 3 || read[0] != 1000 || read[1] != 5 || read[2] != 5000 {
		t.Fatalf("perOp READ: want [1000 5 5000], got %v", read)
	}
	if _, ok := m.perOp["NULL"]; !ok {
		t.Fatal("NULL op should be captured even with zero ops")
	}
	short := ms[1]
	if short.server != "badhost" || short.export != "/other" { // MS-R02, MS-R03 without mountaddr
		t.Fatalf("server fallback failed: %+v", short)
	}
	if len(short.xprt) != 0 { // MS-R05: too-short xprt ignored
		t.Fatalf("short xprt should be ignored, got %v", short.xprt)
	}
}

func TestParseMountstatsEmpty(t *testing.T) { // MS-R01, MS-R08
	if ms := parseMountstats(writeFixture(t, "device rootfs mounted on / with fstype ext4\n")); len(ms) != 0 {
		t.Fatalf("want 0 mounts, got %d", len(ms))
	}
	if ms := parseMountstats("/nonexistent/path"); ms != nil { // MS-R08
		t.Fatalf("unreadable file must yield nil, got %v", ms)
	}
}

func TestSparkAndBar(t *testing.T) { // CLI-R09 helpers
	if got := spark([]float64{0, 5, 10}); len([]rune(got)) != 3 {
		t.Fatalf("spark length: %q", got)
	}
	if got := spark(nil); got != "" {
		t.Fatalf("empty spark: %q", got)
	}
	if b := bar(400, 200); len([]rune(b)) != 20 { // clamps at scale
		t.Fatalf("bar clamp: %d cells", len([]rune(b)))
	}
	if b := bar(-5, 200); b != "" {
		t.Fatalf("negative bar: %q", b)
	}
	if firstLine("a\nb") != "a" || firstLine("solo") != "solo" {
		t.Fatal("firstLine")
	}
}

func TestProbeMissingDir(t *testing.T) { // CLI-R04
	var buf bytes.Buffer
	probe(&buf, filepath.Join(t.TempDir(), "gone"), "", 0)
	if !strings.Contains(buf.String(), "stat failed") {
		t.Errorf("want stat failure line, got %q", buf.String())
	}
	var ok bytes.Buffer
	probe(&ok, t.TempDir(), "", 0)
	if !strings.Contains(ok.String(), "probe: stat avg=") {
		t.Errorf("want probe line, got %q", ok.String())
	}
}

func TestReportOutput(t *testing.T) { // CLI-R02, CLI-R03
	m := &mount{
		dev: "10.0.0.5:/export/data", mnt: "/mnt/data",
		server: "10.0.0.5", export: "/export/data",
		opts:   "rw,soft,timeo=150",
		xprt:   map[string]string{"proto": "tcp", "sends": "100", "recvs": "99", "badxids": "0", "maxslots": "16"},
		events: map[string]int64{"inoderevalidates": 42},
		perOp:  map[string][]float64{"READ": {1000, 5, 5000}, "WRITE": {0, 0, 0}},
	}
	var buf bytes.Buffer
	report(&buf, m)
	out := buf.String()
	for _, want := range []string{"=== /mnt/data", "server: 10.0.0.5:/export/data", "WARN: soft", "xprt: proto=tcp", "revalidations: 42", "READ", "probe:"} {
		if !strings.Contains(out, want) {
			t.Errorf("report missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "WRITE") { // ops=0 rows are skipped
		t.Error("zero-op rows should not print")
	}
}

func TestRunExitCodes(t *testing.T) { // CLI-R01, CLI-R08
	var out, errOut bytes.Buffer
	if code := run([]string{"-bogus"}, "/nonexistent", &out, &errOut); code != 2 {
		t.Errorf("flag misuse: want 2, got %d", code)
	}
	out.Reset()
	if code := run(nil, writeFixture(t, "device rootfs mounted on / with fstype ext4\n"), &out, &errOut); code != 1 {
		t.Errorf("no mounts: want 1, got %d", code)
	}
	if !strings.Contains(out.String(), "no NFS mounts") {
		t.Errorf("want no-mounts message, got %q", out.String())
	}
	out.Reset()
	if code := run(nil, writeFixture(t, mountstatsFixture), &out, &errOut); code != 0 {
		t.Fatalf("happy path: want 0, got %d: %s", code, errOut.String())
	}
	if !strings.Contains(out.String(), "=== /mnt/data") {
		t.Errorf("want mount report, got %q", out.String())
	}
}

func TestServerReportFailsSoft(t *testing.T) { // CLI-R05, CLI-R06
	var buf bytes.Buffer
	serverReport(&buf, &mount{server: "127.0.0.1"}, "nobody@127.0.0.1")
	if !strings.Contains(buf.String(), "server:") {
		t.Errorf("want failure line or server output, got %q", buf.String())
	}
}

func TestVersionFlag(t *testing.T) { // CLI-R11
	var w, errW bytes.Buffer
	if code := run([]string{"-version"}, writeFixture(t, mountstatsFixture), &w, &errW); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	out := w.String()
	if !strings.HasPrefix(out, "vynfs ") || !strings.Contains(out, version) {
		t.Fatalf("version output = %q", out)
	}
}
