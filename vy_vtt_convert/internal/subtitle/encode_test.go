package subtitle

import (
	"encoding/csv"
	"encoding/json"
	"encoding/xml"
	"strings"
	"testing"
)

func mustParse(t *testing.T, data string) []Cue {
	t.Helper()
	cues, err := ParseVTT([]byte(data))
	if err != nil {
		t.Fatalf("ParseVTT: %v", err)
	}
	return cues
}

func mustEncode(t *testing.T, cues []Cue, format string) string {
	t.Helper()
	b, err := Encode(cues, format)
	if err != nil {
		t.Fatalf("Encode(%s): %v", format, err)
	}
	return string(b)
}

func TestEncodeSRT(t *testing.T) { // SUB-R05, SUB-R08
	got := mustEncode(t, mustParse(t, sampleVTT), "srt")
	want := `1
00:00:01,000 --> 00:00:04,250
Hello & welcome

2
00:00:05,500 --> 00:00:07,000
Second cue
second line

3
00:01:02,000 --> 01:00:03,500
Third cue

`
	if got != want {
		t.Errorf("SRT output mismatch\ngot:\n%s\nwant:\n%s", got, want)
	}
}

func TestEncodeTXTDedupesConsecutiveLines(t *testing.T) { // SUB-R07
	vtt := `WEBVTT

00:00:01.000 --> 00:00:02.000
rolling text

00:00:02.000 --> 00:00:03.000
rolling text
new text
`
	got := mustEncode(t, mustParse(t, vtt), "txt")
	if got != "rolling text\nnew text\n" {
		t.Errorf("txt = %q", got)
	}
}

func TestEncodeASS(t *testing.T) { // SUB-R08
	got := mustEncode(t, mustParse(t, sampleVTT), "ass")
	for _, want := range []string{
		"[Script Info]",
		"[V4+ Styles]",
		"[Events]",
		"Dialogue: 0,0:00:01.00,0:00:04.25,Default,,0,0,0,,Hello & welcome",
		`Dialogue: 0,0:00:05.50,0:00:07.00,Default,,0,0,0,,Second cue\Nsecond line`,
		"Dialogue: 0,0:01:02.00,1:00:03.50,Default,,0,0,0,,Third cue",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("ASS output missing %q\ngot:\n%s", want, got)
		}
	}
}

func TestEncodeSSAAlias(t *testing.T) { // SUB-R06
	if _, err := Encode(mustParse(t, sampleVTT), "ssa"); err != nil {
		t.Errorf("ssa alias should encode: %v", err)
	}
}

func TestEncodeSBV(t *testing.T) { // SUB-R08
	got := mustEncode(t, mustParse(t, sampleVTT), "sbv")
	want := `0:00:01.000,0:00:04.250
Hello & welcome

0:00:05.500,0:00:07.000
Second cue
second line

0:01:02.000,1:00:03.500
Third cue
`
	if got != want {
		t.Errorf("SBV mismatch\ngot:\n%s\nwant:\n%s", got, want)
	}
}

func TestEncodeTTML(t *testing.T) { // SUB-R05, SUB-R08
	got := mustEncode(t, mustParse(t, sampleVTT), "ttml")
	var doc struct {
		XMLName xml.Name `xml:"tt"`
		Ps      []struct {
			Begin string `xml:"begin,attr"`
			End   string `xml:"end,attr"`
			Text  string `xml:",innerxml"`
		} `xml:"body>div>p"`
	}
	if err := xml.Unmarshal([]byte(got), &doc); err != nil {
		t.Fatalf("TTML is not valid XML: %v\n%s", err, got)
	}
	if len(doc.Ps) != 3 {
		t.Fatalf("expected 3 <p>, got %d", len(doc.Ps))
	}
	if doc.Ps[0].Begin != "00:00:01.000" || doc.Ps[0].End != "00:00:04.250" {
		t.Errorf("bad p[0] timing: %+v", doc.Ps[0])
	}
	if !strings.Contains(doc.Ps[0].Text, "Hello &amp; welcome") {
		t.Errorf("p[0] text not escaped: %q", doc.Ps[0].Text)
	}
	if _, err := Encode(mustParse(t, sampleVTT), "dfxp"); err != nil {
		t.Errorf("dfxp alias should encode: %v", err)
	}
}

