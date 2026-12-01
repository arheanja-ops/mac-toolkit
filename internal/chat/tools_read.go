package chat

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/arheanja-ops/mac-toolkit/internal/ai"
	"github.com/arheanja-ops/mac-toolkit/internal/core"
	"github.com/arheanja-ops/mac-toolkit/internal/reporter"
	"github.com/arheanja-ops/mac-toolkit/internal/watch"
)

// topItemsN bounds the items listed by a local analyze, to keep the context small.
const topItemsN = 10

// remoteDropKeys never leave the Mac, whatever their value.
var remoteDropKeys = map[string]bool{"wifi_ssid": true, "pid": true}

func (t *Toolbox) registerRead() {
	monitorTool := func(name, desc string, fn func() (map[string]any, error)) Tool {
		return Tool{Def: ToolDef{Name: name, Description: desc, Params: schema(nil)},
			Run: func(context.Context, json.RawMessage) (string, error) {
				m, err := fn()
				if err != nil {
					return "", err
				}
				if t.Remote {
					return t.toJSON(aggregateMap(m))
				}
				return t.toJSON(m)
			}}
	}
	d := t.deps
	t.add(monitorTool("memory", "Memoria RAM: uso, presión, swap, paginación y apps que más usan.", d.Memory))
	t.add(monitorTool("cpu", "CPU: user/sys/idle en %, carga por núcleo (load*_per_core: número de procesos en cola por núcleo, NO un porcentaje; ≤ 1 es sano, > 2 saturado), estado térmico y apps que más usan.", d.CPU))
	t.add(monitorTool("battery", "Batería: salud, ciclos, carga y temperatura.", d.Battery))
	t.add(monitorTool("system", "Equipo: modelo, chip, núcleos, RAM, macOS y estado térmico.", d.System))
	t.add(monitorTool("network", "Red: conexión, interfaz y tráfico.", d.Network))

	t.add(Tool{Def: ToolDef{Name: "processes", Description: "Procesos agrupados por app (memoria, CPU, número de procesos) y conteo por estado.", Params: schema(nil)},
		Run: t.runProcesses})
	t.add(Tool{Def: ToolDef{Name: "analyze", Description: "Análisis de disco: por dominio, recuperable seguro y a revisar. Se cachea en la sesión; usa refresh para repetirlo.",
		Params: schema(map[string]any{"refresh": boolProp("true para repetir el análisis en vez de usar el de la sesión")})},
		Run: t.runAnalyze})
	t.add(Tool{Def: ToolDef{Name: "doctor", Description: "Diagnóstico priorizado (motor heurístico local): rendimiento, limpiezas rápidas y qué revisar.", Params: schema(nil)},
		Run: t.runDoctor})
	t.add(Tool{Def: ToolDef{Name: "alerts", Description: "Alertas activas del modo escucha (o las de las últimas 2 h del historial).", Params: schema(nil)},
		Run: t.runAlerts})
	t.add(Tool{Def: ToolDef{Name: "history", Description: "Resumen del historial de la escucha en un rango: mín, promedio, p95 y máx por métrica, alertas y apps. Por defecto las últimas 24 h.",
		Params: schema(map[string]any{
			"since": stringProp("inicio, HH:MM (hoy) o YYYY-MM-DDTHH:MM"),
			"until": stringProp("fin, HH:MM (hoy) o YYYY-MM-DDTHH:MM; por defecto ahora"),
		})},
		Run: t.runHistory})
	t.add(Tool{Def: ToolDef{Name: "last_report", Description: "Resumen del último reporte guardado.", Params: schema(nil)},
		Run: t.runLastReport})
}

// age is "hace N min" (or "hace N h") for a past instant.
func age(now, at time.Time) string {
	d := now.Sub(at)
	if d < time.Hour {
		return fmt.Sprintf("hace %d min", int(d.Minutes()))
	}
	if d < 48*time.Hour {
		return fmt.Sprintf("hace %d h", int(d.Hours()))
	}
	return fmt.Sprintf("hace %d días", int(d.Hours()/24))
}

func gb(b int64) float64 { return math.Round(float64(b)/(1<<30)*100) / 100 }

