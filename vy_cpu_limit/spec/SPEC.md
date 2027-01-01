# Spec (generated; do not edit)

**vycpulimit lets desktop users inspect and cap CPU frequency policies (min/max, governor, EPP) via CLI and a tray-aware GUI, cloning the KDE CPU frequency panel.**  (size M)

**Users:** operator: desktop user tuning the power/perf balance of their own machine; may lack sysfs write permission; admin: the same operator after a one-time polkit elevation (helper path)

**Scope:** read CPU frequency policies per domain on Linux (sysfs) and Windows (powercfg); apply min/max/governor/EPP to one CPU or to every domain; CLI: status/set/governors/gui/version with -v/-vv/-vvv verbosity; Fyne GUI with system tray; one polkit prompt per GUI session

**Out of scope:** persistence across reboot: sysfs values are kernel state, there is no config file; per-CPU frequencies inside a shared related_cpus domain (kernel constraint); undervolting, turbo/boost toggles, temperature or fan control; AppIndicator/Ayatana trays (only StatusNotifierWatcher is supported)

## policy (POL) - Discovery and representation of CPU frequency policy domains per platform.
- **Policy**: cpu, related, driver, governor, governors, min, max, cur, hw_min, hw_max, epp, epps, unit, writable
- **Request**: min, max, governor, epp
- `POL-R01` Policy domains are built by scanning cpuN/cpufreq dirs; CPUs sharing identical related_cpus collapse into one deduplicated domain
- `POL-R02` related_cpus is parsed as a Linux cpulist ('0-3,8' expands to 0,1,2,3,8); an empty or missing list falls back to the CPU itself
- `POL-R03` Sysfs kHz values are exposed in MHz (v/1000 truncated); sysfs writes convert MHz back to kHz (v*1000)
- `POL-R04` Missing or unreadable sysfs fields surface as empty string or -1, never as errors
- `POL-R05` Cur prefers scaling_cur_freq and falls back to cpuinfo_cur_freq
- `POL-R06` Writable reflects W_OK access on scaling_min_freq
- `POL-R07` When no cpufreq policy exists, Policies() fails with an error suggesting a missing driver (intel_pstate/acpi-cpufreq)
- `POL-R08` Apply(cpu<0) targets every domain; Apply(cpu=N) targets the single domain containing N
- `POL-R09` Apply to a CPU that belongs to no domain fails with 'no such cpufreq policy'
- `POL-R10` A failure on one domain does not abort Apply; remaining domains are still attempted and all errors are joined
- `POL-R11` Policies() returns domains ordered by representative (lowest) CPU
- `POL-R12` On Windows limits are percentages written to PROCTHROTTLEMIN/MAX of the current scheme, for both AC and DC
- `POL-R13` On Windows governors are power-scheme display names resolved to GUIDs via powercfg /list; an unknown name is rejected
- `POL-R14` On Windows cpu>0 is rejected (throttling is system-wide) and Apply ends by reactivating SCHEME_CURRENT
- `POL-R15` Platforms without a real backend return ErrUnsupported

**Stories:**
- `POL-UC01` [P1] Operator lists the current policy of every domain to see limits, governor and live frequency (POL-R01, POL-R03, POL-R04, POL-R05, POL-R11)
  - Given Linux with intel_pstate and domains cpu0-3 plus cpu4, when `vycpulimit status`, then exactly two rows are printed, ordered cpu0-3 then cpu4, each with governor, cur, min, max, epp and driver
- `POL-UC02` [P2] Operator queries or sets a CPU that shares a domain with siblings (POL-R01, POL-R02, POL-R08, POL-R09)
  - Given related_cpus '0-3', when `vycpulimit status -cpu 2`, then the cpu0-3 domain is returned; when `status -cpu 9` on a 8-CPU box, then an error is returned
- `POL-UC03` [P2] Windows operator reads and caps processor state (POL-R12, POL-R13, POL-R14)
  - Given Windows, when `vycpulimit status`, then one domain in percent units is shown; when `set -min 20 -max 80`, then PROCTHROTTLEMIN/MAX are set on AC and DC
- `POL-UC04` [P3] User on an unsupported OS gets a clear error instead of a crash (POL-R15)
  - Given macOS, when any command needs the provider, then ErrUnsupported is returned

## limits (LIM) - Validation and safe write ordering when applying min/max/governor/EPP to a policy domain.
- **Request**: min, max, governor, epp
- `LIM-R01` Governor is written first, then EPP, then limits, because a governor switch may reset min/max
- `LIM-R02` A request with only Min above the current Max is rejected with a 'set -max too' hint
- `LIM-R03` A request with only Max below the current Min is rejected with a 'set -min too' hint
- `LIM-R04` Min above Max is rejected, and limits outside cpuinfo_min/max are rejected with the hardware range in the error
- `LIM-R05` When both limits are set and the new Min exceeds the current Max, Max is written before Min; otherwise Min first — so min<=max holds at every intermediate write
- `LIM-R06` Nil Request fields leave the corresponding sysfs file untouched
- `LIM-R07` On Windows the percentage is clamped: min to [0,100], max to [5,100]
- `LIM-R08` A backend Apply with all fields nil is a no-op for limits (CLI rejects empty sets earlier)

