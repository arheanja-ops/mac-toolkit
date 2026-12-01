package chat

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/arheanja-ops/mac-toolkit/internal/ai"
	"github.com/arheanja-ops/mac-toolkit/internal/core"
	"github.com/arheanja-ops/mac-toolkit/internal/reporter"
	"github.com/arheanja-ops/mac-toolkit/internal/watch"
)

var testNow = time.Date(2026, 11, 27, 10, 0, 0, 0, time.Local)

func fakeResults() []core.AnalysisResult {
	return []core.AnalysisResult{{
		Domain: "dev_caches", Severity: core.SeverityHigh, TotalSize: 3 << 30,
		Items: []core.CleanableItem{
			{Path: "/Users/someone/Library/Caches/x", Label: "x-cache", SizeBytes: 2 << 30, Domain: "dev_caches", SafeToDelete: true, Risk: core.RiskSafe},
			{Path: "/Users/someone/.docker/" + strings.Repeat("a", 64), Label: "img " + strings.Repeat("a", 64), SizeBytes: 1 << 30, Domain: "dev_caches", Risk: core.RiskWarn},
		},
	}}
}

func fakeDeps(t *testing.T) (Deps, *int) {
	t.Helper()
	calls := 0
	core.ReportsDirOverride = t.TempDir()
	t.Cleanup(func() { core.ReportsDirOverride = "" })
	snap := func(m map[string]any) func() (map[string]any, error) {
		return func() (map[string]any, error) { return m, nil }
	}
	return Deps{
		Analyze: func() []core.AnalysisResult { calls++; return fakeResults() },
		Memory: snap(map[string]any{"used_pct": 71.5, "pressure_level": "Normal",
			"top_memory": []map[string]any{{"name": "Navegador", "mem_mb": 2048.0}, {"name": "Editor"}}}),
		CPU:     snap(map[string]any{"idle_pct": 80.0, "top_cpu": []map[string]any{{"name": "Compilador"}}}),
		System:  snap(map[string]any{"chip": "Apple M2", "thermal": "Normal"}),
		Battery: snap(map[string]any{"health_percent": 90}),
		Network: snap(map[string]any{"online": true, "wifi_ssid": "MiRed", "interface": "en0"}),
		Processes: snap(map[string]any{
			"apps":    []map[string]any{{"name": "Navegador", "mem_mb": 2048.0, "procs": 12}, {"name": "Editor"}},
			"top_cpu": []map[string]any{{"pid": 4242, "name": "Compilador"}},
			"summary": map[string]any{"total": 400},
		}),
		Metrics: func() ai.Metrics { return ai.Metrics{} },
		Disk:    func() core.DiskSnapshot { return core.DiskSnapshot{} },
		History: watch.Store{Dir: t.TempDir()},
		Now:     func() time.Time { return testNow },
		Home:    "/Users/someone",
		// Report actions stay inside the temp reports folder; the opener is
		// disabled for the whole package (main_test.go).
		SaveReport: func(r []core.AnalysisResult) (reporter.Saved, error) {
			return reporter.SaveReport(reporter.Build(reporter.Inputs{Now: testNow, Results: r}))
		},
		Open:   reporter.OpenReport,
		Export: reporter.ExportReport,
	}, &calls
}

func run(t *testing.T, tb *Toolbox, name, args string) string {
	t.Helper()
	tool, ok := tb.Lookup(name)
	if !ok || tool.Run == nil {
		t.Fatalf("tool %q not found or not a read tool", name)
	}
	out, err := tool.Run(context.Background(), json.RawMessage(args))
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if !json.Valid([]byte(out)) {
		t.Fatalf("%s must return JSON, got %s", name, out)
	}
	return out
}

func TestReadToolsUseDepsOnly(t *testing.T) {
	d, _ := fakeDeps(t)
	tb := NewToolbox(d, false, false)
	if out := run(t, tb, "memory", "{}"); !strings.Contains(out, `"used_pct":71.5`) {
		t.Fatalf("memory: %s", out)
	}
	for _, n := range []string{"cpu", "system", "battery", "network", "processes", "doctor", "alerts", "history", "last_report"} {
		run(t, tb, n, "{}")
	}
}

