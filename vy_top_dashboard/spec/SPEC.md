# Spec (generated; do not edit)

**terminal users get an htop-like live system monitor (CPU/mem/disk/net/processes) in a single binary**  (size S)

**Users:** operator: monitors a host interactively, sorts/searches and kills processes

**Scope:** live metrics; process table; sort/search/kill; htop-style TUI

**Out of scope:** remote hosts; alerting; historical graphs; config files; mouse input

## collect (COL) - gathering one metrics snapshot per tick from gopsutil, tolerant to per-metric errors
- **snapshot**: host, uptime, load, ntasks, cpus, memPct, memUsed, swapPct, swapUsed, disks, rxBps, txBps, topMem, procs, collected
- **diskInfo**: dev, pct, used, total
- **procInfo**: pid, user, cpu, mem, rss, swap, cmd
- **memItem**: name, rss, swap
- **collector**: prevRx, prevTx, prevT, procs
- `COL-R01` each gopsutil call's error is tolerated independently so a partial snapshot still renders
- `COL-R02` cpu.Percent is primed once at startup so the first frame shows deltas, not since-boot values
- `COL-R03` net rates are delta of BytesRecv/BytesSent over elapsed time against the previous tick; first counter set is used
- `COL-R04` process objects are kept alive between ticks in the collector so CPUPercent returns a per-tick delta; stale PIDs are dropped each frame
- `COL-R05` usernames are stripped of any domain prefix (text after last \ or /); empty usernames render as "?"
- `COL-R06` command lines come from CmdlineSlice joined with spaces; empty slice falls back to process Name; "?" when both fail
- `COL-R07` cmd text is sanitized (control chars to spaces) and truncated to 200 runes before display
- `COL-R08` topMem aggregates RSS and swap per command key (first 40 runes) and returns at most n entries sorted by RSS descending
- `COL-R09` ntasks counts live PIDs from process.Pids per frame
- `COL-R10` disk rows come from physical partitions only (Partitions(false)); usage errors skip the mount; device names truncated to 6 runes
- `COL-R11` sort orders procs by cpu/mem/pid ascending then reverses when reverse flag is set; unknown key falls back to cpu; sort is stable
- `COL-R12` search filter matches lowercase substring of cmd OR substring of the decimal pid; empty search returns all

**Stories:**
- `COL-UC01` [P1] Operator sees host, uptime, load, task count, per-core CPU, mem/swap, disks and net rates every tick (COL-R01, COL-R02, COL-R03, COL-R09, COL-R10)
  - Given a running collector, when a tick fires, then a snapshot with all metric families is produced
  - Given one metric source fails, when collect runs, then that field is zero-valued and the rest still render
- `COL-UC02` [P1] Operator sees a process table with pid, user, cpu%, mem%, rss and command (COL-R04, COL-R05, COL-R06, COL-R07)
  - Given running processes, when collect runs, then each row has pid/user/cpu/mem/rss/cmd populated or fallback values
- `COL-UC04` [P1] Operator sorts and filters the process table (COL-R11, COL-R12)
  - Given a sort key cpu|mem|pid and reverse flag, when sortProcs runs, then rows order accordingly and unknown keys sort by cpu
  - Given a search string, when filteredProcs runs, then only rows matching cmd substring or pid substring remain
- `COL-UC03` [P2] Operator sees top-5 commands by aggregated RSS with optional swap (COL-R08)
  - Given processes sharing a command key, when topMemByCmd runs, then their RSS sums under one row sorted desc and capped at 5

## tui (TUI) - tcell rendering of the snapshot and interactive key handling (sort/search/navigate/kill)
- **uiState**: sortKey, reverse, search, searching, offset, selected
- **cmdToken**: text, kind
- States uiState: idle -> searching -> idle | quit
- `TUI-R01` draw clears the screen and renders header, CPU bars, mem/swap, disks, net, top-mem, process table and footer every frame
- `TUI-R02` terminals smaller than 60x12 show only "Terminal too small" instead of the layout
- `TUI-R03` CPU meters render in 2 columns when more than 4 cores; bars are green <=50%, yellow <=80%, red above
- `TUI-R04` command lines render syntax-colored by token kind (exe/flag/val/str/path/arg); selected row overrides all with the selected style
- `TUI-R05` q or Ctrl+C quits; s cycles sort keys cpu->mem->pid; r toggles reverse; / enters search mode clearing prior query and selection
- `TUI-R06` arrows move selection by 1, PgUp/PgDn by 10, Home/End jump to ends; selection and offset are clamped to the filtered list each frame
- `TUI-R07` while searching, Enter confirms, Escape clears and exits, Backspace edits, other runes append; Ctrl+C still quits
- `TUI-R08` Enter terminates the selected process via gopsutil Terminate (SIGTERM on unix) with no confirmation
- `TUI-R09` footer shows key hints; while searching it becomes the Search prompt; with -v it appends collect duration and visible/total counts
- `TUI-R10` tokenizeCmd splits on quotes, flags (-x/--x including =val), paths (/,.,~), spaces and plain args, capped at 40 tokens; first non-space token becomes kind exe
- `TUI-R11` -i sets the refresh interval (default 1s); -sort sets initial key (cpu default); -v/-vv/-vvv stack verbosity
- `TUI-R12` usage text prints binary name, version and key help; flag parse errors exit 2 via flag package, run errors print "vytop:" and exit 1
- `TUI-R13` ESC outside search clears the active filter
- `TUI-R14` resize events call s.Sync() to repaint at the new size

