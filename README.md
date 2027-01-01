# vy-utils-cli

Small, self-contained command-line utilities in Go — one module per tool, no
shared dependencies, every Linux binary symlinked into `./bin`.

## Tools

| Tool | Binary | Description |
|------|--------|-------------|
| [`vy_cpu_limit`](vy_cpu_limit/) | `vycpulimit`, `vycpulimit-gui` | CPU frequency settings: Min/Max frequency, governor and EPP via cpufreq sysfs (Linux) or `powercfg` (Windows). CLI plus an optional Fyne GUI with system-tray integration. |
| [`vy_vtt_convert`](vy_vtt_convert/) | `vyvtt` | WebVTT (`.vtt`) subtitle converter — outputs srt, txt, ass/ssa, sbv, ttml/dfxp, vtt, json and csv, with glob inputs, stdin piping and batch output. Zero external dependencies. |
| [`vy_top_dashboard`](vy_top_dashboard/) | `vytop` | htop-style TUI system monitor: per-core CPU bars, memory/swap, disk and network rates, plus a sortable/searchable process table with kill support (gopsutil + tcell). |
| [`vy_nfs_mount_status`](vy_nfs_mount_status/) | `vynfs` | NFS mount health reporter: parses `/proc/self/mountstats` (mount opts, transport stats, per-op RPC timings), probes mount latency, optionally checks server health over ssh, and ships a zero-dependency ANSI watch TUI. |
| [`vy_ports`](vy_ports/) | `vyport` | Lists open TCP/UDP sockets mapped to their owning process (filters by port/pid/proc/proto, sort, JSON output), a live tcell watch TUI, and `vyport kill <port>` to free a port with a [y/N] confirmation — SIGTERM or `-9`. |

## Common conventions

- `-v` / `-vv` / `-vvv` escalate verbosity; with no arguments each tool prints a
  header with name and version plus help.
- Multiplatform targets: Linux, macOS, Windows (per-tool specifics in each
  README).
- Every project carries a [vy-spec](../../IDEs/skills/vy-spec) specification in
  `spec/` — domains, rules, tasks — and `// RULE-ID` comments in the code link
  each rule to its implementation.

## Build

Each tool has a Makefile; targets install binaries into `./bin` at the
repository root.

```sh
cd vy_cpu_limit        && make          # or make all
cd vy_vtt_convert      && make
cd vy_top_dashboard    && make
cd vy_nfs_mount_status && make
cd vy_ports            && make
```

The Fyne GUI binary (`vycpulimit-gui`) needs CGO with the X11/GL headers — see
[`vy_cpu_limit/README.md`](vy_cpu_limit/README.md) for the sysroot details.

## Test

```sh
go test ./...                                    # per module
go test -tags 'gui x11' ./internal/gui/...       # headless GUI tests (vycpulimit)
```

## Repository layout

```
vy-utils-cli/
├── bin/                  # symlinked Linux binaries (git-ignored)
├── vy_cpu_limit/         # module vycpulimit
├── vy_top_dashboard/     # module vytop
├── vy_vtt_convert/       # module vyvtt
├── vy_nfs_mount_status/  # module vynfs
└── vy_ports/             # module vyport
```
