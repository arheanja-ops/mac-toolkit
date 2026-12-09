package evidence

import (
	"fmt"
	"html/template"
	"strings"
	"time"

	"github.com/arheanja-ops/mac-toolkit/internal/watch"
)

const (
	chartW, chartH = 680.0, 150.0
	padL, padB     = 34.0, 18.0
)

type series struct {
	color  string
	points func(Bucket) float64
}

// lineChart draws the buckets as polylines over [from, to), with a dashed
// threshold line. Only numbers and fixed strings go into the SVG; labels come
// from the text tables and are escaped.
func lineChart(b []Bucket, from, to time.Time, yMax, threshold float64, ss []series, legend []string) template.HTML {
	var sb strings.Builder
	fmt.Fprintf(&sb, `<svg viewBox="0 0 %.0f %.0f" width="100%%" role="img">`, chartW, chartH+padB)
	fmt.Fprintf(&sb, `<rect x="%.0f" y="0" width="%.0f" height="%.0f" fill="#fafafa" stroke="#ddd"/>`, padL, chartW-padL, chartH)
	y := func(v float64) float64 {
		if v > yMax {
			v = yMax
		}
		return chartH - v/yMax*chartH
	}
	fmt.Fprintf(&sb, `<line x1="%.0f" x2="%.0f" y1="%.1f" y2="%.1f" stroke="#c0392b" stroke-dasharray="4 3"/>`, padL, chartW, y(threshold), y(threshold))
	fmt.Fprintf(&sb, `<text x="2" y="%.1f" font-size="9" fill="#666">%.0f</text><text x="2" y="%.1f" font-size="9" fill="#666">0</text>`, y(yMax)+9, yMax, chartH-2)
	span := to.Sub(from).Seconds()
	for _, s := range ss {
		var pts []string
		for _, bk := range b {
			x := padL + bk.T.Sub(from).Seconds()/span*(chartW-padL)
			pts = append(pts, fmt.Sprintf("%.1f,%.1f", x, y(s.points(bk))))
		}
		if len(pts) > 0 {
			fmt.Fprintf(&sb, `<polyline fill="none" stroke="%s" stroke-width="1.2" points="%s"/>`, s.color, strings.Join(pts, " "))
		}
	}
	for i, l := range legend {
		fmt.Fprintf(&sb, `<text x="%.0f" y="%.0f" font-size="10" fill="%s">■ %s</text>`, padL+8+float64(i)*90, chartH+13, ss[i].color, template.HTMLEscapeString(l))
	}
	sb.WriteString(`</svg>`)
	return template.HTML(sb.String())
}

// coverageChart draws one bar per day: samples against a full day of samples.
func coverageChart(days []DayCover) template.HTML {
	full := float64(24*time.Hour) / float64(watch.DefaultInterval)
	var sb strings.Builder
	fmt.Fprintf(&sb, `<svg viewBox="0 0 %.0f 70" width="100%%" role="img">`, chartW)
	if len(days) == 0 {
		sb.WriteString(`</svg>`)
		return template.HTML(sb.String())
	}
	slot := (chartW - padL) / float64(len(days))
	for i, d := range days {
		h := min(float64(d.Samples)/full, 1) * 44
		x := padL + float64(i)*slot
		fill := "#2c7be5"
		if d.Samples == 0 {
			fill = "#c0392b"
		}
		fmt.Fprintf(&sb, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" fill="%s"/>`, x+4, 48-h, slot-8, max(h, 1.5), fill)
		fmt.Fprintf(&sb, `<text x="%.1f" y="63" font-size="9" fill="#555" text-anchor="middle">%s</text>`, x+slot/2, template.HTMLEscapeString(d.Day[5:]))
	}
	sb.WriteString(`</svg>`)
	return template.HTML(sb.String())
}
