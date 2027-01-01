// Package subtitle parses WebVTT files and encodes cues into other
// subtitle/transcript formats.
package subtitle

import (
	"errors"
	"fmt"
	"html"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Cue is a single timed caption block.
type Cue struct {
	ID       string
	Start    time.Duration
	End      time.Duration
	Settings string
	Lines    []string
}

// ErrNotWebVTT is returned when the input lacks a WEBVTT signature.
var ErrNotWebVTT = errors.New("input is not a WebVTT file (missing WEBVTT header)")

var (
	timestampRe = regexp.MustCompile(`^(\d{2,}:)?\d{1,2}:\d{2}\.\d{3}$`)
	tagRe       = regexp.MustCompile(`<[^>]*>`)
)

// ParseVTT parses a WebVTT document into cues, skipping NOTE, STYLE and
// REGION blocks plus file-level metadata headers. SUB-R01, SUB-R02
func ParseVTT(data []byte) ([]Cue, error) {
	text := strings.TrimPrefix(string(data), "\ufeff")
	text = strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(text)

	header, rest, _ := strings.Cut(text, "\n")
	if !isWebVTTHeader(strings.TrimSpace(header)) {
		return nil, ErrNotWebVTT
	}

	var cues []Cue
	for _, block := range splitBlocks(rest) {
		cue, ok, err := parseBlock(block)
		if err != nil {
			return nil, err
		}
		if ok {
			cues = append(cues, cue)
		}
	}
	return cues, nil
}

func isWebVTTHeader(line string) bool {
	return line == "WEBVTT" ||
		strings.HasPrefix(line, "WEBVTT ") ||
		strings.HasPrefix(line, "WEBVTT\t")
}

// splitBlocks groups non-empty lines separated by blank lines.
func splitBlocks(body string) [][]string {
	var blocks [][]string
	var block []string
	flush := func() {
		if len(block) > 0 {
			blocks = append(blocks, block)
			block = nil
		}
	}
	for _, line := range strings.Split(body, "\n") {
		if strings.TrimSpace(line) == "" {
			flush()
			continue
		}
		block = append(block, line)
	}
	flush()
	return blocks
}

var blockKeywords = []string{"NOTE", "STYLE", "REGION"}

func isSkippableBlock(line string) bool {
	for _, kw := range blockKeywords {
		if line == kw || strings.HasPrefix(line, kw+" ") || strings.HasPrefix(line, kw+"\t") {
			return true
		}
	}
	return false
}

func parseBlock(lines []string) (Cue, bool, error) { // SUB-R02, SUB-R03
	if len(lines) == 0 || isSkippableBlock(lines[0]) {
		return Cue{}, false, nil
	}

	idx := indexOfTiming(lines)
	if idx < 0 {
		// Metadata or unknown block without timings: skip.
		return Cue{}, false, nil
	}

	timing := lines[idx]
	parts := strings.SplitN(timing, "-->", 2)
	if len(parts) != 2 {
		return Cue{}, false, fmt.Errorf("malformed timing line %q", timing)
	}

	start, err := parseTimestamp(parts[0])
	if err != nil {
		return Cue{}, false, err
	}

	right := strings.TrimSpace(parts[1])
	endTok, settings := cutTiming(right)
	end, err := parseTimestamp(endTok)
	if err != nil {
		return Cue{}, false, err
	}

	return Cue{
		ID:       strings.Join(lines[:idx], "\n"),
		Start:    start,
		End:      end,
		Settings: settings,
		Lines:    append([]string(nil), lines[idx+1:]...),
	}, true, nil
}

func indexOfTiming(lines []string) int {
	for i, l := range lines {
		if strings.Contains(l, "-->") {
			return i
		}
	}
	return -1
}

// cutTiming splits "end settings..." into the end token and settings text.
func cutTiming(s string) (end, settings string) {
	fields := strings.Fields(s)
	if len(fields) == 0 {
		return "", ""
	}
	return fields[0], strings.TrimSpace(strings.TrimPrefix(s, fields[0]))
}

func parseTimestamp(s string) (time.Duration, error) { // SUB-R04
	s = strings.TrimSpace(s)
	if !timestampRe.MatchString(s) {
		return 0, fmt.Errorf("invalid timestamp %q", s)
	}
	segs := strings.Split(s, ":")
	secPart := segs[len(segs)-1]
	sec, ms, _ := strings.Cut(secPart, ".")

	atoi := func(x string) int64 {
		n, _ := strconv.Atoi(x)
		return int64(n)
	}
	var hours int64
	if len(segs) == 3 {
		hours = atoi(segs[0])
	}
	return time.Duration(hours)*time.Hour +
		time.Duration(atoi(segs[len(segs)-2]))*time.Minute +
		time.Duration(atoi(sec))*time.Second +
		time.Duration(atoi(ms))*time.Millisecond, nil
}

// plainLines strips WebVTT tags (voice, class, inline timestamps) and
// decodes HTML entities from cue payload lines.
func plainLines(lines []string) []string { // SUB-R05
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = html.UnescapeString(tagRe.ReplaceAllString(l, ""))
	}
	return out
}
