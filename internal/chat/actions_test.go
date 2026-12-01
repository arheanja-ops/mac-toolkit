package chat

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/arheanja-ops/mac-toolkit/internal/core"
	"github.com/arheanja-ops/mac-toolkit/internal/reporter"
	"github.com/arheanja-ops/mac-toolkit/internal/watch"
)

type fakeCleaner struct {
	got    []core.CleanableItem
	calls  int
	result func([]core.CleanableItem) []core.DeleteResult
}

func (f *fakeCleaner) Clean(items []core.CleanableItem) []core.DeleteResult {
	f.calls++
	f.got = items
	if f.result != nil {
		return f.result(items)
	}
	var out []core.DeleteResult
	for _, it := range items {
		out = append(out, core.DeleteResult{Path: it.Path, Result: "success", SizeBytes: it.SizeBytes})
	}
	return out
}

func mixedResults() []core.AnalysisResult {
	item := func(p string, risk core.RiskLevel, safe bool) core.CleanableItem {
		return core.CleanableItem{Path: p, Label: filepath.Base(p), SizeBytes: 1 << 30, Domain: "dev_caches", Risk: risk, SafeToDelete: safe}
	}
	return []core.AnalysisResult{{Domain: "dev_caches", Items: []core.CleanableItem{
		item("/tmp/x/a", core.RiskSafe, true), item("/tmp/x/b", core.RiskSafe, true),
		item("/tmp/x/c", core.RiskWarn, false), item("/tmp/x/d", core.RiskDanger, false),
	}}}
}

func actionDeps(t *testing.T) (Deps, *fakeCleaner) {
	t.Helper()
	d, _ := fakeDeps(t)
	d.Analyze = mixedResults
	fc := &fakeCleaner{}
	d.Cleaner = func() Cleaner { return fc }
	d.AuditDir = t.TempDir()
	return d, fc
}

func plan(t *testing.T, tb *Toolbox, name, args string) *Plan {
	t.Helper()
	tool, ok := tb.Lookup(name)
	if !ok || !tool.Action {
		t.Fatalf("%s is not an action", name)
	}
	p, err := tool.Plan(context.Background(), json.RawMessage(args))
	if err != nil {
		t.Fatalf("%s plan: %v", name, err)
	}
	return p
}

func TestCleanPlanUsesShownItemsOnly(t *testing.T) {
	d, fc := actionDeps(t)
	tb := NewToolbox(d, false, false)
	p := plan(t, tb, "clean_safe", "{}")
	if !strings.Contains(strings.Join(p.Lines, "\n"), "2 elementos") || !strings.Contains(strings.Join(p.Lines, "\n"), "solo safe") {
		t.Fatalf("plan lines: %v", p.Lines)
	}
	// The machine changes after the plan is shown: the plan must not follow it.
	tb.deps.Analyze = func() []core.AnalysisResult { return fakeResults() }
	tb.Analysis(true)

	out, err := p.Execute()
	if err != nil {
		t.Fatal(err)
	}
	if len(fc.got) != 2 || fc.got[0].Path != "/tmp/x/a" || fc.got[1].Path != "/tmp/x/b" {
		t.Fatalf("cleaner got %+v", fc.got)
	}
	if !strings.Contains(out, "2 borrados") {
		t.Fatalf("result: %s", out)
	}
	raw, err := os.ReadFile(filepath.Join(d.AuditDir, "audit.json"))
	if err != nil || !strings.Contains(string(raw), `"approval_mode": "chat"`) {
		t.Fatalf("audit must record approval_mode chat: %v %s", err, raw)
	}
}

func TestCleanPlanReportsVanishedItems(t *testing.T) {
	d, fc := actionDeps(t)
	fc.result = func(items []core.CleanableItem) []core.DeleteResult {
		return []core.DeleteResult{{Path: items[0].Path, Result: "success", SizeBytes: 1 << 30}, {Path: items[1].Path, Result: "skipped-not-found"}}
	}
	out, err := plan(t, NewToolbox(d, false, false), "clean_safe", "{}").Execute()
	if err != nil || !strings.Contains(out, "1 borrado") || !strings.Contains(out, "1 ya no existía") {
		t.Fatalf("got %q %v", out, err)
	}
}

