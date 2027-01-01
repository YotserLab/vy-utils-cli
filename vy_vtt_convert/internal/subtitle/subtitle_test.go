package subtitle

import (
	"testing"
	"time"
)

const sampleVTT = `WEBVTT - demo captions

NOTE this block should be skipped
it can span multiple lines

STYLE
::cue { color: lime }

cue-1
00:00:01.000 --> 00:00:04.250 align:start position:10%
<v Speaker>Hello &amp; welcome</v>

00:00:05.500 --> 00:00:07.000
Second cue
second line

REGION
id:fred

00:01:02.000 --> 01:00:03.500
Third cue
`

func TestParseVTT(t *testing.T) { // SUB-R01, SUB-R02, SUB-R03, SUB-R04
	cues, err := ParseVTT([]byte(sampleVTT))
	if err != nil {
		t.Fatalf("ParseVTT: %v", err)
	}
	if len(cues) != 3 {
		t.Fatalf("expected 3 cues, got %d", len(cues))
	}

	if cues[0].ID != "cue-1" {
		t.Errorf("cue[0].ID = %q, want %q", cues[0].ID, "cue-1")
	}
	if cues[0].Start != time.Second {
		t.Errorf("cue[0].Start = %v, want 1s", cues[0].Start)
	}
	if cues[0].End != 4250*time.Millisecond {
		t.Errorf("cue[0].End = %v, want 4.25s", cues[0].End)
	}
	if cues[0].Settings != "align:start position:10%" {
		t.Errorf("cue[0].Settings = %q", cues[0].Settings)
	}
	if got := cues[0].Lines[0]; got != "<v Speaker>Hello &amp; welcome</v>" {
		t.Errorf("cue[0].Lines[0] = %q", got)
	}
	if cues[1].ID != "" {
		t.Errorf("cue[1].ID = %q, want empty", cues[1].ID)
	}
	if len(cues[1].Lines) != 2 {
		t.Errorf("cue[1] should have 2 lines, got %d", len(cues[1].Lines))
	}
	if cues[2].End != time.Hour+3*time.Second+500*time.Millisecond {
		t.Errorf("cue[2].End = %v", cues[2].End)
	}
}

func TestParseVTTWithBOMAndCRLF(t *testing.T) {
	data := "\ufeffWEBVTT\r\n\r\n00:00:01.000 --> 00:00:02.000\r\nhi\r\n"
	cues, err := ParseVTT([]byte(data))
	if err != nil {
		t.Fatalf("ParseVTT: %v", err)
	}
	if len(cues) != 1 || cues[0].Lines[0] != "hi" {
		t.Fatalf("unexpected cues: %+v", cues)
	}
}

func TestParseVTTShortTimestamps(t *testing.T) {
	cues, err := ParseVTT([]byte("WEBVTT\n\n00:01.500 --> 01:02.250\nshort\n"))
	if err != nil {
		t.Fatalf("ParseVTT: %v", err)
	}
	if cues[0].Start != 1500*time.Millisecond {
		t.Errorf("start = %v", cues[0].Start)
	}
	if cues[0].End != time.Minute+2250*time.Millisecond {
		t.Errorf("end = %v", cues[0].End)
	}
}

func TestParseVTTRejectsNonWebVTT(t *testing.T) {
	for _, data := range []string{"", "SOMETHING\n\n00:00:01.000 --> 00:00:02.000\nx\n", "1\n00:00:01,000 --> 00:00:02,000\nsrt\n"} {
		if _, err := ParseVTT([]byte(data)); err == nil {
			t.Errorf("expected error for %q", data)
		}
	}
}

func TestPlainLinesStripsTagsAndEntities(t *testing.T) {
	cue := Cue{Lines: []string{"<v Joe>Hi &amp; bye</v>", "<b>bold</b> <00:00:01.000>ts"}}
	got := plainLines(cue.Lines)
	if got[0] != "Hi & bye" {
		t.Errorf("plainLines[0] = %q", got[0])
	}
	if got[1] != "bold ts" {
		t.Errorf("plainLines[1] = %q", got[1])
	}
}
