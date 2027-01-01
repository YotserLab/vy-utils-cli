package subtitle

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

// encoder renders cues into a byte document.
type encoder func([]Cue) ([]byte, error)

// encoders maps canonical format names to encoders.
var encoders = map[string]encoder{
	"srt":  encodeSRT,
	"txt":  encodeTXT,
	"ass":  encodeASS,
	"sbv":  encodeSBV,
	"ttml": encodeTTML,
	"vtt":  encodeVTT,
	"json": encodeJSON,
	"csv":  encodeCSV,
}

// aliases maps alternative names/file extensions to canonical formats.
var aliases = map[string]string{
	"ssa":     "ass",
	"subrip":  "srt",
	"dfxp":    "ttml",
	"webvtt":  "vtt",
	"text":    "txt",
	"plain":   "txt",
	"sbv.txt": "sbv",
}

// NormalizeFormat resolves a name or extension (with or without dot) to a
// canonical format name. SUB-R06
func NormalizeFormat(name string) (string, bool) {
	n := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(name, ".")))
	if _, ok := encoders[n]; ok {
		return n, true
	}
	if canonical, ok := aliases[n]; ok {
		return canonical, true
	}
	return "", false
}

// FormatExtension returns the conventional file extension for a format.
func FormatExtension(format string) string {
	if canonical, ok := NormalizeFormat(format); ok {
		format = canonical
	}
	switch format {
	case "ass":
		return ".ass"
	default:
		return "." + format
	}
}

