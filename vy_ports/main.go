// vyport lists open sockets mapped to their owning processes and can kill
// the process bound to a port (PRT-R01..R08, CLI-R01..R11).
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"
)

// opts holds the parsed one-shot flags.
type opts struct {
	f       filters
	sortKey string
	json    bool
	tree    bool
	exe     bool
	watch   bool
	inter   time.Duration
	verbose int
}

func main() { // CLI-R08
	tty := isTerminal(os.Stdin)
	out2w = os.Stdout
	os.Exit(run(os.Args[1:], os.Stdin, tty, os.Stdout, os.Stderr))
}

// isTerminal reports whether f is a character device (CLI-R05).
func isTerminal(f *os.File) bool {
	st, err := f.Stat()
	return err == nil && st.Mode()&os.ModeCharDevice != 0
}

// parsePorts validates a comma list of ports 1..65535 (CLI-R11).
func parsePorts(s string) ([]uint16, error) {
	if s == "" {
		return nil, nil
	}
	var out []uint16
	for _, tok := range strings.Split(s, ",") {
		n, err := strconv.Atoi(strings.TrimSpace(tok))
		if err != nil || n < 1 || n > 65535 {
			return nil, fmt.Errorf("invalid port %q (want 1-65535)", tok)
		}
		out = append(out, uint16(n))
	}
	return out, nil
}

// newFlagSet builds the shared flag definitions (CLI-R08, PRT-R04, PRT-R05).
func newFlagSet(errW io.Writer, o *opts, version *bool) *flag.FlagSet {
	fs := flag.NewFlagSet("vyport", flag.ContinueOnError)
	fs.SetOutput(errW)
	fs.StringVar(&portCSV, "port", "", "filter by port(s), comma list (e.g. 80,443)")
	fs.IntVar(&pidFilter, "pid", 0, "filter by PID")
	fs.StringVar(&o.f.proc, "proc", "", "filter by process name substring")
	fs.StringVar(&o.f.proto, "proto", "all", "protocol: tcp|udp|tcp4|tcp6|udp4|udp6|all")
	fs.BoolVar(&o.f.listen, "listen", false, "LISTEN sockets only")
	fs.StringVar(&o.sortKey, "sort", "port", "sort key: port|pid|proto|proc|state")
	fs.BoolVar(&o.json, "json", false, "JSON output")
	fs.BoolVar(&o.tree, "tree", false, "hierarchical process tree")
	fs.BoolVar(&o.exe, "exe", false, "show executable path instead of process name")
	fs.BoolVar(&o.watch, "watch", false, "live TUI dashboard")
	fs.DurationVar(&o.inter, "i", time.Second, "watch refresh interval")
	fs.IntVar(&o.verbose, "v", 0, "verbosity level (-v, -vv, -vvv)")
	fs.BoolVar(version, "version", false, "print version and exit")
	return fs
}

var portCSV string
var pidFilter int

// usage prints the header + help (CLI-R08).
func usage(errW io.Writer) {
	fmt.Fprintf(errW, "vyport %s — list sockets by process, kill by port\n\n", version)
	fmt.Fprintln(errW, "Usage: vyport [flags]          list sockets")
	fmt.Fprintln(errW, "       vyport kill [-y] [-9] <port>")
	fmt.Fprintln(errW, "       vyport gui [flags]       graphical window (needs `make gui`)")
	fmt.Fprintln(errW, "\nFlags:")
}

// runKill handles the kill subcommand (CLI-R04..R06, CLI-R11).
func runKill(args []string, in io.Reader, tty bool, w, errW io.Writer) int {
	fs := flag.NewFlagSet("kill", flag.ContinueOnError)
	fs.SetOutput(errW)
	force := fs.Bool("y", false, "skip confirmation")
	fs.BoolVar(force, "force", false, "skip confirmation")
	sig9 := fs.Bool("9", false, "SIGKILL instead of SIGTERM")
	signal := fs.String("signal", "TERM", "TERM|KILL")
	if err := fs.Parse(args); err != nil {
		return 2 // CLI-R08
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(errW, "usage: vyport kill [-y] [-9] <port>")
		return 2
	}
	ports, err := parsePorts(fs.Arg(0))
	if err != nil || len(ports) != 1 {
		fmt.Fprintf(errW, "vyport: %v\n", err)
		return 2 // CLI-R11
	}
	kill := *sig9 || strings.EqualFold(*signal, "KILL") // PRT-R07
	code, _ := killPort(ports[0], *force, kill, in, tty, w)
	return code // CLI-R06
}

