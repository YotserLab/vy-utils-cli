# Spec (generated; do not edit)

**vyvtt converts WebVTT subtitle files to other formats (srt, txt, ass, sbv, ttml, vtt, json, csv) for scripting and media tooling.**  (size S)

**Users:** operator: developer or media user converting subtitle files in a terminal or pipeline

**Scope:** parse WebVTT files (files, globs or stdin) into cues; encode cues into srt, txt, ass, sbv, ttml, vtt, json and csv; multi-input and multi-format output with glob expansion and derived file names

**Out of scope:** parsing formats other than WebVTT (srt, ass etc. are output-only); editing, shifting or merging cues; no subtitle synchronization; GUI, network, or library API (CLI only)

## subtitle (SUB) - Parsing WebVTT into cues and encoding cues into each supported output format.
- **Cue**: id, start, end, settings, lines
- `SUB-R01` Input must begin with a WEBVTT signature line after BOM/CRLF normalization, otherwise ErrNotWebVTT is returned
- `SUB-R02` NOTE, STYLE and REGION blocks and any block without a '-->' timing line are skipped silently
- `SUB-R03` The cue ID is all lines before the timing line; settings are the text after the end timestamp
- `SUB-R04` Timestamps accept MM:SS.mmm or HH:MM:SS.mmm; anything else is a parse error
- `SUB-R05` Plain-text output strips WebVTT inline tags and decodes HTML entities
- `SUB-R06` Canonical formats are srt, txt, ass, sbv, ttml, vtt, json, csv; aliases map ssa->ass, subrip->srt, dfxp->ttml, webvtt->vtt, text/plain->txt
- `SUB-R07` The txt encoder drops empty lines and dedupes consecutive identical lines
- `SUB-R08` Timestamp rendering is per-format: SRT/TTML/JSON use comma or dot millis, ASS uses centiseconds, SBV uses unpadded hours
- `SUB-R09` Encoding an unknown format fails listing the supported formats
- `SUB-R10` VTT round-trip preserves cue ID, settings and raw lines verbatim

**Stories:**
- `SUB-UC01` [P1] Operator converts a .vtt file into .srt (SUB-R01, SUB-R05, SUB-R08)
  - Given a valid WEBVTT file with 3 cues, when encoded to srt, then numbered cues with HH:MM:SS,mmm timings and tag-free lines are produced
- `SUB-UC03` [P1] Operator feeds a VTT containing metadata and comment blocks (SUB-R02, SUB-R03)
  - Given NOTE/STYLE/REGION and header lines, when parsed, then only timed cue blocks produce Cue values
- `SUB-UC02` [P2] Operator converts to a machine-readable format (SUB-R06, SUB-R08)
  - Given cues with mixed tags/entities, when encoded to json or csv, then text fields are plain and timings are HH:MM:SS.mmm plus start_ms/end_ms
- `SUB-UC04` [P3] Operator runs the file through the vtt encoder (SUB-R10)
  - Given parsed cues with IDs and settings, when encoded to vtt, then IDs, settings and lines reappear verbatim

## cli (CLI) - Command-line surface: format resolution, input expansion, output naming, exit codes.
- **ConversionJob**: inputs, formats, out, to_stdout
- States ConversionJob: parsed -> converted | failed(partial)
- `CLI-R01` No arguments prints the version header plus usage and exits 0; -version prints the version line; -formats lists formats and aliases
- `CLI-R02` Without -to, the format is inferred from the -o extension, falling back to srt; an unknown extension is an error suggesting -to; 'all' expands to every format
- `CLI-R03` -stdout requires exactly one output format
- `CLI-R04` With no input arguments the tool reads stdin ('-'); glob patterns not matching literal files are expanded sorted, and a pattern with zero matches is an error
- `CLI-R05` A failing input does not abort the batch; remaining inputs are processed and the exit code is 1 with a failure count
- `CLI-R06` A single result with -o writes that exact file; multiple results write <dir>/<basename>.<format-ext> (creating -o as a directory); stdin input without -stdout or -o file is an error
- `CLI-R07` -v/-vv/-vvv stack to verbosity levels and gate logf output on stderr
- `CLI-R08` Flag parse errors exit 2; -h exits 0; operational errors print 'vyvtt: <err>' on stderr

**Stories:**
- `CLI-UC01` [P1] Operator converts one file with default settings (CLI-R02, CLI-R06)
  - Given subs.vtt, when `vyvtt subs.vtt`, then subs.srt is written next to the input
- `CLI-UC02` [P2] Operator converts a batch to several formats (CLI-R04, CLI-R05, CLI-R06)
  - Given *.vtt matching 3 files and -to srt,txt -o out/, when run, then 6 outputs are written; if one input fails, the others still convert and exit is 1
- `CLI-UC03` [P2] Operator pipes a subtitle through stdin (CLI-R04, CLI-R03, CLI-R06)
  - Given `cat a.vtt | vyvtt -to json -stdout`, when run, then JSON lands on stdout; when -stdout has two formats, then an error is returned
- `CLI-UC04` [P3] Operator explores the tool (CLI-R01, CLI-R08)
  - Given no args, when run, then header+usage exit 0; given a bad flag, then exit 2

## Non-functional
- `NF01` single static Go binary; no external dependencies beyond the stdlib

## Assumptions (assumed, not confirmed)
- `A01` output overwrites existing files silently (0644); no confirmation asked
- `A02` cue ordering from the file is preserved verbatim (no re-sorting or overlap fixes)

## Constraints
- **stack**: Go module vyvtt; internal/subtitle holds parsing/encoding

## Technical plan
- **language**: Go (module vyvtt), stdlib only
- **layout**: main.go CLI surface; internal/subtitle = parser + per-format encoders
- `D01` Encoders are a map[string]encoder keyed by canonical name, with an alias table — adding a format is one entry plus one function
- `D02` I/O lives in main.go so internal/subtitle stays pure and fully testable

## Data model
- **Cue**: id: string, start: time.Duration, end: time.Duration, settings: string, lines: []string
- **ConversionJob**: inputs: []string, formats: []string, out: string, to_stdout: bool

## Contracts
- Contract `stdin-stdout`: input '-' reads stdin; -stdout writes one format to stdout -> CLI-R03, CLI-R04, CLI-R06
- Contract `filesystem` [job] cli -> external media tools (C, L, I, -, R, 0, 5, ,,  , C, L, I, -, R, 0, 6)
  - idempotency: re-running rewrites the same output files
  - on_failure: per-input failure logged; batch continues, exit 1

## Tasks (dependency order; MVP = P1)
- [x] `T01` WebVTT parser (SUB-UC03, P1) **MVP**
- [x] `T02` Encoders + format registry (SUB-UC01, P1) **MVP** after T01
- [x] `T03` txt dedupe + vtt round-trip (SUB-UC04, P3) after T02
- [x] `T04` CLI surface: flags, formats, inputs, emit (CLI-UC01, P1) **MVP** after T02
- [x] `T05` Machine-readable outputs (SUB-UC02, P2) after T02
- [x] `T06` Batch glob + stdin pipeline (CLI-UC02, P2) after T04
- [ ] `T07` Coverage gaps: exit-2 flag errors, partial-failure exit (setup, -) after T04
- [x] `T08` stdin pipeline (CLI-UC03, P2) after T04
- [x] `T09` Discoverability: header, version, formats, exit codes (CLI-UC04, P3) after T04
- [x] `T10` Converge CLI-R07: verbosity levels (setup, -)

---
Gate status: OK
