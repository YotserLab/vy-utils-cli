package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestParsePorts(t *testing.T) { // CLI-R11
	ps, err := parsePorts("80, 443,8080")
	if err != nil || len(ps) != 3 || ps[2] != 8080 {
		t.Fatalf("ps=%v err=%v", ps, err)
	}
	for _, bad := range []string{"abc", "0", "65536", "-1", "80,x"} {
		if _, err := parsePorts(bad); err == nil {
			t.Fatalf("%q should fail", bad)
		}
	}
	if ps, err := parsePorts(""); ps != nil || err != nil {
		t.Fatal("empty should be nil,nil")
	}
}

func TestRunVersion(t *testing.T) { // CLI-R08
	var w, e bytes.Buffer
	if code := run([]string{"-version"}, nil, false, &w, &e); code != 0 {
		t.Fatalf("exit=%d", code)
	}
	if !strings.HasPrefix(w.String(), "vyport 0.") {
		t.Fatalf("out=%q", w.String())
	}
}

func TestRunTable(t *testing.T) { // CLI-R01, CLI-R02
	stubCollect(t, fakeStats(), nil)
	var w, e bytes.Buffer
	if code := run(nil, nil, false, &w, &e); code != 0 {
		t.Fatalf("exit=%d err=%q", code, e.String())
	}
	out := w.String()
	for _, col := range []string{"PROTO", "LOCAL", "REMOTE", "STATE", "PID", "USER", "PROCESS"} {
		if !strings.Contains(out, col) {
			t.Fatalf("missing column %s in\n%s", col, out)
		}
	}
	if !strings.Contains(out, "0.0.0.0:8080") || !strings.Contains(out, "nginx") {
		t.Fatalf("table rows missing:\n%s", out)
	}
	if strings.Contains(out, "0.0.0.0:0") { // unspecified remote must be '-'
		t.Fatalf("remote should be '-' not :0:\n%s", out)
	}
}

func TestRunNoMatch(t *testing.T) { // CLI-R09
	stubCollect(t, fakeStats(), nil)
	var w, e bytes.Buffer
	code := run([]string{"-port", "9"}, nil, false, &w, &e)
	if code != 1 || !strings.Contains(e.String(), "no matching sockets") {
		t.Fatalf("code=%d err=%q", code, e.String())
	}
}

func TestRunJSON(t *testing.T) { // CLI-R03
	stubCollect(t, fakeStats(), nil)
	var w, e bytes.Buffer
	if code := run([]string{"-json"}, nil, false, &w, &e); code != 0 {
		t.Fatalf("exit=%d", code)
	}
	if !strings.HasPrefix(strings.TrimSpace(w.String()), "[") ||
		!strings.Contains(w.String(), `"lport": 8080`) {
		t.Fatalf("json out=%q", w.String())
	}
}

func TestRunBadFlag(t *testing.T) { // CLI-R08
	var w, e bytes.Buffer
	if code := run([]string{"-bogus"}, nil, false, &w, &e); code != 2 {
		t.Fatalf("exit=%d", code)
	}
}

func TestRunBadPort(t *testing.T) { // CLI-R11
	var w, e bytes.Buffer
	if code := run([]string{"-port", "abc"}, nil, false, &w, &e); code != 2 {
		t.Fatalf("exit=%d", code)
	}
}

func TestRunTree(t *testing.T) { // CLI-R12, PRT-R10
	stubCollect(t, fakeStats(), nil)
	var w, e bytes.Buffer
	if code := run([]string{"-tree"}, nil, false, &w, &e); code != 0 {
		t.Fatalf("exit=%d err=%q", code, e.String())
	}
	out := w.String()
	// 222 is child of 111: nginx root, curl nested under it
	if !strings.Contains(out, "111 nginx") || !strings.Contains(out, "222 curl") {
		t.Fatalf("tree missing nodes:\n%s", out)
	}
	// orphan socket (pid 0) under "-" root
	if !strings.Contains(out, "\n-\n") && !strings.Contains(out, "─\n-\n") {
		if !strings.Contains(out, "-\n") {
			t.Fatalf("orphan root missing:\n%s", out)
		}
	}
}

func TestRunExeFlag(t *testing.T) { // CLI-R13
	stubCollect(t, fakeStats(), nil)
	var w, e bytes.Buffer
	if code := run([]string{"-exe", "-port", "8080"}, nil, false, &w, &e); code != 0 {
		t.Fatalf("exit=%d", code)
	}
	if !strings.Contains(w.String(), "/usr/sbin/nginx") {
		t.Fatalf("exe path missing:\n%s", w.String())
	}
	// JSON also carries the path
	w.Reset()
	if code := run([]string{"-json", "-port", "8080"}, nil, false, &w, &e); code != 0 {
		t.Fatalf("exit=%d", code)
	}
	if !strings.Contains(w.String(), `"exe": "/usr/sbin/nginx"`) {
		t.Fatalf("json missing exe:\n%s", w.String())
	}
}