func TestAnalyzeIsCachedPerSession(t *testing.T) {
	d, calls := fakeDeps(t)
	tb := NewToolbox(d, false, false)
	out := run(t, tb, "analyze", "{}")
	run(t, tb, "analyze", "")
	if *calls != 1 {
		t.Fatalf("want 1 analysis, got %d", *calls)
	}
	if !strings.Contains(out, `"age"`) || !strings.Contains(out, "~/Library/Caches/x") {
		t.Fatalf("local analyze must carry age and ~ paths: %s", out)
	}
	run(t, tb, "analyze", `{"refresh":true}`)
	if *calls != 2 {
		t.Fatalf("refresh must re-run, got %d", *calls)
	}
}

func TestRemoteResultsAreAggregates(t *testing.T) {
	d, _ := fakeDeps(t)
	tb := NewToolbox(d, true, false)
	for _, n := range []string{"analyze", "processes", "memory", "cpu", "network", "system", "battery", "doctor", "history", "alerts", "last_report"} {
		out := run(t, tb, n, "{}")
		for _, bad := range []string{"/", "~", "someone", "x-cache", strings.Repeat("a", 32), "MiRed", "4242", "Editor"} {
			if strings.Contains(out, bad) {
				t.Errorf("remote %s leaks %q: %s", n, bad, out)
			}
		}
	}
	if out := run(t, tb, "processes", "{}"); !strings.Contains(out, "Navegador") {
		t.Fatalf("remote processes keeps only the top app name: %s", out)
	}
}

func TestDoctorNeverCallsGroq(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("the chat doctor must never call Groq")
	}))
	defer srv.Close()
	t.Setenv("GROQ_API_KEY", "k")
	t.Setenv("GROQ_BASE_URL", srv.URL)
	d, _ := fakeDeps(t)
	out := run(t, NewToolbox(d, false, false), "doctor", "{}")
	if !strings.Contains(out, "heur") {
		t.Fatalf("doctor must use the local heuristic: %s", out)
	}
}

func TestWatchToolsOnlyInTUI(t *testing.T) {
	d, _ := fakeDeps(t)
	names := func(defs []ToolDef) string {
		var s []string
		for _, x := range defs {
			s = append(s, x.Name)
		}
		return strings.Join(s, ",")
	}
	cli := names(NewToolbox(d, false, false).Defs())
	for _, n := range []string{"watch_pause", "watch_resume", "notifications"} {
		if strings.Contains(cli, n) {
			t.Fatalf("%s must not be offered in the CLI: %s", n, cli)
		}
	}
	tui := names(NewToolbox(d, false, true).Defs())
	for _, n := range []string{"watch_pause", "watch_resume", "notifications", "clean_safe", "save_report", "open_report", "export_report", "analyze"} {
		if !strings.Contains(tui, n) {
			t.Fatalf("%s missing in the TUI: %s", n, tui)
		}
	}
	if _, ok := NewToolbox(d, false, false).Lookup("watch_pause"); ok {
		t.Fatal("a TUI-only tool must not be callable in the CLI")
	}
}

func TestAlertsFromHistoryInCLI(t *testing.T) {
	d, _ := fakeDeps(t)
	ev := watch.Event{Time: testNow.Add(-30 * time.Minute), Kind: watch.EventAlert,
		Alert: watch.Alert{Rule: "mem_pressure", Title: "Presión de memoria", Severity: "warn", State: watch.StateActive}}
	if err := d.History.Append(watch.Record{Type: watch.RecordEvent, Event: &ev}); err != nil {
		t.Fatal(err)
	}
	out := run(t, NewToolbox(d, false, false), "alerts", "{}")
	if !strings.Contains(out, `"source":"history"`) || !strings.Contains(out, "mem_pressure") {
		t.Fatalf("alerts: %s", out)
	}
}

func TestHistoryRejectsBadTimes(t *testing.T) {
	d, _ := fakeDeps(t)
	tool, _ := NewToolbox(d, false, false).Lookup("history")
	if _, err := tool.Run(context.Background(), json.RawMessage(`{"since":"ayer"}`)); err == nil {
		t.Fatal("an invalid time must be an error the model can read")
	}
}

func TestResultsRoundFloats(t *testing.T) {
	d, _ := fakeDeps(t)
	d.Memory = func() (map[string]any, error) { return map[string]any{"used_gb": 13.450775146484375}, nil }
	for _, remote := range []bool{false, true} {
		out := run(t, NewToolbox(d, remote, false), "memory", "{}")
		if !strings.Contains(out, `"used_gb":13.45`) || strings.Contains(out, "13.4507") {
			t.Fatalf("remote=%v: floats must be rounded: %s", remote, out)
		}
	}
}
