package chat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/arheanja-ops/mac-toolkit/internal/core"
	"github.com/arheanja-ops/mac-toolkit/internal/reporter"
)

// planPreviewN bounds the item labels listed in a clean plan.
const planPreviewN = 5

// registerActions declares the human-gated actions. Calling Plan never changes
// anything: it computes what would happen. Execute does it.
func (t *Toolbox) registerActions() {
	act := func(name, desc string, props map[string]any, tuiOnly bool, plan func(context.Context, json.RawMessage) (*Plan, error)) {
		t.add(Tool{Def: ToolDef{Name: name, Description: desc, Params: schema(props)}, Action: true, TUIOnly: tuiOnly, Plan: plan})
	}
	act("clean_safe", "Propone borrar solo los elementos safe del análisis (todos o los de un dominio). Nunca se ejecuta sin la confirmación del usuario.",
		map[string]any{"domain": stringProp("dominio opcional, p. ej. dev_caches")}, false, t.planClean)
	act("save_report", "Propone guardar un reporte nuevo (md, json, html y variante share) con el análisis de la sesión.", nil, false, t.planSave)
	act("open_report", "Propone abrir en el navegador el html del último reporte.",
		map[string]any{"share": boolProp("abrir la variante share")}, false, t.planOpen)
	act("export_report", "Propone copiar el último reporte a una carpeta (por defecto ~/Downloads).",
		map[string]any{"dest": stringProp("carpeta de destino, absoluta o con ~/"), "share": boolProp("exportar solo la variante share")}, false, t.planExport)
	act("watch_pause", "Propone pausar el modo escucha.", nil, true, t.planWatch(true))
	act("watch_resume", "Propone reanudar el modo escucha.", nil, true, t.planWatch(false))
	act("notifications", "Propone activar o desactivar las notificaciones de la escucha.",
		map[string]any{"on": boolProp("true para activarlas, false para desactivarlas")}, true, t.planNotify)
}

func (t *Toolbox) planClean(_ context.Context, raw json.RawMessage) (*Plan, error) {
	var args struct {
		Domain string `json:"domain"`
	}
	if err := decodeArgs(raw, &args); err != nil {
		return nil, fmt.Errorf("argumentos inválidos: %w", err)
	}
	results, at := t.Analysis(false)
	var items []core.CleanableItem
	var total int64
	domains := map[string]bool{}
	for _, r := range results {
		if args.Domain != "" && r.Domain != args.Domain {
			continue
		}
		for _, it := range r.Items {
			if it.SafeToDelete && it.Risk == core.RiskSafe {
				items = append(items, it)
				total += it.SizeBytes
				domains[it.Domain] = true
			}
		}
	}
	if len(items) == 0 {
		where := ""
		if args.Domain != "" {
			where = " en " + args.Domain
		}
		return nil, NoPlan{Msg: "no hay nada seguro que limpiar" + where}
	}
	var names []string
	for d := range domains {
		names = append(names, d)
	}
	sort.Strings(names)
	lines := []string{
		fmt.Sprintf("Borrar %d elementos · %s · solo safe", len(items), core.FormatBytes(total)),
		"Dominios: " + strings.Join(names, ", "),
		"Análisis de " + age(t.deps.Now(), at),
	}
	for i, it := range items {
		if i == planPreviewN {
			lines = append(lines, fmt.Sprintf("  … y %d más", len(items)-planPreviewN))
			break
		}
		lines = append(lines, fmt.Sprintf("  · %s (%s)", reporter.ShortLabel(it.Label, t.deps.Home), core.FormatBytes(it.SizeBytes)))
	}
	// The exact list shown is what gets deleted: no later re-analysis.
	shown := append([]core.CleanableItem(nil), items...)
	return &Plan{Tool: "clean_safe", Lines: lines, Risk: "warn", exec: func() (string, error) {
		return t.execClean(shown)
	}}, nil
}

func (t *Toolbox) execClean(items []core.CleanableItem) (string, error) {
	results := t.deps.Cleaner().Clean(items)
	audit := &reporter.AuditReporter{OutputDir: t.deps.AuditDir, ApprovalMode: core.ApprovalMode("chat")}
	auditErr := audit.WriteAudit(results)
	t.forgetAnalysis()
	var ok, gone, other int
	var freed int64
	for _, r := range results {
		switch r.Result {
		case "success":
			ok++
			freed += r.SizeBytes
		case "skipped-not-found":
			gone++
		default:
			other++
		}
	}
	word := "borrados"
	if ok == 1 {
		word = "borrado"
	}
	parts := []string{fmt.Sprintf("%d %s (%s liberados)", ok, word, core.FormatBytes(freed))}
	if gone > 0 {
		verb := "ya no existían"
		if gone == 1 {
			verb = "ya no existía"
		}
		parts = append(parts, fmt.Sprintf("%d %s", gone, verb))
	}
	if other > 0 {
		parts = append(parts, fmt.Sprintf("%d omitidos (blacklist o error)", other))
	}
	if auditErr != nil {
		parts = append(parts, "no se pudo escribir el audit: "+auditErr.Error())
	} else {
		parts = append(parts, "audit guardado")
	}
	return strings.Join(parts, " · "), nil
}

