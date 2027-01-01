# Spec (generated; do not edit)

**Ops tool that lists open sockets mapped to owning processes and kills the process bound to a port.**  (size S)

**Users:** admin: ops/dev person running the tool on a host to find who owns a port and free it

**Scope:** list TCP/UDP sockets (all states) with PID, user and process name; filter by port, pid, process name, protocol and listen-only; kill the process(es) bound to a port with confirmation; live watch TUI with sort, search and kill

**Out of scope:** traffic capture or bandwidth metrics (no packet inspection); remote hosts (local machine only; no ssh/agent); unix domain sockets and raw/netlink stats; firewall rules, iptables or port opening/closing; process management beyond kill (no start/restart/nice)

## ports (PRT) - socket inventory — collect TCP/UDP connections, enrich with owning process, filter and resolve kill targets
- **socket**: proto, laddr, lport, raddr, rport, state, pid, uid
- **processRef**: pid, name, exe, username
- `PRT-R01` the inventory collects TCP and UDP sockets over IPv4/IPv6 in every state via gopsutil net.Connections, each with local/remote address, port, state, PID and UID
- `PRT-R02` sockets whose PID cannot be resolved (pid 0, owned by another user) still appear with process fields shown as "-"
- `PRT-R09` rows with no address data at all (empty local and remote) are omitted from the inventory
- `PRT-R10` the process label is the comm name; when comm is a thread name ("MainThread" or "*-MainThread") it falls back to the exe basename, then to cmdline[0] basename, then "-"; PPID and exe path are enriched for tree/-exe rendering
- `PRT-R03` process enrichment adds name and username per PID via gopsutil process; a dead or unreadable process degrades to "-" without failing the listing
- `PRT-R04` filters combine with AND: -port (comma list), -pid, -proc (case-insensitive substring on process name), -proto tcp|udp|tcp4|tcp6|udp4|udp6|all (default all), -listen (LISTEN state only)
- `PRT-R05` sort applies after filtering; -sort accepts port|pid|proto|proc|state, default ascending numeric port then pid
- `PRT-R06` kill resolution groups PIDs bound to the requested port on LISTEN sockets; a port bound by several PIDs (SO_REUSEPORT, dual-stack) targets all of them
- `PRT-R07` kill sends SIGTERM by default; -9 or -signal KILL sends SIGKILL via the process API, never through a shell
- `PRT-R08` a PID that exits between resolution and signal reports "already gone" and does not fail the whole kill batch

**Stories:**
- `PRT-UC01` [P1] Admin lists sockets filtered to find who owns a resource (PRT-R01, PRT-R02, PRT-R03, PRT-R04, PRT-R05, PRT-R09, PRT-R10)
  - Given sockets exist, when the tool runs unfiltered, then every socket row shows proto/local/remote/state/pid/process
  - Given -port 8080 -proto tcp, when listing, then only TCP sockets with local or remote port 8080 appear
  - Given a socket owned by another user, when listed, then its PID/process columns show '-' instead of erroring
  - Given rows with empty local+remote address, when listed, then they are omitted
  - Given -proto tcp4, when listed, then only tcp4 rows appear
  - Given comm 'node-MainThread' and exe 'node', when listed, then PROCESS shows 'node'
  - Given -exe, when listed, then the column shows the executable absolute path
- `PRT-UC02` [P1] Admin frees a port by killing every process bound to it (PRT-R06, PRT-R07, PRT-R08)
  - Given port 8080 has two LISTEN pids, when kill runs, then both are signalled
  - Given -signal KILL, when kill runs, then SIGKILL is sent instead of SIGTERM
  - Given one target died meanwhile, when kill runs, then it reports already-gone and still kills the rest

## cli (CLI) - command surface — table/JSON output, kill confirmation UX, watch TUI, flags and exit codes
- **tableRow**: proto, local, remote, state, pid, user, process
- **killResult**: pid, outcome, detail
- `CLI-R01` default invocation prints a header line then a table with columns PROTO, LOCAL, REMOTE, STATE, PID, USER, PROCESS, one row per socket
- `CLI-R02` addresses print as ip:port; an unspecified remote (0.0.0.0:0 or [::]:0) prints as "-"
- `CLI-R03` -json prints the socket array as JSON to stdout instead of the table
- `CLI-R04` vyport kill <port> resolves the LISTEN PIDs on that port and signals each one, printing a per-PID result line
- `CLI-R05` each kill asks "Kill PID <pid> (<name>) on :<port>? [y/N]" on the terminal; -y/--force skips every prompt; without -y a non-tty stdin aborts with exit 1
- `CLI-R06` kill exits 0 when every target was signalled, 1 when none was or any failed, 2 on flag misuse; the per-PID outcomes print to stdout
- `CLI-R07` -watch opens a tcell TUI refreshing every -i interval (default 1s) with the same table; q or Ctrl+C exits, s cycles sort keys, / enters search filtering by substring
- `CLI-R08` -v/-vv/-vvv stack verbosity; -version prints "vyport <semver>" and exits 0; -h prints usage with name and version; unknown flags exit 2 via the flag package
- `CLI-R09` when filters leave zero sockets in one-shot mode the tool prints "no matching sockets" to stderr and exits 1
- `CLI-R10` pressing k in watch mode resolves and signals the selected socket's PID through the same kill flow, asking a Y/N overlay; Esc or N cancels
- `CLI-R11` -port values and the kill <port> argument must be integers in 1..65535 (comma list allowed for -port); anything else exits 2 with a usage error
- `CLI-R12` -tree prints the process forest instead of the table: one 'pid name' line per owning process with its socket rows indented below, children nested under parents via PPID walk, unresolvable PIDs under a '-' root
- `CLI-R13` -exe replaces the process label by the executable absolute path in table, tree and JSON output; unresolved paths print "-"

