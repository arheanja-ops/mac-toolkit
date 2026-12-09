package evidence

import (
	"bytes"
	"fmt"
	"html/template"
	"strings"
	"time"

	"github.com/arheanja-ops/mac-toolkit/internal/watch"
)

// pct prints a percentage without noise: 97, 6.5, 0.
func pct(v float64) string {
	if v >= 10 || v == float64(int(v)) {
		return fmt.Sprintf("%.0f", v)
	}
	return fmt.Sprintf("%.1f", v)
}

type row struct {
	Name, Value, Attention, Problem, Result, Class string
}

type view struct {
	E            Evidence
	L            string
	Period       string
	Rows         []row
	NoData       bool
	VerdictClass string
	DaysWithout  []string
	CoverageLine string
	NeedLine     string
	ChartMem     template.HTML
	ChartLoad    template.HTML
	ChartCov     template.HTML
	ShowSerial   bool
	IsShare      bool
	Footer       string
}

func buildView(e Evidence) view {
	l := e.Lang
	m := e.Measures
	v := view{E: e, L: l, NoData: e.Result.Verdict == VerdictNoData, IsShare: e.Variant == VariantShare,
		ShowSerial: e.Serial != "", Footer: Textf(l, "footer", e.ToolVersion)}
	v.Period = m.From.Local().Format("2006-01-02") + " → " + m.To.Local().Format("2006-01-02")
	v.VerdictClass = map[Verdict]string{VerdictMemory: "bad", VerdictCPU: "bad", VerdictDisk: "bad",
		VerdictThermal: "bad", VerdictAttention: "warn", VerdictOK: "good"}[e.Result.Verdict]
	for _, f := range e.Result.Findings {
		att := pct(f.Attention) + " %"
		if f.ID == "disk_low" {
			att = Text(l, "any")
		}
		v.Rows = append(v.Rows, row{Name: Text(l, "finding_"+f.ID), Value: pct(f.Value) + " %", Attention: att,
			Problem: pct(f.Problem) + " %", Result: Text(l, "level_"+string(f.Level)), Class: string(f.Level)})
	}
	for _, d := range m.Days {
		if d.Samples == 0 {
			v.DaysWithout = append(v.DaysWithout, d.Day)
		}
	}
	v.CoverageLine = Textf(l, "coverage_line", m.Samples, m.DaysWithData, fmt.Sprintf("%.1f", m.Hours))
	v.NeedLine = Textf(l, "no_data_need", MinDays, MinSamples)
	v.ChartMem = lineChart(m.Buckets, m.From, m.To, 100, watch.SwapFullPct, []series{
		{"#2c7be5", func(b Bucket) float64 { return b.MemPct }},
		{"#e67e22", func(b Bucket) float64 { return b.SwapPct }},
	}, []string{Text(l, "legend_mem"), Text(l, "legend_swap")})
	v.ChartLoad = lineChart(m.Buckets, m.From, m.To, 4, watch.LoadPerCoreHigh, []series{
		{"#8e44ad", func(b Bucket) float64 { return b.LoadPerCore }},
	}, []string{Text(l, "chart_load")})
	v.ChartCov = coverageChart(m.Days)
	return v
}