**Stories:**
- `TUI-UC01` [P1] Operator watches the full dashboard repaint every interval (TUI-R01, TUI-R02, TUI-R03, TUI-R09, TUI-R14)
  - Given a snapshot, when draw runs, then all sections render within screen bounds
  - Given a tiny terminal, when draw runs, then only the too-small notice shows
- `TUI-UC02` [P1] Operator navigates, sorts, reverses and quits with keys (TUI-R05, TUI-R06, TUI-R11, TUI-R12)
  - Given a list and a keypress, when handleKey runs, then selection/sort/reverse update or quit is requested
- `TUI-UC03` [P1] Operator filters processes live with the search prompt (TUI-R07, TUI-R13)
  - Given searching mode, when runes arrive, then the query edits until Enter/Escape ends it
- `TUI-UC04` [P2] Operator kills the highlighted process (TUI-R08)
  - Given a selected row, when Enter is pressed, then Terminate is called on that pid
- `TUI-UC05` [P2] Operator reads colored command lines like htop (TUI-R04, TUI-R10)
  - Given a cmdline with flags/quotes/paths, when tokenizeCmd runs, then tokens carry the right kinds and the first non-space is exe

## Non-functional
- `NF01` one refresh per interval with a single gopsutil pass per metric; partial failures still render a frame

## Assumptions (assumed, not confirmed)
- `A01` first network interface counters are used for RX/TX rates
- `A02` Enter sends SIGTERM-like termination (gopsutil Terminate) with no confirmation

## Constraints
- na: single-binary TUI tool, no infra

## Technical plan
- **language**: Go (module vytop); tcell v2 for the screen, gopsutil v4 for metrics
- **layout**: single package main: collect.go (sampling), render.go (draw), util.go (format/tokenize), main.go (loop/keys)
- `D01` collector keeps *process.Process objects between ticks so CPUPercent yields per-interval deltas
- `D02` drawing writes runes directly via tcell SetContent — no widget tree; clipping is free

## Data model
- **snapshot**: host, uptime, load, ntasks, cpus, memPct, memUsed, swapPct, swapUsed, disks, rxBps, txBps, topMem, procs, collected
- **diskInfo**: dev, pct, used, total
- **procInfo**: pid, user, cpu, mem, rss, swap, cmd
- **memItem**: name, rss, swap
- **uiState**: sortKey, reverse, search, searching, offset, selected
- **collector**: prevRx, prevTx, prevT, procs
- **cmdToken**: text, kind

## Contracts
- Contract `sampling` [job] collect -> tui (C, O, L, -, R, 0, 1, ,,  , C, O, L, -, R, 0, 2, ,,  , C, O, L, -, R, 0, 3, ,,  , C, O, L, -, R, 0, 4)
  - idempotency: each frame replaces the previous snapshot wholesale
  - on_failure: per-metric errors tolerated; frame renders with zero values
- Contract `proc-kill` [job] tui -> external OS processes (T, U, I, -, R, 0, 8, ,,  , A, 0, 2)
  - idempotency: Terminating an already-dead pid is a no-op
  - on_failure: error ignored; the row simply stays until the process exits

## Tasks (dependency order; MVP = P1)
- [x] `T01` Metrics collector + snapshot (COL-UC01, P1) **MVP**
- [x] `T02` Process table data: user/cmd/topMem (COL-UC02, P1) **MVP** after T01
- [x] `T03` Sort/filter pipeline (COL-UC04, P1) **MVP** after T02
- [x] `T04` Top-mem aggregation (COL-UC03, P2) after T02
- [x] `T05` Frame renderer + cmd tokenizer (TUI-UC01, P1) **MVP** after T01
- [x] `T06` Key handling: nav/sort/search/quit (TUI-UC02, P1) **MVP** after T03, T05
- [x] `T07` Kill selected process (TUI-UC04, P2) after T06
- [ ] `T08` Coverage gaps: TUI paths via tcell simulation screen (TUI-UC03, P1) **MVP** after T06
- [ ] `T09` Coverage gaps: collector state (delta priming, stale PIDs, user/cmd fallbacks, disks, ntasks) (TUI-UC05, P2) after T01

---
Gate status: OK