**Stories:**
- `LIM-UC01` [P1] Operator raises the minimum above the current maximum in a single set (LIM-R05, LIM-R06)
  - Given a domain at 400-2400 MHz, when `set -cpu 0 -min 3000 -max 4000`, then scaling_max_freq is written before scaling_min_freq so sysfs never sees min>max
- `LIM-UC02` [P1] Operator sets only one side in a way that would cross the other limit (LIM-R02, LIM-R03)
  - Given max 2400 MHz, when `set -min 3000` alone, then an error asks for -max; given min 800 MHz, when `set -max 400` alone, then an error asks for -min
- `LIM-UC03` [P2] Operator mixes governor, EPP and limits in one set (LIM-R01, LIM-R06)
  - Given any domain, when `set -governor performance -epp performance -min 400 -max 3900`, then the writes happen in governor, EPP, limits order
- `LIM-UC04` [P2] Operator asks for limits beyond hardware (LIM-R04)
  - Given cpuinfo range 400-4200 MHz, when `set -min 100`, then an error reports the [400, 4200] range

## app (APP) - CLI surface, Fyne GUI cards, system tray and the pkexec-elevated helper that powers non-root applies.
- **Helper**: protocol, idle_timeout
- **TrayItem**: icon, menu
- **Watcher**: bus_name, object_path, interface
- States Helper: absent -> ready -> dead (stdin EOF or 10min idle)
- States Watcher: probing -> present | absent
- `APP-R01` With no arguments the tool prints the header (name, version, OS) plus usage and exits 0; version/-version prints only the header
- `APP-R02` -v/-vv/-vvv stack to verbosity 1/2/3 (dbg prints at level); -cpu accepts 'all', empty, or an integer >=0, anything else is an error
- `APP-R03` set requires at least one of -min, -max, -governor, -epp; on success it prints 'applied to X' followed by the target's status
- `APP-R04` status prints one row per domain (cpuN-M when shared) or a JSON array with -json; any command error prints 'vycpulimit: <err>' to stderr and exits 1
- `APP-R05` The GUI shows an All-CPUs card plus one card per domain, each with Min/Max slider+entry+steppers on a scrollable body; checking All-CPUs disables every per-CPU control
- `APP-R06` Apply writes the All-CPUs pair to every domain when checked, else each card's own pair to its domain; card entries that fail integer parsing abort with an error dialog
- `APP-R07` GUI governor/EPP selects are global and are sent only when different from each target domain's current value
- `APP-R08` Each card shows a `cur:` label refreshed every 3s from a fresh Policies() snapshot, never touching sliders or entries
- `APP-R09` Apply tries a direct provider write; when sysfs is not writable it spawns `pkexec vycpulimit helper` once per session, so one polkit prompt covers all later applies
- `APP-R10` The helper prints READY, answers each 'SET cpu=N [min=] [max=] [governor=] [epp=]' line with OK or ERR reason, rejects non-SET lines and bad fields, and exits on stdin EOF or 10 minutes idle
- `APP-R11` SNI registration is tried across bus names x object paths x interface names; a probe of IsStatusNotifierHostRegistered decides close-to-tray vs quit, and no real watcher means no registration attempt
- `APP-R12` The GUI requires an X11 display; an unreachable display surfaces a clean error instead of a GLFW panic
- `APP-R13` The tray menu offers Settings, one Governor quick-switch per available governor (applied to all domains), Refresh and Quit
- `APP-R14` The window title and the bold header show the app name plus version

**Stories:**
- `APP-UC01` [P1] Operator caps all CPUs from the CLI (APP-R02, APP-R03, APP-R04)
  - Given writable sysfs, when `vycpulimit set -min 400 -max 2400`, then every domain is updated and a status table is printed; when `set` with no flags, then an error lists the required flags
- `APP-UC02` [P1] Operator adjusts every CPU in the GUI in one apply (APP-R05, APP-R06, APP-R07, APP-R09)
  - Given the window open with All-CPUs checked, when the user moves the sliders and clicks Apply, then every domain receives the pair and at most one polkit prompt appears for the session
- `APP-UC04` [P1] Non-root apply elevates once per GUI session (APP-R09, APP-R10)
  - Given sysfs not writable, when Apply is clicked twice, then the first spawns the pkexec helper (one prompt) and the second reuses the live helper
- `APP-UC03` [P2] Operator tunes one CPU individually (APP-R05, APP-R06)
  - Given All-CPUs unchecked, when cpu2's card is edited and Apply is clicked, then only cpu2's domain is written
- `APP-UC05` [P2] Window close matches tray availability (APP-R11, APP-R13)
  - Given a real watcher on the session bus, when the window is closed, then it hides to the tray; given no watcher, when closed, then the app exits instead of going zombie
- `APP-UC06` [P3] Script consumes machine-readable status (APP-R04)
  - Given any machine, when `vycpulimit status -json`, then a JSON array of Policy objects is printed