func (t *Toolbox) planSave(context.Context, json.RawMessage) (*Plan, error) {
	results, at := t.Analysis(false)
	lines := []string{
		"Guardar un reporte nuevo: md, json, html y variante share",
		"Con el análisis de " + age(t.deps.Now(), at) + " · en la carpeta de reportes",
	}
	return &Plan{Tool: "save_report", Lines: lines, Risk: "info", exec: func() (string, error) {
		saved, err := t.deps.SaveReport(results)
		if err != nil {
			return "", err
		}
		return "reporte guardado en " + reporter.TildePath(saved.Dir, t.deps.Home), nil
	}}, nil
}

// latestRun is the newest saved report folder, or a NoPlan when none exists.
func latestRun() (core.ReportEntry, error) {
	e, ok, err := core.LatestReport()
	if err != nil {
		return e, err
	}
	if !ok {
		return e, NoPlan{Msg: "aún no hay reportes; primero hay que guardar uno (save_report)"}
	}
	return e, nil
}

func variantLabel(share bool) string {
	if share {
		return "variante share (sin rutas ni nombres)"
	}
	return "reporte completo"
}

func (t *Toolbox) planOpen(_ context.Context, raw json.RawMessage) (*Plan, error) {
	var args struct {
		Share bool `json:"share"`
	}
	if err := decodeArgs(raw, &args); err != nil {
		return nil, fmt.Errorf("argumentos inválidos: %w", err)
	}
	e, err := latestRun()
	if err != nil {
		return nil, err
	}
	lines := []string{"Abrir en el navegador el html del último reporte (" + variantLabel(args.Share) + ")",
		"Reporte de " + age(t.deps.Now(), e.ModTime)}
	return &Plan{Tool: "open_report", Lines: lines, Risk: "info", exec: func() (string, error) {
		p, err := t.deps.Open(e.Dir, args.Share)
		if err != nil {
			return "", err
		}
		return "abierto " + reporter.TildePath(p, t.deps.Home), nil
	}}, nil
}

func (t *Toolbox) planExport(_ context.Context, raw json.RawMessage) (*Plan, error) {
	var args struct {
		Dest  string `json:"dest"`
		Share bool   `json:"share"`
	}
	if err := decodeArgs(raw, &args); err != nil {
		return nil, fmt.Errorf("argumentos inválidos: %w", err)
	}
	if strings.TrimSpace(args.Dest) == "" {
		args.Dest = reporter.DefaultExportDir
	}
	dest := filepath.Clean(reporter.ExpandHome(args.Dest, t.deps.Home))
	if !filepath.IsAbs(dest) {
		return nil, errors.New("la carpeta de destino debe ser absoluta o empezar por ~/")
	}
	e, err := latestRun()
	if err != nil {
		return nil, err
	}
	lines := []string{
		"Copiar el último reporte (" + variantLabel(args.Share) + ")",
		"a una carpeta nueva dentro de " + reporter.TildePath(dest, t.deps.Home),
		"Nada existente se sobrescribe",
	}
	return &Plan{Tool: "export_report", Lines: lines, Risk: "info", exec: func() (string, error) {
		dir, files, err := t.deps.Export(e.Dir, dest, args.Share)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("exportado a %s (%d archivos)", reporter.TildePath(dir, t.deps.Home), len(files)), nil
	}}, nil
}

func (t *Toolbox) planWatch(pause bool) func(context.Context, json.RawMessage) (*Plan, error) {
	return func(context.Context, json.RawMessage) (*Plan, error) {
		e := t.deps.Engine
		if e == nil {
			return nil, NoPlan{Msg: "la escucha solo existe dentro de la TUI"}
		}
		line, done, noop := "Reanudar el modo escucha", "escucha reanudada", "la escucha ya estaba activa"
		if pause {
			line, done, noop = "Pausar el modo escucha", "escucha en pausa", "la escucha ya estaba en pausa"
		}
		return &Plan{Tool: map[bool]string{true: "watch_pause", false: "watch_resume"}[pause], Lines: []string{line}, Risk: "info",
			exec: func() (string, error) {
				if e.SetPaused(pause) {
					return done, nil
				}
				return noop, nil
			}}, nil
	}
}

func (t *Toolbox) planNotify(_ context.Context, raw json.RawMessage) (*Plan, error) {
	var args struct {
		On *bool `json:"on"`
	}
	if err := decodeArgs(raw, &args); err != nil {
		return nil, fmt.Errorf("argumentos inválidos: %w", err)
	}
	if args.On == nil {
		return nil, errors.New("falta el argumento on (true o false)")
	}
	e := t.deps.Engine
	if e == nil {
		return nil, NoPlan{Msg: "las notificaciones de la escucha solo existen dentro de la TUI"}
	}
	on := *args.On
	line, done, noop := "Desactivar las notificaciones de la escucha", "notificaciones desactivadas", "las notificaciones ya estaban desactivadas"
	if on {
		line, done, noop = "Activar las notificaciones de la escucha", "notificaciones activadas", "las notificaciones ya estaban activadas"
	}
	return &Plan{Tool: "notifications", Lines: []string{line}, Risk: "info", exec: func() (string, error) {
		if e.SetNotify(on) {
			return done, nil
		}
		return noop, nil
	}}, nil
}
