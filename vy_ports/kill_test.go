package main

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/shirou/gopsutil/v4/net"
)

var errPerm = errors.New("operation not permitted")

// stubSignal swaps the signaller and records calls.
func stubSignal(t *testing.T, fail map[int32]error) *[]int32 {
	t.Helper()
	old := signaler
	var sent []int32
	signaler = func(pid int32, kill bool) error {
		sent = append(sent, pid)
		if err, ok := fail[pid]; ok {
			return err
		}
		return nil
	}
	t.Cleanup(func() { signaler = old })
	return &sent
}

func TestResolveTargetsDedupAndMulti(t *testing.T) { // PRT-R06
	stubCollect(t, fakeStats(), nil)
	pids, err := resolveTargets(8080)
	if err != nil || len(pids) != 1 || pids[0] != 111 {
		t.Fatalf("pids=%v err=%v (v4+v6 same pid must dedup)", pids, err)
	}
	// two different owners on the same port -> both targeted
	stats := fakeStats()
	stats[1].Pid = 999
	stats[1].Laddr = net.Addr{IP: "127.0.0.1", Port: 8080}
	stubCollect(t, stats, nil)
	pids, _ = resolveTargets(8080)
	if len(pids) != 2 {
		t.Fatalf("multi-owner pids=%v", pids)
	}
}

func TestKillPortNoListen(t *testing.T) { // CLI-R06
	stubCollect(t, fakeStats(), nil)
	var w bytes.Buffer
	code, _ := killPort(9999, true, false, nil, false, &w)
	if code != 1 || !strings.Contains(w.String(), "no process listening") {
		t.Fatalf("code=%d out=%q", code, w.String())
	}
}

func TestKillPortForce(t *testing.T) { // CLI-R04, CLI-R05(-y), PRT-R07
	stubCollect(t, fakeStats(), nil)
	sent := stubSignal(t, nil)
	var w bytes.Buffer
	code, results := killPort(8080, true, true, nil, false, &w)
	if code != 0 || len(*sent) != 1 || (*sent)[0] != 111 {
		t.Fatalf("code=%d sent=%v", code, *sent)
	}
	if !strings.Contains(results[0], "killed") {
		t.Fatalf("results=%v", results)
	}
}

func TestKillPortNonTTYAborts(t *testing.T) { // CLI-R05
	stubCollect(t, fakeStats(), nil)
	sent := stubSignal(t, nil)
	var w bytes.Buffer
	old := out2w
	out2w = &w
	defer func() { out2w = old }()
	code, results := killPort(8080, false, false, nil, false, &w)
	if len(*sent) != 0 { // nothing signalled without tty or -y
		t.Fatalf("signalled %v without confirm", *sent)
	}
	if code != 0 || !strings.Contains(results[0], "skipped") {
		t.Fatalf("code=%d results=%v", code, results)
	}
}

func TestKillPortTTYConfirm(t *testing.T) { // CLI-R05
	stubCollect(t, fakeStats(), nil)
	sent := stubSignal(t, nil)
	var w bytes.Buffer
	old := out2w
	out2w = &w
	defer func() { out2w = old }()
	in := strings.NewReader("y\n")
	code, _ := killPort(8080, false, false, in, true, &w)
	if code != 0 || len(*sent) != 1 {
		t.Fatalf("code=%d sent=%v", code, *sent)
	}
	if !strings.Contains(w.String(), "[y/N]") {
		t.Fatalf("prompt missing: %q", w.String())
	}
}

func TestKillAlreadyGone(t *testing.T) { // PRT-R08, CLI-R06
	stubCollect(t, fakeStats(), nil)
	stubSignal(t, map[int32]error{111: ErrGone})
	var w bytes.Buffer
	code, results := killPort(8080, true, false, nil, false, &w)
	if code != 0 || !strings.Contains(results[0], "already gone") {
		t.Fatalf("code=%d results=%v", code, results)
	}
}

func TestKillFailureExit1(t *testing.T) { // CLI-R06
	stubCollect(t, fakeStats(), nil)
	stubSignal(t, map[int32]error{111: errPerm})
	var w bytes.Buffer
	code, results := killPort(8080, true, false, nil, false, &w)
	if code != 1 || !strings.Contains(results[0], "failed") {
		t.Fatalf("code=%d results=%v", code, results)
	}
}

func TestRunKillInvalidPort(t *testing.T) { // CLI-R11
	var w, e bytes.Buffer
	if code := run([]string{"kill", "abc"}, nil, false, &w, &e); code != 2 {
		t.Fatalf("exit=%d", code)
	}
	if code := run([]string{"kill"}, nil, false, &w, &e); code != 2 {
		t.Fatalf("no-arg kill exit=%d", code)
	}
}