// HTML renders the self-contained report (inline CSS and SVG, nothing external).
func (e Evidence) HTML() ([]byte, error) {
	t, err := template.New("evidence").Funcs(template.FuncMap{
		"t":    func(l, k string) string { return Text(l, k) },
		"join": strings.Join,
		"day":  func(t time.Time) string { return t.Local().Format("2006-01-02 15:04") },
	}).Parse(pageTemplate)
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	if err := t.Execute(&b, buildView(e)); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

const pageTemplate = `<!doctype html>
<html lang="{{.L}}"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{t .L "title"}}</title>
<style>
@page { size: A4; margin: 14mm }
* { box-sizing: border-box }
body { font: 13px/1.45 -apple-system, "Helvetica Neue", Arial, sans-serif; color: #1c1c1e; max-width: 780px; margin: 0 auto; padding: 16px }
h1 { font-size: 22px; margin: 0 0 2px } h2 { font-size: 14px; margin: 18px 0 6px; border-bottom: 1px solid #ddd; padding-bottom: 3px }
.muted { color: #666 } .host td { padding: 1px 12px 1px 0 }
.verdict { padding: 10px 14px; border-radius: 6px; font-size: 16px; font-weight: 600; margin: 10px 0 }
.verdict.bad { background: #fdecea; color: #922b21; border-left: 5px solid #c0392b }
.verdict.warn { background: #fef5e7; color: #935116; border-left: 5px solid #e67e22 }
.verdict.good { background: #eafaf1; color: #1e8449; border-left: 5px solid #27ae60 }
.nodata { background: #f4f6f8; border-left: 5px solid #95a5a6; padding: 10px 14px; border-radius: 6px }
table.rules { width: 100%; border-collapse: collapse } .rules th, .rules td { text-align: left; padding: 4px 8px; border-bottom: 1px solid #eee }
.rules th { font-size: 11px; color: #666 } .ok { color: #1e8449 } .attention { color: #b9770e; font-weight: 600 } .problem { color: #c0392b; font-weight: 700 }
.apps { display: flex; gap: 24px } .apps ul { margin: 4px 0; padding-left: 18px }
footer { margin-top: 18px; font-size: 11px; color: #888 } .chart { margin: 4px 0 }
</style></head><body>
<h1>{{t .L "title"}}</h1>
<div class="muted">{{t .L "period"}}: {{.Period}} · {{t .L "generated"}}: {{day .E.GeneratedAt}}</div>
<h2>{{t .L "host"}}</h2>
<table class="host">
<tr><td class="muted">{{t .L "model"}}</td><td>{{.E.Host.Model}}</td></tr>
<tr><td class="muted">{{t .L "chip"}}</td><td>{{.E.Host.Chip}}</td></tr>
<tr><td class="muted">{{t .L "ram"}}</td><td>{{.E.Host.RAM}}</td></tr>
<tr><td class="muted">{{t .L "os"}}</td><td>{{.E.Host.OS}}</td></tr>
{{if .ShowSerial}}<tr><td class="muted">{{t .L "serial"}}</td><td>{{.E.Serial}}</td></tr>{{end}}
</table>
{{if .NoData}}
<div class="nodata"><strong>{{t .L "no_data_title"}}</strong><p>{{t .L "no_data_hint"}}</p><p class="muted">{{.NeedLine}}</p></div>
{{else}}
<h2>{{t .L "verdict_title"}}</h2>
<div class="verdict {{.VerdictClass}}">{{t .L (printf "verdict_%s" .E.Result.Verdict)}}</div>
<table class="rules"><tr><th>{{t .L "col_rule"}}</th><th>{{t .L "col_value"}}</th><th>{{t .L "col_attention"}}</th><th>{{t .L "col_problem"}}</th><th>{{t .L "col_result"}}</th></tr>
{{range .Rows}}<tr><td>{{.Name}}</td><td><strong>{{.Value}}</strong></td><td>{{.Attention}}</td><td>{{.Problem}}</td><td class="{{.Class}}">{{.Result}}</td></tr>{{end}}
</table>
{{end}}
<h2>{{t .L "coverage_title"}}</h2>
<div>{{.CoverageLine}}</div>
<div class="muted">{{t .L "days_without"}}: {{if .DaysWithout}}{{join .DaysWithout ", "}}{{else}}{{t .L "none"}}{{end}}</div>
<div class="chart"><div class="muted">{{t .L "chart_cov"}}</div>{{.ChartCov}}</div>
{{if not .NoData}}
<div class="chart"><div class="muted">{{t .L "chart_mem"}}</div>{{.ChartMem}}</div>
<div class="chart"><div class="muted">{{t .L "chart_load"}}</div>{{.ChartLoad}}</div>
<div class="apps">
{{if .E.Measures.TopCPU}}<div><strong>{{t .L "top_cpu"}}</strong><ul>{{range .E.Measures.TopCPU}}<li>{{.Name}} · {{.Count}} {{t $.L "samples"}}</li>{{end}}</ul></div>{{end}}
{{if .E.Measures.TopMem}}<div><strong>{{t .L "top_mem"}}</strong><ul>{{range .E.Measures.TopMem}}<li>{{.Name}} · {{.Count}} {{t $.L "samples"}}</li>{{end}}</ul></div>{{end}}
</div>
{{end}}
<h2>{{t .L "how_title"}}</h2>
<p class="muted">{{t .L "how_body"}}</p>
{{if .IsShare}}<p class="muted">{{t .L "share_note"}}</p>{{end}}
<footer>{{.Footer}}</footer>
</body></html>
`
