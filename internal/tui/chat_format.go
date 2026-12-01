package tui

import (
	"regexp"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

var (
	chatBoldStyle = lipgloss.NewStyle().Bold(true)
	bulletRe      = regexp.MustCompile(`^\s*[-*•]\s+`)
	numberedRe    = regexp.MustCompile(`^\s*(\d+[.)])\s+`)
	headingRe     = regexp.MustCompile(`^\s*#{1,6}\s+`)
	tableSepRe    = regexp.MustCompile(`^\s*\|?[\s:|-]+\|[\s:|-]*$`)
)

type iaWord struct {
	text string
	bold bool
}

// inlineWords splits a line into words, tracking **bold** spans and dropping
// the markdown markers (`code` ticks and the ** themselves).
func inlineWords(s string, allBold bool) []iaWord {
	s = strings.ReplaceAll(s, "`", "")
	var out []iaWord
	bold := allBold
	for i, part := range strings.Split(s, "**") {
		if i > 0 {
			bold = !bold || allBold
		}
		for _, w := range strings.Fields(part) {
			out = append(out, iaWord{text: w, bold: bold})
		}
	}
	return out
}

// iaWrap fills lines up to w cells: the first with firstPad, the rest with
// restPad. Words longer than a line are cut.
func iaWrap(words []iaWord, w int, firstPad, restPad string) []string {
	var lines []string
	cur, curW, pad := "", 0, firstPad
	padW := lipgloss.Width(pad)
	flush := func() {
		lines = append(lines, pad+cur)
		cur, curW = "", 0
		pad = restPad
		padW = lipgloss.Width(pad)
	}
	for _, wd := range words {
		t := truncateToWidth(wd.text, max(w-padW, 1))
		tw := lipgloss.Width(t)
		if curW > 0 && padW+curW+1+tw > w {
			flush()
		}
		if curW > 0 {
			cur += " "
			curW++
		}
		if wd.bold {
			t = chatBoldStyle.Render(t)
		}
		cur += t
		curW += tw
	}
	if curW > 0 || len(lines) == 0 {
		flush()
	}
	return lines
}

// renderIA draws an assistant answer: bold spans, headings, bullets (•),
// numbered lists and tables turned into plain rows, all wrapped to w with a
// hanging indent. The model writes light markdown; the panel shows it tidy.
func renderIA(text string, w int) []string {
	const lead = "IA> "
	var out []string
	blank := false
	emit := func(lines []string) {
		if len(out) == 0 && len(lines) > 0 {
			lines[0] = lead + strings.TrimPrefix(lines[0], strings.Repeat(" ", len(lead)))
		}
		out = append(out, lines...)
	}
	indent := strings.Repeat(" ", len(lead))
	for _, raw := range strings.Split(strings.TrimSpace(text), "\n") {
		line := strings.TrimRight(raw, " \t")
		if strings.TrimSpace(line) == "" {
			if len(out) > 0 && !blank {
				out = append(out, "")
			}
			blank = true
			continue
		}
		blank = false
		switch {
		case tableSepRe.MatchString(line):
			continue
		case strings.Contains(line, "|") && strings.Count(line, "|") >= 2:
			cells := strings.Split(strings.Trim(strings.TrimSpace(line), "|"), "|")
			for i := range cells {
				cells[i] = strings.TrimSpace(cells[i])
			}
			emit(iaWrap(inlineWords(strings.Join(cells, " · "), false), w, indent, indent))
		case headingRe.MatchString(line):
			emit(iaWrap(inlineWords(headingRe.ReplaceAllString(line, ""), true), w, indent, indent))
		case bulletRe.MatchString(line):
			body := bulletRe.ReplaceAllString(line, "")
			emit(iaWrap(inlineWords(body, false), w, indent+"• ", indent+"  "))
		case numberedRe.MatchString(line):
			m := numberedRe.FindStringSubmatch(line)
			body := numberedRe.ReplaceAllString(line, "")
			emit(iaWrap(inlineWords(body, false), w, indent+m[1]+" ", indent+strings.Repeat(" ", len(m[1])+1)))
		default:
			emit(iaWrap(inlineWords(line, false), w, indent, indent))
		}
	}
	if len(out) == 0 {
		return []string{lead}
	}
	return out
}