func TestCleanWithNothingSafeHasNoPlan(t *testing.T) {
	d, _ := actionDeps(t)
	tool, _ := NewToolbox(d, false, false).Lookup("clean_safe")
	_, err := tool.Plan(context.Background(), json.RawMessage(`{"domain":"browser"}`))
	var np NoPlan
	if !errors.As(err, &np) || !strings.Contains(np.Msg, "no hay nada seguro") {
		t.Fatalf("want NoPlan, got %v", err)
	}
}

func TestPlanDoesNotRunUntilExecute(t *testing.T) {
	d, fc := actionDeps(t)
	saves, opens, exports := 0, 0, 0
	d.SaveReport = func([]core.AnalysisResult) (reporter.Saved, error) {
		saves++
		return reporter.Saved{Dir: "/tmp/r"}, nil
	}
	d.Open = func(string, bool) (string, error) { opens++; return "/tmp/r/report.html", nil }
	d.Export = func(string, string, bool) (string, []string, error) { exports++; return "/tmp/o", nil, nil }
	saveFakeReport(t)
	tb := NewToolbox(d, false, true)
	plans := []*Plan{
		plan(t, tb, "clean_safe", "{}"), plan(t, tb, "save_report", "{}"),
		plan(t, tb, "open_report", "{}"), plan(t, tb, "export_report", `{"dest":"/tmp/destino"}`),
	}
	if fc.calls+saves+opens+exports != 0 {
		t.Fatalf("planning ran something: clean=%d save=%d open=%d export=%d", fc.calls, saves, opens, exports)
	}
	for _, p := range plans {
		if _, err := p.Execute(); err != nil {
			t.Fatalf("%s: %v", p.Tool, err)
		}
	}
	if fc.calls != 1 || saves != 1 || opens != 1 || exports != 1 {
		t.Fatalf("each action must run once on Execute: clean=%d save=%d open=%d export=%d", fc.calls, saves, opens, exports)
	}
}

func saveFakeReport(t *testing.T) {
	t.Helper()
	if _, err := reporter.SaveReport(reporter.Build(reporter.Inputs{Now: testNow})); err != nil {
		t.Fatal(err)
	}
}

func TestExportPlanResolvesDestination(t *testing.T) {
	d, _ := actionDeps(t)
	saveFakeReport(t)
	dest := t.TempDir()
	tb := NewToolbox(d, false, false)
	p := plan(t, tb, "export_report", `{"dest":"`+dest+`","share":true}`)
	if !strings.Contains(strings.Join(p.Lines, "\n"), "share") {
		t.Fatalf("plan must name the variant: %v", p.Lines)
	}
	if _, err := p.Execute(); err != nil {
		t.Fatal(err)
	}
	if m, _ := filepath.Glob(filepath.Join(dest, reporter.ExportPrefix+"*-share", reporter.FileHTML)); len(m) != 1 {
		t.Fatalf("export not written: %v", m)
	}
	tool, _ := tb.Lookup("export_report")
	if _, err := tool.Plan(context.Background(), json.RawMessage(`{"dest":"relativa"}`)); err == nil {
		t.Fatal("a relative destination must be refused when planning")
	}
	p = plan(t, tb, "export_report", "{}")
	if !strings.Contains(strings.Join(p.Lines, "\n"), "~/Downloads") {
		t.Fatalf("default destination is ~/Downloads: %v", p.Lines)
	}
}

func TestWatchActionsTargetState(t *testing.T) {
	d, _ := actionDeps(t)
	d.Engine = &watch.Engine{Eval: watch.NewEvaluator(), Notifier: &watch.Notifier{Enabled: true}}
	d.Engine.SetPaused(true)
	tb := NewToolbox(d, false, true)
	out, err := plan(t, tb, "watch_pause", "{}").Execute()
	if err != nil || !strings.Contains(out, "ya estaba en pausa") || !d.Engine.Status().Paused {
		t.Fatalf("got %q %v", out, err)
	}
	if out, _ := plan(t, tb, "watch_resume", "{}").Execute(); d.Engine.Status().Paused || !strings.Contains(out, "reanudada") {
		t.Fatalf("resume: %q", out)
	}
	if out, _ := plan(t, tb, "notifications", `{"on":false}`).Execute(); d.Engine.Status().Notify || !strings.Contains(out, "desactivadas") {
		t.Fatalf("notifications off: %q", out)
	}
	if out, _ := plan(t, tb, "notifications", `{"on":false}`).Execute(); !strings.Contains(out, "ya estaban desactivadas") {
		t.Fatalf("no-op: %q", out)
	}
}
