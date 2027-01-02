package check

import (
	"fmt"
	"regexp"
	"strings"
)

// A failure can carry a whole command's output, such as a database dump,
// which floods the terminal. It is cut there unless the run is verbose; the
// report always has all of it.
const (
	briefLines = 8   // kept at each end of a long message
	briefWidth = 300 // runes a line may have before its middle is cut
)

var verbose bool

// SetVerbose (--verbose) prints failures in full.
func SetVerbose(v bool) { verbose = v }

// Brief is msg as the terminal shows it: the start and the end of a long
// one, unless the run is verbose.
func Brief(msg string) string {
	if verbose {
		return msg
	}
	cut := false
	// An assertion quotes the output on one line, before the reason; when the
	// output follows anyway, the quoted copy is noise.
	if reason, out, ok := strings.Cut(msg, "\noutput: "); ok {
		if short := longQuoted.ReplaceAllString(reason, `"…"`); short != reason {
			msg, cut = short+"\noutput: "+out, true
		}
	}
	lines := strings.Split(strings.TrimRight(msg, "\n"), "\n")
	if hidden := len(lines) - 2*briefLines; hidden > 1 {
		tail := lines[len(lines)-briefLines:]
		lines = append(lines[:briefLines:briefLines], fmt.Sprintf("… %d lines hidden …", hidden))
		lines = append(lines, tail...)
		cut = true
	}
	for i, line := range lines {
		if r := []rune(line); len(r) > briefWidth {
			half := briefWidth / 2
			lines[i] = fmt.Sprintf("%s … %d characters hidden … %s",
				string(r[:half]), len(r)-2*half, string(r[len(r)-half:]))
			cut = true
		}
	}
	out := strings.Join(lines, "\n")
	if cut {
		out += "\n(--verbose shows all of it)"
	}
	return out
}

var longQuoted = regexp.MustCompile(`"(?:\\.|[^"\\]){80,}"`)

// pollKey tells one poll's failure from the next. Long output is left out:
// one that differs on every read, as a dump with a timestamp or a random
// token does, would print the same failure again each time.
func pollKey(msg string) string {
	for _, mark := range []string{"\noutput: ", "\ninput: "} {
		if reason, out, ok := strings.Cut(msg, mark); ok && len(out) > briefWidth {
			msg = reason
		}
	}
	return longQuoted.ReplaceAllString(msg, `"…"`)
}