// Formats lists supported canonical format names, sorted.
func Formats() []string {
	out := make([]string, 0, len(encoders))
	for k := range encoders {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Encode renders cues in the requested format (aliases accepted). SUB-R09
func Encode(cues []Cue, format string) ([]byte, error) {
	canonical, ok := NormalizeFormat(format)
	if !ok {
		return nil, fmt.Errorf("unsupported format %q (supported: %s)", format, strings.Join(Formats(), ", "))
	}
	return encoders[canonical](cues)
}

// ts formats a duration as HH:MM:SS<sep>mmm.
func ts(d time.Duration, sep byte) string { // SUB-R08
	ms := d.Milliseconds()
	h := ms / 3600000
	m := (ms % 3600000) / 60000
	s := (ms % 60000) / 1000
	return fmt.Sprintf("%02d:%02d:%02d%c%03d", h, m, s, sep, ms%1000)
}

// tsSBV formats a duration as H:MM:SS.mmm (SubViewer style, unpadded hours).
func tsSBV(d time.Duration) string { // SUB-R08
	ms := d.Milliseconds()
	return fmt.Sprintf("%d:%02d:%02d.%03d", ms/3600000, (ms%3600000)/60000, (ms%60000)/1000, ms%1000)
}

// tsASS formats a duration as H:MM:SS.cc (ASS centiseconds).
func tsASS(d time.Duration) string { // SUB-R08
	ms := d.Milliseconds()
	return fmt.Sprintf("%d:%02d:%02d.%02d", ms/3600000, (ms%3600000)/60000, (ms%60000)/1000, (ms%1000)/10)
}

func encodeSRT(cues []Cue) ([]byte, error) {
	var b strings.Builder
	for i, c := range cues {
		fmt.Fprintf(&b, "%d\n%s --> %s\n", i+1, ts(c.Start, ','), ts(c.End, ','))
		for _, l := range plainLines(c.Lines) {
			b.WriteString(l)
			b.WriteByte('\n')
		}
		b.WriteByte('\n')
	}
	return []byte(b.String()), nil
}

func encodeTXT(cues []Cue) ([]byte, error) { // SUB-R07
	var out []string
	prev := ""
	for _, c := range cues {
		for _, l := range plainLines(c.Lines) {
			l = strings.TrimSpace(l)
			if l == "" {
				continue
			}
			if l == prev {
				continue
			}
			out = append(out, l)
			prev = l
		}
	}
	return []byte(strings.Join(out, "\n") + "\n"), nil
}

const assHeader = `[Script Info]
Title: Converted subtitles
ScriptType: v4.00+
WrapStyle: 0
ScaledBorderAndShadow: yes
YCbCr Matrix: None

[V4+ Styles]
Format: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, OutlineColour, BackColour, Bold, Italic, Underline, StrikeOut, ScaleX, ScaleY, Spacing, Angle, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, Encoding
Style: Default,Arial,16,&H00FFFFFF,&H000000FF,&H00000000,&H00000000,0,0,0,0,100,100,0,0,1,1,0,2,10,10,10,1

[Events]
Format: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text
`

func encodeASS(cues []Cue) ([]byte, error) {
	var b strings.Builder
	b.WriteString(assHeader)
	for _, c := range cues {
		text := strings.Join(plainLines(c.Lines), `\N`)
		fmt.Fprintf(&b, "Dialogue: 0,%s,%s,Default,,0,0,0,,%s\n", tsASS(c.Start), tsASS(c.End), text)
	}
	return []byte(b.String()), nil
}

func encodeSBV(cues []Cue) ([]byte, error) {
	blocks := make([]string, len(cues))
	for i, c := range cues {
		blocks[i] = fmt.Sprintf("%s,%s\n%s", tsSBV(c.Start), tsSBV(c.End), strings.Join(plainLines(c.Lines), "\n"))
	}
	return []byte(strings.Join(blocks, "\n\n") + "\n"), nil
}

func xmlEscape(s string) string {
	var b strings.Builder
	xml.EscapeText(&b, []byte(s))
	return b.String()
}

func encodeTTML(cues []Cue) ([]byte, error) {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	b.WriteString(`<tt xmlns="http://www.w3.org/ns/ttml">` + "\n<body>\n<div>\n")
	for _, c := range cues {
		lines := plainLines(c.Lines)
		escaped := make([]string, len(lines))
		for i, l := range lines {
			escaped[i] = xmlEscape(l)
		}
		fmt.Fprintf(&b, `<p begin="%s" end="%s">%s</p>`+"\n",
			ts(c.Start, '.'), ts(c.End, '.'), strings.Join(escaped, "<br/>"))
	}
	b.WriteString("</div>\n</body>\n</tt>\n")
	return []byte(b.String()), nil
}

func encodeVTT(cues []Cue) ([]byte, error) { // SUB-R10
	var b strings.Builder
	b.WriteString("WEBVTT\n\n")
	for _, c := range cues {
		if c.ID != "" {
			b.WriteString(c.ID)
			b.WriteByte('\n')
		}
		fmt.Fprintf(&b, "%s --> %s", ts(c.Start, '.'), ts(c.End, '.'))
		if c.Settings != "" {
			b.WriteByte(' ')
			b.WriteString(c.Settings)
		}
		b.WriteByte('\n')
		for _, l := range c.Lines {
			b.WriteString(l)
			b.WriteByte('\n')
		}
		b.WriteByte('\n')
	}
	return []byte(b.String()), nil
}

type jsonCue struct {
	Index   int      `json:"index"`
	ID      string   `json:"id,omitempty"`
	Start   string   `json:"start"`
	End     string   `json:"end"`
	StartMS int64    `json:"start_ms"`
	EndMS   int64    `json:"end_ms"`
	Text    []string `json:"text"`
}

func encodeJSON(cues []Cue) ([]byte, error) {
	out := make([]jsonCue, len(cues))
	for i, c := range cues {
		out[i] = jsonCue{
			Index:   i + 1,
			ID:      c.ID,
			Start:   ts(c.Start, '.'),
			End:     ts(c.End, '.'),
			StartMS: c.Start.Milliseconds(),
			EndMS:   c.End.Milliseconds(),
			Text:    plainLines(c.Lines),
		}
	}
	b, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

func encodeCSV(cues []Cue) ([]byte, error) {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	if err := w.Write([]string{"index", "start", "end", "text"}); err != nil {
		return nil, err
	}
	for i, c := range cues {
		row := []string{
			strconv.Itoa(i + 1),
			ts(c.Start, '.'),
			ts(c.End, '.'),
			strings.Join(plainLines(c.Lines), "\n"),
		}
		if err := w.Write(row); err != nil {
			return nil, err
		}
	}
	w.Flush()
	return buf.Bytes(), w.Error()
}