func TestEncodeJSON(t *testing.T) { // SUB-R08
	got := mustEncode(t, mustParse(t, sampleVTT), "json")
	var doc []struct {
		Index   int      `json:"index"`
		ID      string   `json:"id"`
		Start   string   `json:"start"`
		End     string   `json:"end"`
		StartMS int64    `json:"start_ms"`
		EndMS   int64    `json:"end_ms"`
		Text    []string `json:"text"`
	}
	if err := json.Unmarshal([]byte(got), &doc); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if len(doc) != 3 {
		t.Fatalf("expected 3 entries, got %d", len(doc))
	}
	if doc[0].ID != "cue-1" || doc[0].StartMS != 1000 || doc[0].EndMS != 4250 {
		t.Errorf("bad first entry: %+v", doc[0])
	}
	if doc[0].Text[0] != "Hello & welcome" {
		t.Errorf("text not plain: %q", doc[0].Text[0])
	}
}

func TestEncodeCSV(t *testing.T) { // SUB-R05, SUB-R08
	got := mustEncode(t, mustParse(t, sampleVTT), "csv")
	rows, err := csv.NewReader(strings.NewReader(got)).ReadAll()
	if err != nil {
		t.Fatalf("invalid CSV: %v", err)
	}
	if len(rows) != 4 {
		t.Fatalf("expected header + 3 rows, got %d", len(rows))
	}
	if rows[0][0] != "index" {
		t.Errorf("header = %v", rows[0])
	}
	if rows[1][1] != "00:00:01.000" || rows[1][3] != "Hello & welcome" {
		t.Errorf("row1 = %v", rows[1])
	}
	if rows[2][3] != "Second cue\nsecond line" {
		t.Errorf("row2 text = %q", rows[2][3])
	}
}

func TestEncodeVTTRoundTrip(t *testing.T) { // SUB-R10
	src := mustParse(t, sampleVTT)
	out := mustEncode(t, src, "vtt")
	if !strings.HasPrefix(out, "WEBVTT") {
		t.Errorf("vtt output must start with WEBVTT, got:\n%s", out)
	}
	back, err := ParseVTT([]byte(out))
	if err != nil {
		t.Fatalf("re-parse: %v", err)
	}
	if len(back) != len(src) {
		t.Fatalf("round-trip cue count: %d != %d", len(back), len(src))
	}
	for i := range src {
		if back[i].ID != src[i].ID || back[i].Start != src[i].Start ||
			back[i].End != src[i].End || back[i].Settings != src[i].Settings ||
			strings.Join(back[i].Lines, "\n") != strings.Join(src[i].Lines, "\n") {
			t.Errorf("cue %d differs after round-trip", i)
		}
	}
}

func TestEncodeUnknownFormat(t *testing.T) { // SUB-R09
	if _, err := Encode(nil, "nope"); err == nil {
		t.Error("expected error for unknown format")
	}
}

func TestNormalizeFormat(t *testing.T) { // SUB-R06
	for name, want := range map[string]string{
		"SRT": "srt", ".srt": "srt", "dfxp": "ttml", "ssa": "ass", "txt": "txt",
	} {
		got, ok := NormalizeFormat(name)
		if !ok || got != want {
			t.Errorf("NormalizeFormat(%q) = %q,%v want %q,true", name, got, ok, want)
		}
	}
	if _, ok := NormalizeFormat("bogus"); ok {
		t.Error("bogus should not be valid")
	}
}

func TestFormatExtension(t *testing.T) { // SUB-R06
	if FormatExtension("ttml") != ".ttml" {
		t.Errorf("ttml ext = %q", FormatExtension("ttml"))
	}
}
