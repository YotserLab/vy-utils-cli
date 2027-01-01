// Command vycpulimit inspects and adjusts CPU frequency policies —
// a CLI/GUI clone of the "CPU frequency settings" panel: per-CPU or
// system-wide min/max limits, scaling governor and EPP.
//
// On Linux it drives cpufreq sysfs (needs write permission, usually
// root); on Windows it maps limits to powercfg processor throttling
// percentages and governors to power schemes.
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"vycpulimit/internal/cpufreq"
	"vycpulimit/internal/gui"
)

// verbosityFlag increments a shared counter so -v, -vv and -vvv stack. APP-R02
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

var verbose int

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 { // APP-R01
		printHeader(stdout)
		usage(stdout)
		return 0
	}
	if args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		printHeader(stdout)
		usage(stdout)
		return 0
	}
	if args[0] == "-version" || args[0] == "--version" || args[0] == "version" { // APP-R01
		printHeader(stdout)
		return 0
	}

	p := cpufreq.New()
	cmd, rest := args[0], args[1:]
	var err error
	switch cmd {
	case "status", "show":
		err = cmdStatus(p, rest, stdout)
	case "set", "apply":
		err = cmdSet(p, rest, stdout)
	case "governors", "govs":
		err = cmdGovernors(p, rest, stdout)
	case "gui":
		err = cmdGUI(p, rest, stderr)
	case "helper":
		err = cmdHelper(p, stdin, stdout)
	default:
		err = fmt.Errorf("unknown command %q", cmd)
	}
	if err != nil {
		fmt.Fprintf(stderr, "vycpulimit: %v\n", err) // APP-R04
		return 1
	}
	return 0
}

func printHeader(w io.Writer) {
	fmt.Fprintf(w, "vycpulimit %s — CPU frequency settings (%s)\n", version, runtime.GOOS)
}

func usage(w io.Writer) {
	fmt.Fprint(w, `
Usage: vycpulimit <command> [options]

Commands:
  status      show current frequency policies
  set         apply min/max limits and/or governor
  governors   list available governors (and power schemes)
  gui         launch the graphical settings window + system tray
  version     print version

Common options (per command):
  -cpu N|all  target CPU policy (default: all domains)
  -v -vv -vvv increase verbosity (info, debug, trace)
  -h          help

Examples:
  vycpulimit status
  vycpulimit set -governor performance
  vycpulimit set -cpu 0 -min 800 -max 2400
  vycpulimit set -min 400 -max 4200 -governor powersave
  vycpulimit gui
`)
}

func newFlagSet(name string, stderr io.Writer) (*flag.FlagSet, *string) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	cpu := fs.String("cpu", "all", "target CPU number, or \"all\"")
	fs.Var(verbosityFlag{&verbose, 1}, "v", "verbose: info (repeatable)")
	fs.Var(verbosityFlag{&verbose, 2}, "vv", "verbose: debug")
	fs.Var(verbosityFlag{&verbose, 3}, "vvv", "verbose: trace")
	return fs, cpu
}

