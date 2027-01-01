# Spec (generated; do not edit)

**sysadmins get health visibility of NFS mounts — mountstats parsing, per-op RPC stats and a live probe**  (size S)

**Users:** admin: inspects NFS mounts on a Linux host; may reach the server via ssh

**Scope:** mountstats parsing; per-mount report; live stat probe; watch TUI; optional ssh server report

**Out of scope:** mounting/unmounting; NFSv3 vs v4 semantic checks; windows/macos support; alerting

## mountstats (MS) - parsing /proc/self/mountstats into per-mount NFS health records
- **mount**: dev, mnt, server, export, opts, xprt, events, perOp
- `MS-R01` only device lines whose fstype starts with "nfs" open a mount record; a non-nfs device line closes the current record
- `MS-R02` mount point comes from the token after "on"; server prefers "mountaddr" else falls back to the host part of dev before ':'
- `MS-R03` export is the part of dev after the first ':' when present
- `MS-R04` opts line stores the raw option string verbatim after "opts:"
- `MS-R05` xprt line maps positional fields to proto/sends/recvs/badxids/inflight/backlog/maxslots when at least 12 tokens exist
- `MS-R06` events line extracts inoderevalidates from positional field 26 when present and parseable
- `MS-R07` per-op rows (token ending in ':' with >=10 fields) store [ops, timeouts, rtt_ms] keyed by op name; unparseable rows are skipped
- `MS-R08` unreadable mountstats yields an empty mount list, not an error

**Stories:**
- `MS-UC01` [P1] Admin gets every NFS mount's options, transport stats and per-op RPC counters parsed correctly (MS-R01, MS-R02, MS-R03, MS-R04, MS-R05, MS-R06, MS-R07, MS-R08)
  - Given mountstats with nfs and non-nfs entries, when parsed, then only nfs mounts appear with opts/xprt/perOp filled
  - Given mountstats without mountaddr, when parsed, then server falls back to the dev host part

## cli (CLI) - reporting mount health to stdout, probing latency, optional ssh server report and the watch TUI
- **probeResult**: avg, best, worst, status
- `CLI-R01` with no NFS mounts the tool prints "no NFS mounts found" and exits 1
- `CLI-R02` each mount prints a === section with server:export, raw options, a WARN line when opts contain "soft", xprt metrics when present and revalidation count when >0
- `CLI-R03` per-op lines print for a fixed whitelist of 16 ops with n, timeouts and avg rtt = rtt/ops, only when ops>0
- `CLI-R04` the probe stats the mount dir 3 times and prints avg/best/worst with SLOW flag when avg exceeds 200ms; a failed stat prints the error and stops the probe
- `CLI-R05` serverReport runs ssh BatchMode ConnectTimeout=4 to -server or root@<mount server> and prints indented output; ssh failure prints a failure line and continues
- `CLI-R06` -server or -v≥2 triggers the server report after each mount report
- `CLI-R07` -watch enters the TUI — raw mode via stty, 1s refresh, q/Ctrl+C exits clearing the screen; frames show probe sparkline (40 samples max), per-op rates vs the previous frame, and a cached server line refreshed every 10s in background
- `CLI-R08` flag misuse exits 2 via flag package; -v/-vv/-vvv stack verbosity levels
- `CLI-R09` watch-mode per-op rows show ops/s, timeouts/s and avg rtt over the delta between frames, with a 20-cell block bar scaled to 200ms
- `CLI-R10` watch-mode server section refreshes via ssh every 10s using root@<server> unless -server overrides

**Stories:**
- `CLI-UC01` [P1] Admin runs the tool and gets a per-mount health report with probe latency (CLI-R01, CLI-R02, CLI-R03, CLI-R04)
  - Given nfs mounts exist, when the tool runs, then each mount prints options/xprt/ops/probe sections
  - Given no nfs mounts, when the tool runs, then it prints the notice and exits 1
- `CLI-UC04` [P1] Admin relies on standard exit codes and verbosity flags (CLI-R08)
  - Given an unknown flag, when parsed, then exit code is 2 with usage on stderr
- `CLI-UC02` [P2] Admin asks for server-side health via ssh (CLI-R05, CLI-R06)
  - Given -server user@host or -vv, when the report finishes a mount, then server load/nfsd/export lines print or the ssh failure is shown
- `CLI-UC03` [P2] Admin watches live per-op rates and probe latency in a TUI (CLI-R07, CLI-R09, CLI-R10)
  - Given -watch and a mount, when the loop runs, then frames refresh each second until q or Ctrl+C

## Non-functional
- `NF01` report runs read-only against /proc/self/mountstats plus a stat probe; no root required

## Assumptions (assumed, not confirmed)
- `A01` watch mode dashboards the first NFS mount only
- `A02` server ssh defaults to root@<server> with BatchMode (key auth, no prompts)
- `A03` probe status flags SLOW above 200ms average

## Constraints
- na: Linux-only tool by design (procfs)

## Technical plan
- **language**: Go (module vynfs), stdlib only — no external deps
- **layout**: main.go (parse+report+probe), dashboard.go (ANSI TUI loop)
- `D01` TUI is hand-rolled ANSI + stty cbreak instead of a TUI lib to keep zero dependencies
- `D02` server health goes through ssh BatchMode rather than an agent or HTTP exporter

## Data model
- **mount**: dev, mnt, server, export, opts, xprt, events, perOp
- **probeResult**: avg, best, worst, status

## Contracts
- Contract `ssh-server-report` [job] cli -> external NFS server (root@host via ssh) (C, L, I, -, R, 0, 5, ,,  , C, L, I, -, R, 0, 6, ,,  , C, L, I, -, R, 1, 0, ,,  , A, 0, 2)
  - idempotency: read-only remote commands; re-running is harmless
  - on_failure: ssh error prints a failure line; local report is unaffected

## Tasks (dependency order; MVP = P1)
- [x] `T01` mountstats parser (MS-UC01, P1) **MVP**
- [x] `T02` per-mount report + probe (CLI-UC01, P1) **MVP** after T01
- [x] `T03` ssh server report (CLI-UC02, P2) after T01
- [x] `T04` watch TUI dashboard (CLI-UC03, P2) after T01
- [ ] `T05` Coverage gap: parseMountstats on fixture data, report/probe paths, exit codes (CLI-UC04, P1) **MVP** after T02
- [ ] `T06` Bugfix gap: dashboard panics on empty mount list (ms[0]); probe pings empty host (setup, -) after T04

---
Gate status: OK
