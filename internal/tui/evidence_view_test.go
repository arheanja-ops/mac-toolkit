package tui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/arheanja-ops/mac-toolkit/internal/core"
	"github.com/arheanja-ops/mac-toolkit/internal/evidence"
	"github.com/arheanja-ops/mac-toolkit/internal/monitor"
	"github.com/arheanja-ops/mac-toolkit/internal/reporter"
	"github.com/arheanja-ops/mac-toolkit/internal/watch"

	tea "github.com/charmbracelet/bubbletea"
)

type evTUIEnv struct {
	reports string
	opened  []string
	runs    int
}

// newEvTUIEnv isolates every side effect: temp reports folder, synthetic
// history, fake host, fake browser and fake opener.
func newEvTUIEnv(t *testing.T, recs []watch.Record) *evTUIEnv {
	t.Helper()
	e := &evTUIEnv{reports: filepath.Join(t.TempDir(), "reports")}
	oldR, oldRec, oldHost, oldNow := core.ReportsDirOverride, evidenceRecordsFn, evidenceHostFn, evidenceNowFn
	oldEx, oldRun, oldOpen := evidence.BrowserExists, evidence.RunBrowser, reporter.OpenFn
	core.ReportsDirOverride = e.reports
	evidenceRecordsFn = func(time.Time, time.Time) ([]watch.Record, error) { return recs, nil }
	evidenceHostFn = func() reporter.Host { return reporter.Host{Model: "TestBook1,1", Chip: "Test Chip", RAM: "16 GB"} }
	evidenceNowFn = func() time.Time { return time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC) }
	evidence.BrowserExists = func(p string) bool { return strings.Contains(p, "Google Chrome") }
	evidence.RunBrowser = func(_ context.Context, _ string, args ...string) error {
		e.runs++
		for _, a := range args {
			if strings.HasPrefix(a, "--print-to-pdf=") {
				return os.WriteFile(strings.TrimPrefix(a, "--print-to-pdf="), []byte("%PDF-1.4"), 0o600)
			}
		}
		return nil
	}
	reporter.OpenFn = func(p string) error { e.opened = append(e.opened, p); return nil }
	setLastEvidence(nil)
	t.Setenv("LANG", "es_CO.UTF-8")
	t.Cleanup(func() {
		core.ReportsDirOverride, evidenceRecordsFn, evidenceHostFn, evidenceNowFn = oldR, oldRec, oldHost, oldNow
		evidence.BrowserExists, evidence.RunBrowser, reporter.OpenFn = oldEx, oldRun, oldOpen
		setLastEvidence(nil)
	})
	return e
}

// badWeekRecords is 3 synthetic days with memory under pressure and full swap.
func badWeekRecords() []watch.Record {
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	var recs []watch.Record
	for d := 1; d <= 3; d++ {
		for i := 0; i < 400; i++ {
			s := watch.Sample{Time: now.Add(-time.Duration(d)*24*time.Hour + time.Duration(i)*time.Minute),
				MemOK: true, MemUsedPct: 88, Pressure: monitor.PressureWarning, SwapOK: true, SwapUsedPct: 92}
			recs = append(recs, watch.Record{Type: watch.RecordSample, Sample: &s})
		}
	}
	return recs
}

func TestEvidenceIsInReportsMenu(t *testing.T) {
	found := false
	for _, a := range buildActions() {
		if a.group == "Reports" && a.label == "Evidence" && a.view == viewEvidence {
			found = true
		}
	}
	if !found || viewEvidence.runner() == nil || viewTitles[viewEvidence] == "" {
		t.Fatal("Reports must have an Evidence entry backed by a view with runner and title")
	}
}

func TestEvidenceShowsVerdictRulesAndPaths(t *testing.T) {
	e := newEvTUIEnv(t, badWeekRecords())
	out, err := runEvidence(80, 7)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"memoria insuficiente", "Presión de memoria", "umbral", "evidence.pdf", "evidence.html"} {
		if !strings.Contains(out, want) {
			t.Errorf("output must contain %q:\n%s", want, out)
		}
	}
	if dirs, _ := filepath.Glob(filepath.Join(e.reports, "evidence_*")); len(dirs) != 1 {
		t.Fatalf("exactly one evidence folder expected, got %v", dirs)
	}
	if e.runs != 1 {
		t.Fatalf("the browser must run once, ran %d", e.runs)
	}
}

func TestEvidenceInsufficientDataDoesNotConclude(t *testing.T) {
	newEvTUIEnv(t, nil)
	out, err := runEvidence(80, 7)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "Datos insuficientes") || strings.Contains(out, "umbral") {
		t.Fatalf("must warn and not list rules:\n%s", out)
	}
}

func TestEvidenceUsesEnglishWhenLangIsNotSpanish(t *testing.T) {
	newEvTUIEnv(t, badWeekRecords())
	t.Setenv("LANG", "en_US.UTF-8")
	out, _ := runEvidence(80, 7)
	if !strings.Contains(out, "insufficient memory") {
		t.Fatalf("want the English verdict:\n%s", out)
	}
}

