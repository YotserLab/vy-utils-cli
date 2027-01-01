// Command vyvtt converts WebVTT (.vtt) subtitle files into other
// formats: srt, txt, ass/ssa, sbv, ttml/dfxp, vtt, json and csv.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"vyvtt/internal/subtitle"
)

// verbosityFlag is a boolean-like flag that increments a shared counter by
// a fixed amount, so -v, -vv and -vvv stack into verbosity levels. CLI-R07
type verbosityFlag struct {
	level *int
	inc   int
}

func (f verbosityFlag) Set(string) error {
	*f.level += f.inc
	return nil
}

func (f verbosityFlag) String() string   { return "false" }
func (f verbosityFlag) IsBoolFlag() bool { return true }

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("vyvtt", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var to, out string
	var toStdout, showVersion, listFormats bool
	var verbose int
	fs.StringVar(&to, "to", "", "comma-separated output formats (default: inferred from -o, else srt)")
	fs.StringVar(&to, "t", "", "shorthand for -to")
	fs.StringVar(&out, "o", "", "output file (single result) or directory (multiple results)")
	fs.StringVar(&out, "out", "", "shorthand for -o")
	fs.BoolVar(&toStdout, "stdout", false, "write output to stdout (single format only)")
	fs.BoolVar(&showVersion, "version", false, "print version and exit")
	fs.BoolVar(&listFormats, "formats", false, "list supported output formats")
	fs.Var(verbosityFlag{&verbose, 1}, "v", "verbose: info (repeatable)")
	fs.Var(verbosityFlag{&verbose, 2}, "vv", "verbose: debug")
	fs.Var(verbosityFlag{&verbose, 3}, "vvv", "verbose: trace")
	fs.Usage = func() { usage(fs, stderr) }

	if len(args) == 0 { // CLI-R01
		printHeader(stdout)
		usage(fs, stdout)
		return 0
	}

	if err := fs.Parse(args); err != nil { // CLI-R08: misuse exits 2, -h exits 0
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if showVersion { // CLI-R01
		fmt.Fprintf(stdout, "vyvtt %s\n", version)
		return 0
	}
	if listFormats { // CLI-R01
		fmt.Fprintln(stdout, strings.Join(subtitle.Formats(), ", "))
		fmt.Fprintln(stdout, "aliases: ssa, dfxp, subrip, webvtt, text, all")
		return 0
	}

	explicitTo := flagWasSet(fs, "to") || flagWasSet(fs, "t")
	formats, err := resolveFormats(to, out, explicitTo)
	if err != nil {
		fmt.Fprintf(stderr, "vyvtt: %v\n", err) // CLI-R08
		return 2
	}

	if toStdout && len(formats) != 1 { // CLI-R03
		fmt.Fprintf(stderr, "vyvtt: -stdout requires a single output format\n")
		return 2
	}

	inputs := fs.Args()
	if len(inputs) == 0 {
		inputs = []string{"-"}
	}
	inputs, err = expandInputs(inputs)
	if err != nil {
		fmt.Fprintf(stderr, "vyvtt: %v\n", err) // CLI-R08
		return 1
	}

	logf(2, verbose, stderr, "formats: %s | inputs: %d", strings.Join(formats, ","), len(inputs))

	totalOut := len(inputs) * len(formats)
	// CLI-R05: continue past per-input failures.
	failures := 0
	for _, in := range inputs {
		if err := convertOne(in, formats, out, toStdout, totalOut, stdin, stdout, stderr, verbose); err != nil {
			failures++
			fmt.Fprintf(stderr, "vyvtt: %s: %v\n", in, err)
		}
	}
	if failures > 0 {
		fmt.Fprintf(stderr, "vyvtt: %d of %d input(s) failed\n", failures, len(inputs))
		return 1
	}
	return 0
}

// convertOne parses a single input and emits every requested format. Errors
// are returned so callers can continue with remaining inputs.
func convertOne(input string, formats []string, out string, toStdout bool, totalOut int, stdin io.Reader, stdout, stderr io.Writer, verbose int) error {
	data, err := readInput(input, stdin)
	if err != nil {
		return err
	}
	cues, err := subtitle.ParseVTT(data)
	if err != nil {
		return err
	}
	if verbose >= 3 {
		for i, c := range cues {
			fmt.Fprintf(stderr, "vyvtt:   cue %d: %s -> %s\n", i+1, c.Start, c.End)
		}
	}
	for _, format := range formats {
		encoded, err := subtitle.Encode(cues, format)
		if err != nil {
			return err
		}
		target, err := emit(input, format, encoded, out, toStdout, totalOut, stdout)
		if err != nil {
			return err
		}
		logf(1, verbose, stderr, "converted %s -> %s (%d cues)", input, target, len(cues))
	}
	return nil
}

func logf(level, verbose int, w io.Writer, format string, a ...any) {
	if verbose >= level {
		fmt.Fprintf(w, "vyvtt: "+format+"\n", a...)
	}
}

func printHeader(w io.Writer) {
	fmt.Fprintf(w, "vyvtt %s — WebVTT subtitle converter\n\n", version)
}

func flagWasSet(fs *flag.FlagSet, name string) bool {
	set := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == name {
			set = true
		}
	})
	return set
}