func (t *Toolbox) runAnalyze(_ context.Context, raw json.RawMessage) (string, error) {
	var args struct {
		Refresh bool `json:"refresh"`
	}
	if err := decodeArgs(raw, &args); err != nil {
		return "", fmt.Errorf("argumentos inválidos: %w", err)
	}
	results, at := t.Analysis(args.Refresh)
	rep := reporter.Build(reporter.Inputs{Now: at, Home: t.deps.Home, Results: results})
	if t.Remote {
		rep = rep.Share()
	}
	type domain struct {
		Domain   string  `json:"domain"`
		Severity string  `json:"severity"`
		SizeGB   float64 `json:"size_gb"`
		Items    int     `json:"items"`
	}
	out := map[string]any{
		"age": age(t.deps.Now(), at),
		"reclaimable": map[string]any{
			"safe_gb": gb(rep.Disk.Reclaimable.SafeBytes), "review_gb": gb(rep.Disk.Reclaimable.ReviewBytes),
			"total_gb": gb(rep.Disk.Reclaimable.TotalBytes),
		},
		"note": "safe se puede borrar con clean_safe; review necesita revisión manual; disk es contexto, nunca recuperable",
	}
	if v := rep.Disk.Volume; v.Known {
		out["volume"] = map[string]any{"used_pct": v.UsedPct, "free_gb": gb(v.FreeBytes), "total_gb": gb(v.TotalBytes)}
	}
	var doms []domain
	for _, r := range rep.Disk.Domains {
		doms = append(doms, domain{r.Domain, r.Severity, gb(r.SizeBytes), r.Items})
	}
	out["domains"] = doms
	if len(rep.Disk.Failed) > 0 {
		var failed []string
		for _, f := range rep.Disk.Failed {
			failed = append(failed, f.Domain)
		}
		out["failed_domains"] = failed
	}
	if !t.Remote {
		out["top_items"] = topItems(results, t.deps.Home)
	}
	return t.toJSON(out)
}

// topItems lists the largest items (labels and "~" paths), local engine only.
func topItems(results []core.AnalysisResult, home string) []map[string]any {
	var items []core.CleanableItem
	for _, r := range results {
		if r.Domain == "disk" {
			continue
		}
		items = append(items, r.Items...)
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].SizeBytes > items[j].SizeBytes })
	if len(items) > topItemsN {
		items = items[:topItemsN]
	}
	out := make([]map[string]any, 0, len(items))
	for _, it := range items {
		out = append(out, map[string]any{
			"label": reporter.ShortLabel(it.Label, home), "path": reporter.TildePath(it.Path, home),
			"size_gb": gb(it.SizeBytes), "risk": string(it.Risk), "domain": it.Domain,
		})
	}
	return out
}

func (t *Toolbox) runProcesses(context.Context, json.RawMessage) (string, error) {
	m, err := t.deps.Processes()
	if err != nil {
		return "", err
	}
	if t.Remote {
		return t.toJSON(aggregateMap(m))
	}
	// Local: per-app totals and counts; the per-process lists stay out to keep
	// the context small.
	out := map[string]any{}
	for _, k := range []string{"apps", "summary", "pressure_level"} {
		if v, ok := m[k]; ok {
			out[k] = v
		}
	}
	return t.toJSON(out)
}

func (t *Toolbox) runDoctor(context.Context, json.RawMessage) (string, error) {
	results, at, ok := t.cachedAnalysis()
	snap := ai.SnapshotFromMetrics(results, t.deps.Metrics(), t.deps.Disk())
	// Always the local heuristic: a chat on Ollama never sends data to Groq,
	// and a chat on Groq makes no second call.
	diag := ai.Diagnose(snap, ai.Options{NoAI: true})
	out := map[string]any{"diagnosis": diag}
	if ok {
		out["disk_analysis"] = age(t.deps.Now(), at)
	} else {
		out["disk_analysis"] = "sin análisis de disco en esta sesión; llama analyze para incluirlo"
	}
	return t.toJSON(out)
}

func (t *Toolbox) runAlerts(context.Context, json.RawMessage) (string, error) {
	if e := t.deps.Engine; e != nil {
		st := e.Status()
		return t.toJSON(map[string]any{"source": "watch", "listening": st.Listening(), "active": st.Active})
	}
	now := t.deps.Now()
	recs, err := t.deps.History.Read(now.Add(-2*time.Hour), now)
	if err != nil {
		return "", err
	}
	var evs []watch.Event
	for _, r := range recs {
		if r.Event != nil {
			evs = append(evs, *r.Event)
		}
	}
	return t.toJSON(map[string]any{"source": "history", "window": "últimas 2 h",
		"note": "la escucha no corre en este modo; son eventos del historial", "events": evs})
}

