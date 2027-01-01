package main

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// fmtBytes renders a byte count in short human form (K/M/G/T).
func fmtBytes(b uint64) string {
	f := float64(b)
	switch {
	case f > 1<<40:
		return fmt.Sprintf("%.1fT", f/(1<<40))
	case f > 1<<30:
		return fmt.Sprintf("%.1fG", f/(1<<30))
	case f > 1<<20:
		return fmt.Sprintf("%.1fM", f/(1<<20))
	default:
		return fmt.Sprintf("%.1fK", f/(1<<10))
	}
}

// fmtBps renders a byte-per-second rate in short human form.
func fmtBps(bps float64) string {
	switch {
	case bps > 1<<30:
		return fmt.Sprintf("%.1fG/s", bps/(1<<30))
	case bps > 1<<20:
		return fmt.Sprintf("%.1fM/s", bps/(1<<20))
	case bps > 1<<10:
		return fmt.Sprintf("%.1fK/s", bps/(1<<10))
	default:
		return fmt.Sprintf("%.0fB/s", bps)
	}
}

// truncateRunes returns s limited to n runes (display-safe for cmdlines).
func truncateRunes(s string, n int) string {
	if n <= 0 {
		return ""
	}
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

// sanitize replaces control characters that would break TUI rendering.
func sanitize(s string) string { // COL-R07
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return ' '
		}
		return r
	}, s)
}

// cmdToken is a lexical piece of a command line, tagged for coloring.
type cmdToken struct {
	text string
	kind string // exe | flag | val | str | path | arg | sp
}

// tokenizeCmd splits a command line into colored tokens (exe, flags,
// quoted strings, paths, plain args) like the Python version did.
func tokenizeCmd(cmd string) []cmdToken { // TUI-R10
	var toks []cmdToken
	for pos := 0; pos < len(cmd) && len(toks) < 40; {
		c := cmd[pos]
		switch {
		case c == '"' || c == '\'':
			e := pos + 1
			for e < len(cmd) && cmd[e] != c {
				e++
			}
			if e < len(cmd) {
				e++
			}
			toks = append(toks, cmdToken{cmd[pos:e], "str"})
			pos = e
		case c == '-' && pos+1 < len(cmd) && (isAlpha(cmd[pos+1]) || cmd[pos+1] == '-'):
			e := pos + 1
			for e < len(cmd) && !strings.ContainsRune(" '\"", rune(cmd[e])) {
				e++
			}
			t := cmd[pos:e]
			if eq := strings.IndexByte(t, '='); eq >= 0 {
				toks = append(toks, cmdToken{t[:eq+1], "flag"}, cmdToken{t[eq+1:], "val"})
			} else {
				toks = append(toks, cmdToken{t, "flag"})
			}
			pos = e
		case c == '/' || c == '.' || c == '~':
			e := pos
			for e < len(cmd) && !strings.ContainsRune(" '\"", rune(cmd[e])) {
				e++
			}
			toks = append(toks, cmdToken{cmd[pos:e], "path"})
			pos = e
		case c == ' ':
			toks = append(toks, cmdToken{" ", "sp"})
			pos++
		default:
			e := pos
			for e < len(cmd) && !strings.ContainsRune(" '\"-", rune(cmd[e])) {
				e++
			}
			if e == pos {
				e++
			}
			toks = append(toks, cmdToken{cmd[pos:e], "arg"})
			pos = e
		}
	}
	// first non-space token is the executable
	for i, t := range toks {
		if t.kind != "sp" {
			toks[i].kind = "exe"
			break
		}
	}
	return toks
}

func isAlpha(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}