// resolveFormats determines output formats from -to, the -o extension, or
// the "srt" default. The special value "all" expands to every format. CLI-R02
func resolveFormats(to, out string, explicitTo bool) ([]string, error) {
	if !explicitTo {
		if f, ok := subtitle.NormalizeFormat(filepath.Ext(out)); out != "" && ok {
			return []string{f}, nil
		}
		if out != "" && filepath.Ext(out) != "" {
			return nil, fmt.Errorf("cannot infer format from extension %q; pass -to", filepath.Ext(out))
		}
		return []string{"srt"}, nil
	}

	var formats []string
	for _, name := range strings.Split(to, ",") {
		name = strings.TrimSpace(name)
		if name == "all" {
			formats = append(formats, subtitle.Formats()...)
			continue
		}
		f, ok := subtitle.NormalizeFormat(name)
		if !ok {
			return nil, fmt.Errorf("unsupported format %q (supported: %s, all)", name, strings.Join(subtitle.Formats(), ", "))
		}
		formats = append(formats, f)
	}
	return dedupe(formats), nil
}

func dedupe(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

// expandInputs expands glob patterns (*?[) in arguments that don't match a
// literal file, covering shells/launchers that don't glob themselves. CLI-R04
func expandInputs(inputs []string) ([]string, error) {
	var out []string
	for _, in := range inputs {
		if in == "-" || !strings.ContainsAny(in, "*?[") {
			out = append(out, in)
			continue
		}
		if _, err := os.Stat(in); err == nil {
			out = append(out, in)
			continue
		}
		matches, err := filepath.Glob(in)
		if err != nil {
			return nil, fmt.Errorf("invalid pattern %q: %w", in, err)
		}
		if len(matches) == 0 {
			return nil, fmt.Errorf("no files match %q", in)
		}
		sort.Strings(matches)
		out = append(out, matches...)
	}
	return out, nil
}

func readInput(path string, stdin io.Reader) ([]byte, error) {
	if path == "-" {
		return io.ReadAll(stdin)
	}
	return os.ReadFile(path)
}

// emit writes encoded output either to stdout or to a file whose name is
// derived from the input and target format. It returns a description of
// the target for logging purposes. CLI-R06
func emit(input, format string, data []byte, outArg string, toStdout bool, totalOut int, stdout io.Writer) (string, error) {
	fromStdin := input == "-"

	if toStdout || (fromStdin && outArg == "") {
		_, err := stdout.Write(data)
		return "stdout", err
	}

	if outArg != "" && totalOut == 1 && !isDir(outArg) {
		return outArg, os.WriteFile(outArg, data, 0o644)
	}

	if fromStdin {
		return "", fmt.Errorf("stdin input requires -stdout or -o <file>")
	}

	dir := filepath.Dir(input)
	if outArg != "" {
		dir = outArg
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", err
		}
	}
	base := strings.TrimSuffix(filepath.Base(input), filepath.Ext(input))
	path := filepath.Join(dir, base+subtitle.FormatExtension(format))
	return path, os.WriteFile(path, data, 0o644)
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func usage(fs *flag.FlagSet, w io.Writer) {
	fmt.Fprintf(w, `convert WebVTT (.vtt) subtitles to other formats

Usage:
  vyvtt [flags] <file.vtt> [more files...]
  cat subs.vtt | vyvtt -to srt -stdout

Formats: %s (aliases: ssa, dfxp, subrip, webvtt, text; "all" for everything)

Flags:
`, strings.Join(subtitle.Formats(), ", "))
	fs.PrintDefaults()
}