func TestEvidenceNoBrowserKeepsHTMLAndSaysSo(t *testing.T) {
	newEvTUIEnv(t, badWeekRecords())
	evidence.BrowserExists = func(string) bool { return false }
	out, err := runEvidence(80, 7)
	if err != nil || !strings.Contains(out, "evidence.html") || strings.Contains(out, "evidence.pdf") ||
		!strings.Contains(out, "Sin PDF") {
		t.Fatalf("want html only and a notice (%v):\n%s", err, out)
	}
}

func TestEvidenceFitsNarrowWidths(t *testing.T) {
	newEvTUIEnv(t, badWeekRecords())
	for _, w := range []int{80, 60, 40, 30} {
		out, err := runEvidence(w, 7)
		if err != nil {
			t.Fatal(err)
		}
		assertLinesFit(t, "evidence", out, usableWidth(w))
	}
}

func TestEvidenceEnterGeneratesThenOpensPDF(t *testing.T) {
	e := newEvTUIEnv(t, badWeekRecords())
	m := sizedAt(80, 24)
	nm, cmd := m.runView(viewEvidence)
	m = nm.(model)
	for _, msg := range drainCmd(cmd) {
		if r, ok := msg.(actionResultMsg); ok {
			m = m.onActionResult(r)
		}
	}
	m.running = false
	if len(e.opened) != 0 {
		t.Fatal("generating must not open anything")
	}
	nm, _ = m.execEvidenceEnter()
	if len(e.opened) != 1 || !strings.HasSuffix(e.opened[0], "evidence.pdf") {
		t.Fatalf("Enter on a generated report opens the PDF: %v", e.opened)
	}
}

func TestEvidenceEnterOpensHTMLWithoutPDF(t *testing.T) {
	e := newEvTUIEnv(t, badWeekRecords())
	evidence.BrowserExists = func(string) bool { return false }
	if _, err := runEvidence(80, 7); err != nil {
		t.Fatal(err)
	}
	m := sizedAt(80, 24)
	m.openView = viewEvidence
	m.execEvidenceEnter()
	if len(e.opened) != 1 || !strings.HasSuffix(e.opened[0], "evidence.html") {
		t.Fatalf("without PDF Enter opens the html: %v", e.opened)
	}
}

func TestEvidenceExportKeyCopiesToChosenFolder(t *testing.T) {
	e := newEvTUIEnv(t, badWeekRecords())
	if _, err := runEvidence(80, 7); err != nil {
		t.Fatal(err)
	}
	m := sizedAt(80, 24)
	m.openView = viewEvidence
	nm, _ := m.onKey(keyRunes('e'))
	m = nm.(model)
	if m.mode != exportMode || !m.exportEvidence || m.exportInput != "~/Downloads" {
		t.Fatalf("e must open the export form for the evidence: %+v", m.mode)
	}
	view := m.View()
	if !strings.Contains(view, "evidencia") {
		t.Fatalf("the form must say it exports the evidence:\n%s", view)
	}
	assertLinesFit(t, "evidence export form", view, 80)

	dest := filepath.Join(t.TempDir(), "out")
	if err := os.Mkdir(dest, 0o700); err != nil {
		t.Fatal(err)
	}
	m.exportInput = dest
	nm, cmd := m.onKey(tea.KeyMsg{Type: tea.KeyEnter})
	m = nm.(model)
	var res actionResultMsg
	for _, msg := range drainCmd(cmd) {
		if r, ok := msg.(actionResultMsg); ok {
			res = r
		}
	}
	if res.err != nil || !strings.Contains(res.out, "exportada") {
		t.Fatalf("want a confirmation, got %q (%v)", res.out, res.err)
	}
	if got, _ := filepath.Glob(filepath.Join(dest, "*", "evidence.html")); len(got) != 1 {
		t.Fatalf("the html must be copied under the chosen folder: %v", got)
	}
	if len(e.opened) != 0 {
		t.Fatal("exporting must not open anything")
	}
}

func TestEvidenceExportKeyOutsideEvidenceKeepsReportExport(t *testing.T) {
	newEvTUIEnv(t, nil)
	m := sizedAt(80, 24)
	nm, _ := m.onKey(keyRunes('e'))
	if nm.(model).exportEvidence {
		t.Fatal("e outside the Evidence view exports the last report")
	}
}

func TestEvidenceExportWithoutRunExplainsFirst(t *testing.T) {
	newEvTUIEnv(t, nil)
	out, err := runExportEvidence(80, t.TempDir())
	if err != nil || !strings.Contains(out, "Genera") {
		t.Fatalf("want a hint to generate first, got %q (%v)", out, err)
	}
}

func TestEvidenceFrameFits80x24(t *testing.T) {
	newEvTUIEnv(t, badWeekRecords())
	m := sizedAt(80, 24)
	nm, cmd := m.runView(viewEvidence)
	m = nm.(model)
	for _, msg := range drainCmd(cmd) {
		if r, ok := msg.(actionResultMsg); ok {
			m = m.onActionResult(r)
		}
	}
	view := m.View()
	assertLinesFit(t, "frame", view, 80)
	if h := strings.Count(view, "\n") + 1; h > 24 {
		t.Fatalf("frame taller than 24 rows: %d", h)
	}
}
