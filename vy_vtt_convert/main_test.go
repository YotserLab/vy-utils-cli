package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const fixtureVTT = `WEBVTT

00:00:01.000 --> 00:00:02.000
hello world

00:00:03.000 --> 00:00:04.000
bye
`

func writeFixture(t *testing.T, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// CLI-R01
func TestRunVersion(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"-version"}, nil, &out, &errOut); code != 0 {
		t.Fatalf("exit code %d, stderr: %s", code, errOut.String())
	}
	if !strings.Contains(out.String(), "vyvtt") || !strings.Contains(out.String(), version) {
		t.Errorf("version output = %q", out.String())
	}
}

// CLI-R03
func TestRunStdout(t *testing.T) {
	dir := t.TempDir()
	in := writeFixture(t, dir, "in.vtt", fixtureVTT)

	var out, errOut bytes.Buffer
	code := run([]string{"-to", "srt", "-stdout", in}, nil, &out, &errOut)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	if !strings.Contains(out.String(), "00:00:01,000 --> 00:00:02,000") {
		t.Errorf("stdout = %q", out.String())
	}
}

// CLI-R06
func TestRunWritesFilesPerFormat(t *testing.T) {
	dir := t.TempDir()
	in := writeFixture(t, dir, "in.vtt", fixtureVTT)

	var out, errOut bytes.Buffer
	if code := run([]string{"-to", "srt,txt", in}, nil, &out, &errOut); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	for _, f := range []string{"in.srt", "in.txt"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Errorf("missing %s: %v", f, err)
		}
	}
	txt, _ := os.ReadFile(filepath.Join(dir, "in.txt"))
	if strings.TrimSpace(string(txt)) != "hello world\nbye" {
		t.Errorf("txt = %q", txt)
	}
}

// CLI-R02
func TestRunInfersFormatFromOutExt(t *testing.T) {
	dir := t.TempDir()
	in := writeFixture(t, dir, "in.vtt", fixtureVTT)
	dst := filepath.Join(dir, "out.json")

	var out, errOut bytes.Buffer
	if code := run([]string{"-o", dst, in}, nil, &out, &errOut); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	data, err := os.ReadFile(dst)
	if err != nil {
		t.Fatalf("output file: %v", err)
	}
	if !strings.Contains(string(data), `"start_ms": 1000`) {
		t.Errorf("json out = %s", data)
	}
}

// CLI-R04, CLI-R06
func TestRunStdinToStdout(t *testing.T) {
	var out, errOut bytes.Buffer
	code := run([]string{"-to", "txt", "-stdout", "-"}, strings.NewReader(fixtureVTT), &out, &errOut)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	if strings.TrimSpace(out.String()) != "hello world\nbye" {
		t.Errorf("stdout = %q", out.String())
	}
}

// CLI-R05, CLI-R08
func TestRunMissingFile(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"-to", "srt", "/nonexistent.vtt"}, nil, &out, &errOut); code == 0 {
		t.Error("expected non-zero exit for missing file")
	}
}

// SUB-R01
func TestRunRejectsNonVTT(t *testing.T) {
	dir := t.TempDir()
	in := writeFixture(t, dir, "bad.vtt", "not a subtitle file\n")

	var out, errOut bytes.Buffer
	if code := run([]string{"-to", "srt", in}, nil, &out, &errOut); code == 0 {
		t.Error("expected non-zero exit for non-VTT input")
	}
}

// CLI-R04
func TestRunExpandsGlob(t *testing.T) {
	dir := t.TempDir()
	writeFixture(t, dir, "a.vtt", fixtureVTT)
	writeFixture(t, dir, "b.vtt", fixtureVTT)

	var out, errOut bytes.Buffer
	code := run([]string{"-to", "srt", filepath.Join(dir, "*.vtt")}, nil, &out, &errOut)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	for _, f := range []string{"a.srt", "b.srt"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Errorf("missing %s: %v", f, err)
		}
	}
}

// CLI-R04
func TestRunGlobNoMatch(t *testing.T) {
	dir := t.TempDir()
	var out, errOut bytes.Buffer
	if code := run([]string{"-to", "srt", filepath.Join(dir, "*.vtt")}, nil, &out, &errOut); code == 0 {
		t.Error("expected non-zero exit for unmatched glob")
	}
}

// CLI-R01
func TestRunNoArgsShowsHeaderAndUsage(t *testing.T) {
	var out, errOut bytes.Buffer
	code := run([]string{}, nil, &out, &errOut)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	if !strings.Contains(out.String(), "vyvtt "+version) {
		t.Errorf("header missing version: %q", out.String())
	}
	if !strings.Contains(out.String(), "Usage") {
		t.Errorf("usage not shown: %q", out.String())
	}
}

func TestRunHelpExitsZero(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"-h"}, nil, &out, &errOut); code != 0 {
		t.Fatalf("-h should exit 0, got %d", code)
	}
	if !strings.Contains(errOut.String(), "Usage") {
		t.Errorf("help not printed: %q", errOut.String())
	}
}

func TestRunContinuesAfterBadFile(t *testing.T) {
	dir := t.TempDir()
	good := writeFixture(t, dir, "good.vtt", fixtureVTT)
	bad := writeFixture(t, dir, "bad.vtt", "garbage\n")

	var out, errOut bytes.Buffer
	code := run([]string{"-to", "srt", bad, good}, nil, &out, &errOut)
	if code == 0 {
		t.Error("expected non-zero exit when an input fails")
	}
	if _, err := os.Stat(filepath.Join(dir, "good.srt")); err != nil {
		t.Error("good file should still be converted after a bad one")
	}
	if !strings.Contains(errOut.String(), "bad.vtt") {
		t.Errorf("stderr should mention failing input: %q", errOut.String())
	}
}

func TestRunVerbosityLevels(t *testing.T) { // CLI-R07
	dir := t.TempDir()
	in := writeFixture(t, dir, "in.vtt", fixtureVTT)

	var v1, errOut bytes.Buffer
	if code := run([]string{"-v", "-to", "srt", "-stdout", in}, nil, &v1, &errOut); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	if !strings.Contains(errOut.String(), "converted") {
		t.Errorf("-v should log conversions: %q", errOut.String())
	}
	if strings.Contains(errOut.String(), "cue ") {
		t.Errorf("-v should not print per-cue trace: %q", errOut.String())
	}

	errOut.Reset()
	if code := run([]string{"-vvv", "-to", "srt", "-stdout", in}, nil, &v1, &errOut); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	if !strings.Contains(errOut.String(), "cue ") {
		t.Errorf("-vvv should print per-cue trace: %q", errOut.String())
	}
}

func TestRunListFormats(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"-formats"}, nil, &out, &errOut); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	for _, f := range []string{"srt", "txt", "ass", "sbv", "ttml", "json", "csv", "vtt"} {
		if !strings.Contains(out.String(), f) {
			t.Errorf("-formats output missing %q: %s", f, out.String())
		}
	}
}