// parseCPU resolves -cpu ("all" or a number) to -1/all or the CPU index. APP-R02
func parseCPU(s string) (int, error) {
	if s == "all" || s == "" {
		return -1, nil
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 {
		return -1, fmt.Errorf("invalid -cpu %q (use a number or \"all\")", s)
	}
	return n, nil
}

func dbg(level int, format string, a ...any) {
	if verbose >= level {
		fmt.Fprintf(os.Stderr, "[v%d] "+format+"\n", append([]any{level}, a...)...)
	}
}

func cmdStatus(p cpufreq.Provider, args []string, w io.Writer) error { // APP-R04
	fs, cpu := newFlagSet("status", os.Stderr)
	jsonOut := fs.Bool("json", false, "emit JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	want, err := parseCPU(*cpu)
	if err != nil {
		return err
	}
	pols, err := p.Policies()
	if err != nil {
		return err
	}
	if *jsonOut {
		fmt.Fprintf(w, "%s\n", policiesJSON(filter(pols, want)))
		return nil
	}
	tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	fmt.Fprintf(tw, "CPU\tGOVERNOR\tCUR\tMIN\tMAX\tEPP\tDRIVER\n")
	for _, pol := range filter(pols, want) {
		label := fmt.Sprintf("cpu%d", pol.CPU)
		if len(pol.Related) > 1 {
			label = fmt.Sprintf("cpu%d-%d", pol.Related[0], pol.Related[len(pol.Related)-1])
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
			label, dash(pol.Governor), freq(pol.Cur, pol.Unit),
			freq(pol.Min, pol.Unit), freq(pol.Max, pol.Unit), dash(pol.EPP), dash(pol.Driver))
	}
	tw.Flush()
	for _, pol := range filter(pols, want) {
		dbg(1, "cpu%d hardware range: %s..%s; writable=%v",
			pol.CPU, freq(pol.HardwareMin, pol.Unit), freq(pol.HardwareMax, pol.Unit), pol.Writable)
		dbg(2, "cpu%d governors: %s; epps: %s", pol.CPU,
			strings.Join(pol.Governors, ","), strings.Join(pol.EPPs, ","))
	}
	return nil
}

func cmdSet(p cpufreq.Provider, args []string, w io.Writer) error { // APP-R03
	fs, cpu := newFlagSet("set", os.Stderr)
	min := fs.Int64("min", -1, "minimum frequency limit (MHz, or %% on Windows)")
	max := fs.Int64("max", -1, "maximum frequency limit (MHz, or %% on Windows)")
	gov := fs.String("governor", "", "scaling governor")
	epp := fs.String("epp", "", "energy performance preference")
	if err := fs.Parse(args); err != nil {
		return err
	}
	want, err := parseCPU(*cpu)
	if err != nil {
		return err
	}
	var req cpufreq.Request
	if *min >= 0 {
		req.Min = min
	}
	if *max >= 0 {
		req.Max = max
	}
	if *gov != "" {
		req.Governor = gov
	}
	if *epp != "" {
		req.EPP = epp
	}
	if req.Min == nil && req.Max == nil && req.Governor == nil && req.EPP == nil {
		return fmt.Errorf("nothing to set: pass -min, -max, -governor or -epp")
	}
	dbg(1, "applying to cpu=%d: %+v", want, req)
	if err := p.Apply(want, req); err != nil {
		return err
	}
	target := "all CPUs"
	if want >= 0 {
		target = fmt.Sprintf("cpu%d", want)
	}
	fmt.Fprintf(w, "applied to %s\n", target)
	return cmdStatus(p, []string{"-cpu", *cpu}, w)
}

// helperIdleTimeout makes an idle elevated helper exit so a root
// process does not linger after the GUI forgot it.
const helperIdleTimeout = 10 * time.Minute

// cmdHelper runs the privileged helper REPL used by the GUI: spawned
// once via pkexec, it answers one-line requests on stdin with OK/ERR on
// stdout, so one polkit prompt covers the whole GUI session. APP-R10
func cmdHelper(p cpufreq.Provider, stdin io.Reader, w io.Writer) error {
	lines := make(chan string, 8)
	go func() {
		sc := bufio.NewScanner(stdin)
		for sc.Scan() {
			lines <- sc.Text()
		}
		close(lines)
	}()
	fmt.Fprintln(w, "READY")
	for {
		select {
		case line, ok := <-lines:
			if !ok {
				return nil
			}
			fmt.Fprintln(w, helperApply(p, line))
		case <-time.After(helperIdleTimeout):
			return nil
		}
	}
}

// helperApply parses "SET cpu=-1 min=400 max=3900 governor=powersave
// epp=balance_power" and applies it. Unknown/empty fields stay unset. APP-R10
func helperApply(p cpufreq.Provider, line string) string {
	fields := strings.Fields(line)
	if len(fields) == 0 || fields[0] != "SET" {
		return "ERR unknown request (want: SET cpu=N [min=MHz] [max=MHz] [governor=g] [epp=e])"
	}
	cpu := -1
	var req cpufreq.Request
	for _, f := range fields[1:] {
		k, v, ok := strings.Cut(f, "=")
		if !ok || v == "" {
			continue
		}
		switch k {
		case "cpu":
			n, err := strconv.Atoi(v)
			if err != nil {
				return "ERR bad cpu: " + v
			}
			cpu = n
		case "min", "max":
			n, err := strconv.ParseInt(v, 10, 64)
			if err != nil {
				return "ERR bad " + k + ": " + v
			}
			if k == "min" {
				req.Min = &n
			} else {
				req.Max = &n
			}
		case "governor":
			req.Governor = &v
		case "epp":
			req.EPP = &v
		default:
			return "ERR unknown field: " + k
		}
	}
	if err := p.Apply(cpu, req); err != nil {
		return "ERR " + err.Error()
	}
	return "OK"
}

func cmdGovernors(p cpufreq.Provider, args []string, w io.Writer) error {
	fs, cpu := newFlagSet("governors", os.Stderr)
	if err := fs.Parse(args); err != nil {
		return err
	}
	want, err := parseCPU(*cpu)
	if err != nil {
		return err
	}
	pols, err := p.Policies()
	if err != nil {
		return err
	}
	for _, pol := range filter(pols, want) {
		fmt.Fprintf(w, "cpu%d governor: %s\n", pol.CPU, pol.Governor)
		fmt.Fprintf(w, "  available: %s\n", strings.Join(pol.Governors, " "))
		if len(pol.EPPs) > 0 {
			fmt.Fprintf(w, "  epp:       %s (available: %s)\n", pol.EPP, strings.Join(pol.EPPs, " "))
		}
	}
	return nil
}

func cmdGUI(p cpufreq.Provider, args []string, stderr io.Writer) error {
	fs, _ := newFlagSet("gui", stderr)
	if err := fs.Parse(args); err != nil {
		return err
	}
	return gui.Run(p, verbose, version)
}

func filter(pols []cpufreq.Policy, cpu int) []cpufreq.Policy {
	if cpu < 0 {
		return pols
	}
	for _, pol := range pols {
		for _, c := range pol.Related {
			if c == cpu {
				return []cpufreq.Policy{pol}
			}
		}
	}
	return nil
}

func freq(mhz int64, unit string) string {
	if mhz < 0 {
		return "-"
	}
	if unit == cpufreq.UnitPercent {
		return fmt.Sprintf("%d%%", mhz)
	}
	return fmt.Sprintf("%d MHz", mhz)
}

func dash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func policiesJSON(pols []cpufreq.Policy) string {
	b, err := json.Marshal(pols)
	if err != nil {
		return "[]"
	}
	return string(b)
}