// parseWhen accepts HH:MM (today) or YYYY-MM-DDTHH:MM, like `history`.
func parseWhen(s string, now time.Time) (time.Time, error) {
	s = strings.TrimSpace(s)
	if t, err := time.ParseInLocation("2006-01-02T15:04", s, time.Local); err == nil {
		return t, nil
	}
	if t, err := time.ParseInLocation("15:04", s, time.Local); err == nil {
		return time.Date(now.Year(), now.Month(), now.Day(), t.Hour(), t.Minute(), 0, 0, time.Local), nil
	}
	return time.Time{}, fmt.Errorf("hora inválida %q: usa HH:MM o YYYY-MM-DDTHH:MM", s)
}

func (t *Toolbox) runHistory(_ context.Context, raw json.RawMessage) (string, error) {
	var args struct{ Since, Until string }
	if err := decodeArgs(raw, &args); err != nil {
		return "", fmt.Errorf("argumentos inválidos: %w", err)
	}
	now := t.deps.Now()
	from, to := now.Add(-24*time.Hour), now
	var err error
	if args.Since != "" {
		if from, err = parseWhen(args.Since, now); err != nil {
			return "", err
		}
	}
	if args.Until != "" {
		if to, err = parseWhen(args.Until, now); err != nil {
			return "", err
		}
	}
	if !to.After(from) {
		return "", fmt.Errorf("el rango está vacío: until debe ser posterior a since")
	}
	recs, err := t.deps.History.Read(from, to)
	if err != nil {
		return "", err
	}
	s := watch.Summarize(recs, from, to)
	if t.Remote {
		s.TopCPU, s.TopMem = firstOnly(s.TopCPU), firstOnly(s.TopMem)
	}
	return t.toJSON(s)
}

func firstOnly(xs []watch.NameCount) []watch.NameCount {
	if len(xs) > 1 {
		return xs[:1]
	}
	return xs
}

func (t *Toolbox) runLastReport(context.Context, json.RawMessage) (string, error) {
	e, ok, err := core.LatestReport()
	if err != nil {
		return "", err
	}
	if !ok {
		return t.toJSON(map[string]any{"status": "none", "hint": "aún no hay reportes; se crea uno con save_report"})
	}
	rep, err := reporter.LoadJSON(filepath.Join(e.Dir, reporter.FileJSON))
	if err != nil {
		return t.toJSON(map[string]any{"status": "legacy", "age": age(t.deps.Now(), e.ModTime),
			"hint": "reporte anterior a v1.10, sin resumen estructurado"})
	}
	if t.Remote {
		rep = rep.Share()
	}
	return t.toJSON(map[string]any{
		"age": age(t.deps.Now(), rep.GeneratedAt), "status": rep.Summary.Status, "top_findings": rep.Summary.Top,
		"reclaimable": map[string]any{"safe_gb": gb(rep.Disk.Reclaimable.SafeBytes), "review_gb": gb(rep.Disk.Reclaimable.ReviewBytes)},
		"formats":     e.Formats, "has_share": e.HasShare,
	})
}

// aggregateMap keeps what a remote engine may see of a monitor snapshot:
// scalars (numbers, booleans, short strings) and, for lists of apps or
// processes, only the name of the first one. Nested objects are folded the
// same way; keys in remoteDropKeys are dropped.
func aggregateMap(m map[string]any) map[string]any {
	// A JSON round trip turns typed structs and slices into plain values.
	var plain map[string]any
	if b, err := json.Marshal(m); err != nil || json.Unmarshal(b, &plain) != nil {
		return map[string]any{}
	}
	return foldMap(plain)
}

func foldMap(m map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range m {
		if remoteDropKeys[k] {
			continue
		}
		switch x := v.(type) {
		case map[string]any:
			if f := foldMap(x); len(f) > 0 {
				out[k] = f
			}
		case []any:
			if len(x) == 0 {
				continue
			}
			if first, ok := x[0].(map[string]any); ok {
				if name, ok := first["name"].(string); ok && name != "" {
					out[k+"_first"] = name
				}
			}
		case string:
			if len(x) <= 80 {
				out[k] = x
			}
		case nil:
		default: // numbers and booleans
			out[k] = x
		}
	}
	return out
}