## Non-functional
- `NF01` the GUI is optional: plain `go build` must produce the CLI without CGO or X11/GL headers (build tag gui)
- `NF02` status and set must work on real sysfs with no setup when the user already has write permission

## Assumptions (assumed, not confirmed)
- `A01` governor and EPP are applied from one global select in the GUI even though sysfs allows per-domain values
- `A02` MHz display truncates sysfs kHz via integer division (no rounding)
- `A03` org.x.StatusNotifierWatcher may be owned by a dummy claimant (MATE update-notifier); the app probes the interface, not just the name

## Constraints
- **stack**: Go 1.26+, single binary; GUI build needs CGO + GL/X11 dev headers
- **privilege**: sysfs writes need W_OK; elevation via pkexec only, no daemon
- **gui**: Fyne v2.8, x11 tag only (no wayland)

## Technical plan
- **language**: Go 1.26+ (single module vycpulimit)
- **backend**: sysfs cpufreq (linux.go), powercfg (windows.go), stub (other.go) behind build tags
- **gui**: Fyne v2.8 behind `gui` + `x11` build tags; vendored fyne.io/systray in third_party/
- **build**: Makefile; CLI static (CGO_ENABLED=0), GUI dynamic via local sysroot
- `D01` Provider is a per-OS Strategy chosen at build time (build tags), so the same CLI/GUI works on Linux, Windows and stubs elsewhere
- `D02` fyne.io/systray is vendored in third_party/ to try org.kde and org.x watcher names/paths/interfaces, covering MATE/Xfce sessions
- `D03` No config file: kernel sysfs is the single source of truth and settings do not survive reboot
- `D04` Privilege elevation is a persistent `pkexec vycpulimit helper` child with a one-line pipe protocol, instead of polkit rules or a daemon

## Data model
- **Policy**: cpu: int representative, related: []int, driver: string, governor: string, governors: []string, min: int64 unit, max: int64 unit, cur: int64 unit, hw_min: int64, hw_max: int64, epp: string, epps: []string, unit: MHz|%, writable: bool
- **Request**: min: *int64, max: *int64, governor: *string, epp: *string
- **Helper**: protocol: SET/OK/ERR lines, idle_timeout: 10min
- **TrayItem**: icon: PNG resource, menu: Settings|Governors|Refresh|Quit
- **Watcher**: bus_name: org.kde.*|org.x.*, object_path: /StatusNotifierWatcher|/org/x/StatusNotifierWatcher, interface: org.kde.*|org.x.*

## Contracts
- Contract `cli-stdout`: status table or JSON array; 'applied to X' after set -> APP-R03, APP-R04
- Contract `helper-pipe` [job] app -> pkexec/polkit (elevation) (A, P, P, -, R, 0, 9, ,,  , A, P, P, -, R, 1, 0)
  - idempotency: SET lines are idempotent sysfs writes; repeated requests are safe
  - on_failure: ERR line surfaces to a dialog; dead helper is respawned on next Apply
- Contract `dbus-sni` [event] D-Bus session bus (StatusNotifierWatcher) -> app (A, P, P, -, R, 1, 1, ,,  , A, P, P, -, R, 1, 3)
  - idempotency: re-registration on NameOwnerChanged is safe
  - on_failure: no watcher -> window closes the app instead of hiding

## Tasks (dependency order; MVP = P1)
- [x] `T01` Sysfs provider: domains, policies, units (POL-UC01, P1) **MVP**
- [x] `T02` Apply targeting and per-domain error join (POL-UC02, P2) after T01
- [x] `T03` Safe write order and limit validation (LIM-UC01, P1) **MVP** after T01
- [x] `T04` Windows powercfg provider and platform stubs (POL-UC03, P2) after T01
- [x] `T05` CLI commands, flags, verbosity, helper REPL (APP-UC01, P1) **MVP** after T01, T03
- [x] `T06` Fyne GUI cards, tray and watcher probe (APP-UC02, P1) **MVP** after T05
- [ ] `T07` Tests for CLI flags, parseCPU and helperApply protocol (setup, -) after T05
- [ ] `T08` Tests for watcher probe and GUI apply paths (setup, -) after T06
- [x] `T09` Per-CPU selective apply in the GUI (APP-UC03, P2) after T06
- [x] `T10` pkexec helper session management (APP-UC04, P1) **MVP** after T05
- [x] `T11` Close-to-tray vs quit behavior (APP-UC05, P2) after T06
- [x] `T12` JSON status output (APP-UC06, P3) after T05
- [x] `T13` Reject single-sided crossing requests (LIM-UC02, P1) **MVP** after T01
- [x] `T14` Ordered governor/EPP/limits write (LIM-UC03, P2) after T03
- [x] `T15` Hardware-range limit rejection (LIM-UC04, P2) after T03
- [x] `T16` Unsupported platform error (POL-UC04, P3) after T01
- [ ] `T17` Backend coverage gaps (units, fallbacks, windows mapping) (setup, -) after T04

---
Gate status: OK
