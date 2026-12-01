package chat

import (
	"regexp"
	"strings"
)

var (
	// A path token: starts with "/" or "~/" and runs until a space or quote.
	rePathToken = regexp.MustCompile(`(^|[\s"'(\[=:,])((?:~|/)[^\s"'()<>\[\],;]*)`)
	reLongHex   = regexp.MustCompile(`\b[0-9a-fA-F]{32,}\b`)
)

// RedactText hides what must not leave the Mac when the chat talks to Groq:
// absolute and "~" paths become [ruta], hex hashes of 32+ chars [hash] and the
// system user name (whole word) [usuario]. It returns how many were replaced,
// so the chat can tell the user. home is accepted so a bare home folder is
// treated as a path too.
func RedactText(s, home, user string) (string, int) {
	n := 0
	s = rePathToken.ReplaceAllStringFunc(s, func(m string) string {
		sub := rePathToken.FindStringSubmatch(m)
		lead, tok := sub[1], sub[2]
		tail := ""
		for strings.HasSuffix(tok, ".") || strings.HasSuffix(tok, "?") || strings.HasSuffix(tok, "!") {
			tail = tok[len(tok)-1:] + tail
			tok = tok[:len(tok)-1]
		}
		if len(tok) < 2 || !strings.Contains(tok, "/") || strings.HasPrefix(tok, "~") && !strings.HasPrefix(tok, "~/") {
			return m
		}
		n++
		return lead + "[ruta]" + tail
	})
	if home != "" && len(home) > 1 && strings.Contains(s, home) {
		n += strings.Count(s, home)
		s = strings.ReplaceAll(s, home, "[ruta]")
	}
	s = reLongHex.ReplaceAllStringFunc(s, func(string) string { n++; return "[hash]" })
	if u := strings.TrimSpace(user); len(u) >= 2 {
		reUser := regexp.MustCompile(`\b` + regexp.QuoteMeta(u) + `\b`)
		s = reUser.ReplaceAllStringFunc(s, func(string) string { n++; return "[usuario]" })
	}
	return s, n
}

// RedactResult applies the same cleaning to a tool result sent to a remote
// engine. Results are already built from aggregates; this is the safety net.
func RedactResult(s string) string {
	out, _ := RedactText(s, "", "")
	return out
}