**Stories:**
- `CLI-UC01` [P1] Admin runs the tool and reads the socket table (CLI-R01, CLI-R02, CLI-R08, CLI-R09, CLI-R11, CLI-R12, CLI-R13)
  - Given sockets exist, when the tool runs, then a PROTO/LOCAL/REMOTE/STATE/PID/USER/PROCESS table prints
  - Given -port abc, when parsed, then exit code is 2 with a usage error
  - Given -version, when parsed, then the semver prints and exit is 0
  - Given -tree, when a pid has a parent also owning sockets, then it renders nested under the parent
  - Given -exe, when listed, then the column shows the executable absolute path
- `CLI-UC02` [P1] Admin kills the process bound to a port without accidental kills (CLI-R04, CLI-R05, CLI-R06)
  - Given a LISTEN pid on :8080, when 'kill 8080' runs on a tty, then a [y/N] prompt gates the signal
  - Given -y, when kill runs, then no prompt appears and the result lines print
  - Given no LISTEN on :9999, when kill runs, then exit is 1 with a not-found message
- `CLI-UC03` [P2] Admin watches sockets live and kills from the TUI (CLI-R07, CLI-R10)
  - Given -watch, when the TUI opens, then the table refreshes each interval until q or Ctrl+C
  - Given a selected row and k pressed, when the Y/N overlay is confirmed with Y, then the pid is signalled
- `CLI-UC04` [P3] Admin scripts against the tool's output (CLI-R03)
  - Given -json, when the tool runs, then stdout is a JSON array of socket objects

## Non-functional
- `NF01` a full socket listing renders in under 500ms on a host with ~5k sockets; watch refresh reuses the same collect path
- `NF02` all dependencies are pinned to exact versions via go.mod/go.sum and upgraded deliberately

## Assumptions (assumed, not confirmed)
- `A01` socket inventory via gopsutil net.Connections works on Linux/macOS/Windows; sockets owned by other users show pid 0 and are printed with '-'
- `A02` running with no arguments lists sockets (primary action), matching the vytop/vynfs precedent instead of printing help
- `A03` -watch TUI is part of the MVP (user confirmed)

## Constraints
- na: single-maintainer CLI, no infra

## Technical plan
- **language**: Go 1.24 (module vyport)
- **sockets**: gopsutil/v4 net.ConnectionsPid + process (same dep family as vytop)
- **tui**: tcell/v2 SimulationScreen-testable table
- **output**: stdlib text/tabwriter + encoding/json
- `D01` gopsutil for socket+process inventory (why: cross-platform Linux/macOS/Windows without parsing /proc/net/* per-OS; rejected: manual /proc parsing — Linux-only, reinvents uid->name mapping)
- `D02` single-package main layout like vynfs/vytop (why: S-size tool; internal/ packages add indirection without payoff at ~500 LOC)
- `D03` kill resolves targets at invocation time from a fresh collect, not from the last listing (why: the table may be stale; resolution must reflect current kernel state — PRT-R06/R08)
- `D04` confirmation reads from stdin with explicit non-tty abort (why: scripts must not hang on a hidden prompt — CLI-R05)

## Data model
- **socket**: proto: tcp|udp (+4/6), laddr: ip, lport: 0..65535, raddr: ip, rport: 0..65535, state: string, pid: int (0 = unresolved), uid: int
- **processRef**: pid: int, name: string, exe: string, username: string ('-' when unknown)
- **tableRow**: proto, local: ip:port, remote: ip:port|-, state, pid: int|-, user, process
- **killResult**: pid, outcome: killed|already-gone|failed, detail

## Tasks (dependency order; MVP = P1)
- [x] `T01` Module setup: go.mod, deps (gopsutil, tcell), version.go, Makefile, .gitignore (setup, -)
- [x] `T02` Socket inventory: collect, enrich, filter, sort (PRT-UC01, P1) **MVP** after T01
- [x] `T03` One-shot CLI: flags, table/JSON render, exit codes (CLI-UC01, P1) **MVP** after T02
- [x] `T04` Kill target resolution + signal semantics (TERM/-9, already-gone) (PRT-UC02, P1) **MVP** after T03
- [x] `T05` Kill UX: confirmation prompt, -y, per-PID outcomes, exit codes (CLI-UC02, P1) **MVP** after T04
- [x] `T06` -watch TUI: table refresh, sort/search keys, k kill overlay (CLI-UC03, P2) after T03, T05
- [x] `T07` JSON output polish + edge coverage (CLI-UC04, P3) after T03
- [x] `T08` Hide address-less rows + tcp4/udp4 exact proto filters (setup, -) after T02
- [x] `T09` Process label cleanup + -tree hierarchical view (setup, -) after T03
- [x] `T10` -exe flag: executable path column in table/tree/JSON (setup, -) after T09

---
Gate status: OK