// runGUI parses the shared flags and launches the GUI build (GUI-R01).
func runGUI(args []string, errW io.Writer) int {
	var o opts
	var showVer bool
	fs := newFlagSet(errW, &o, &showVer)
	fs.Usage = func() { usage(errW); fs.PrintDefaults() }
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	var err error
	if o.f.ports, err = parsePorts(portCSV); err != nil { // CLI-R11
		fmt.Fprintf(errW, "vyport: %v\n", err)
		return 2
	}
	o.f.pid = int32(pidFilter)
	return guiRun(o, errW)
}

// run dispatches the tool (CLI-R01..R11).
func run(args []string, in io.Reader, tty bool, w, errW io.Writer) int {
	if len(args) > 0 && args[0] == "kill" {
		return runKill(args[1:], in, tty, w, errW)
	}
	if len(args) > 0 && args[0] == "gui" { // GUI-R01..R06
		return runGUI(args[1:], errW)
	}
	var o opts
	var showVer bool
	fs := newFlagSet(errW, &o, &showVer)
	fs.Usage = func() { usage(errW); fs.PrintDefaults() }
	if err := fs.Parse(args); err != nil { // CLI-R08
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if showVer { // CLI-R08
		fmt.Fprintf(w, "vyport %s\n", version)
		return 0
	}
	var err error
	if o.f.ports, err = parsePorts(portCSV); err != nil { // CLI-R11
		fmt.Fprintf(errW, "vyport: %v\n", err)
		return 2
	}
	o.f.pid = int32(pidFilter)

	socks, err := collect()
	if err != nil {
		fmt.Fprintf(errW, "vyport: %v\n", err)
		return 1
	}
	socks = applyFilters(socks, o.f)
	sortSocks(socks, o.sortKey)

	if o.watch { // CLI-R07, CLI-R10
		return watchRun(socks, o, w, errW)
	}
	if o.json { // CLI-R03
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		if err := enc.Encode(socks); err != nil {
			fmt.Fprintf(errW, "vyport: %v\n", err)
			return 1
		}
		return 0
	}
	if len(socks) == 0 { // CLI-R09
		fmt.Fprintln(errW, "no matching sockets")
		return 1
	}
	if o.tree { // CLI-R12, CLI-R13
		renderTree(socks, w, o.exe)
		return 0
	}
	renderTable(socks, w, o.exe) // CLI-R01, CLI-R13
	return 0
}

// addr renders "ip:port"; an unspecified remote prints "-" (CLI-R02).
func addr(ip string, port uint32) string {
	if port == 0 {
		return "-"
	}
	return fmt.Sprintf("%s:%d", ip, port)
}

// procCol picks the label column: friendly name, or exe path with -exe (CLI-R13).
func procCol(s socket, exe bool) string {
	if exe && s.Exe != "" && s.Exe != "-" {
		return s.Exe
	}
	return s.Proc
}

// renderTable prints the socket table (CLI-R01, CLI-R02, CLI-R13).
func renderTable(socks []socket, w io.Writer, exe bool) {
	fmt.Fprintf(w, "vyport %s — %d socket(s)\n\n", version, len(socks))
	tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "PROTO\tLOCAL\tREMOTE\tSTATE\tPID\tUSER\tPROCESS")
	for _, s := range socks {
		pid := "-"
		if s.PID > 0 {
			pid = fmt.Sprintf("%d", s.PID)
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
			s.Proto, addr(s.LAddr, s.LPort), addr(s.RAddr, s.RPort),
			s.State, pid, s.User, procCol(s, exe))
	}
	tw.Flush()
}
