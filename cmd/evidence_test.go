package cmd

import (
	"bytes"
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
)

type evEnv struct {
	reports, history string
	browserRuns      int
	serialCalls      int
	opened           []string
}

// newEvEnv isolates every side effect: temp reports and history folders, a fake
// browser that writes a PDF, a fake serial reader and a fake opener.
func newEvEnv(t *testing.T) *evEnv {
	t.Helper()
	e := &evEnv{reports: filepath.Join(t.TempDir(), "reports"), history: filepath.Join(t.TempDir(), "history")}
	oldR, oldH, oldExists, oldRun, oldSerial, oldOpen, oldHost := core.ReportsDirOverride, core.HistoryDirOverride,
		evidence.BrowserExists, evidence.RunBrowser, evidence.ReadSerial, reporter.OpenFn, collectHost
	core.ReportsDirOverride, core.HistoryDirOverride = e.reports, e.history
	evidence.BrowserExists = func(p string) bool { return strings.Contains(p, "Google Chrome") }
	evidence.RunBrowser = func(ctx context.Context, bin string, args ...string) error {
		e.browserRuns++
		for _, a := range args {
			if strings.HasPrefix(a, "--print-to-pdf=") {
				return os.WriteFile(strings.TrimPrefix(a, "--print-to-pdf="), []byte("%PDF-1.4"), 0o600)
			}
		}
		return nil
	}
	evidence.ReadSerial = func() (string, error) { e.serialCalls++; return "SERIAL-TEST-001", nil }
	reporter.OpenFn = func(p string) error { e.opened = append(e.opened, p); return nil }
	collectHost = func() reporter.Host { return reporter.Host{Model: "TestBook1,1", Chip: "Test Chip", RAM: "16 GB"} }
	t.Cleanup(func() {
		core.ReportsDirOverride, core.HistoryDirOverride = oldR, oldH
		evidence.BrowserExists, evidence.RunBrowser, evidence.ReadSerial = oldExists, oldRun, oldSerial
		reporter.OpenFn, collectHost = oldOpen, oldHost
	})
	return e
}

// badWeek writes 3 days of history with memory under pressure and a full swap.
func (e *evEnv) badWeek(t *testing.T) {
	t.Helper()
	store := watch.Store{Dir: e.history}
	now := time.Now()
	for d := 1; d <= 3; d++ {
		for i := 0; i < 400; i++ {
			s := watch.Sample{Time: now.Add(-time.Duration(d)*24*time.Hour + time.Duration(i)*time.Minute),
				MemOK: true, MemUsedPct: 88, Pressure: monitor.PressureWarning, SwapOK: true, SwapUsedPct: 92}
			if err := store.Append(watch.Record{Type: watch.RecordSample, Sample: &s}); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func (e *evEnv) saved(t *testing.T) []string {
	entries, _ := filepath.Glob(filepath.Join(e.reports, "evidence_*"))
	return entries
}

func TestEvidenceRejectsBadFlagsAndWritesNothing(t *testing.T) {
	e := newEvEnv(t)
	cases := map[string]evidenceOpts{
		"days 0":             {Days: 0},
		"days 8":             {Days: 8},
		"days -1":            {Days: -1},
		"share and serial":   {Days: 7, Share: true, IncludeSerial: true},
		"bad lang":           {Days: 7, Lang: "fr"},
		"relative out":       {Days: 7, Out: "out"},
		"out inside reports": {Days: 7, Out: filepath.Join(e.reports, "x")},
	}
	for name, o := range cases {
		var out bytes.Buffer
		if err := runEvidence(o, &out); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
	if len(e.saved(t)) != 0 || e.browserRuns != 0 || e.serialCalls != 0 {
		t.Fatal("a rejected command must write and run nothing")
	}
}

func TestEvidenceDaysErrorMentionsRetention(t *testing.T) {
	newEvEnv(t)
	err := runEvidence(evidenceOpts{Days: 8}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "7") {
		t.Fatalf("error should explain the 7-day limit: %v", err)
	}
}

func TestEvidenceEmptyHistoryExplainsAndSucceeds(t *testing.T) {
	e := newEvEnv(t)
	var out bytes.Buffer
	if err := runEvidence(evidenceOpts{Days: 7, Lang: "es"}, &out); err != nil {
		t.Fatalf("empty history is not an error: %v", err)
	}
	if !strings.Contains(out.String(), evidence.Text("es", "verdict_no_data")) {
		t.Fatalf("output must say there is not enough data:\n%s", out.String())
	}
	if dirs := e.saved(t); len(dirs) != 1 {
		t.Fatalf("the report folder should exist: %v", dirs)
	}
}

func TestEvidenceBadWeekPrintsVerdictAndFiles(t *testing.T) {
	e := newEvEnv(t)
	e.badWeek(t)
	var out bytes.Buffer
	if err := runEvidence(evidenceOpts{Days: 7, Lang: "en"}, &out); err != nil {
		t.Fatal(err)
	}
	s := out.String()
	for _, want := range []string{evidence.Text("en", "verdict_memory"), "evidence.html", "evidence.pdf"} {
		if !strings.Contains(s, want) {
			t.Errorf("output misses %q:\n%s", want, s)
		}
	}
	if e.serialCalls != 0 {
		t.Fatal("the serial must not be read unless asked")
	}
	dir := e.saved(t)[0]
	js, _ := os.ReadFile(filepath.Join(dir, "evidence.json"))
	if strings.Contains(string(js), "SERIAL-TEST-001") {
		t.Fatal("the serial must not be in the report by default")
	}
}

func TestEvidenceNoPDFAndBrowserMissing(t *testing.T) {
	e := newEvEnv(t)
	e.badWeek(t)
	var out bytes.Buffer
	if err := runEvidence(evidenceOpts{Days: 7, Lang: "en", NoPDF: true}, &out); err != nil || e.browserRuns != 0 {
		t.Fatalf("--no-pdf must not run a browser: %v runs=%d", err, e.browserRuns)
	}
	evidence.BrowserExists = func(string) bool { return false }
	out.Reset()
	if err := runEvidence(evidenceOpts{Days: 7, Lang: "en"}, &out); err != nil {
		t.Fatalf("a missing browser must not fail the command: %v", err)
	}
	if !strings.Contains(out.String(), "PDF") || !strings.Contains(out.String(), "evidence.html") {
		t.Fatalf("must explain how to get the PDF and still list the html:\n%s", out.String())
	}
}

func TestEvidenceSerialOnlyWhenAsked(t *testing.T) {
	e := newEvEnv(t)
	e.badWeek(t)
	if err := runEvidence(evidenceOpts{Days: 7, Lang: "en", IncludeSerial: true, NoPDF: true}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	js, _ := os.ReadFile(filepath.Join(e.saved(t)[0], "evidence.json"))
	if e.serialCalls != 1 || !strings.Contains(string(js), "SERIAL-TEST-001") {
		t.Fatalf("with --include-serial the serial is read once and kept: calls=%d", e.serialCalls)
	}
}

func TestEvidenceShareHasNoSerialOrAppNames(t *testing.T) {
	e := newEvEnv(t)
	e.badWeek(t)
	if err := runEvidence(evidenceOpts{Days: 7, Lang: "en", Share: true, NoPDF: true}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	dirs := e.saved(t)
	if len(dirs) != 1 || !strings.HasSuffix(dirs[0], "_share") || e.serialCalls != 0 {
		t.Fatalf("share run: dirs=%v serial=%d", dirs, e.serialCalls)
	}
}

func TestEvidenceOutCopiesTheFolder(t *testing.T) {
	e := newEvEnv(t)
	e.badWeek(t)
	dest := filepath.Join(t.TempDir(), "dl")
	if err := runEvidence(evidenceOpts{Days: 7, Lang: "en", Out: dest}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	got, _ := filepath.Glob(filepath.Join(dest, reporter.ExportPrefix+"evidence_*", "evidence.html"))
	if len(got) != 1 {
		t.Fatalf("export folder missing: %v", got)
	}
}

func TestEvidenceOpenPrefersPDF(t *testing.T) {
	e := newEvEnv(t)
	e.badWeek(t)
	if err := runEvidence(evidenceOpts{Days: 7, Lang: "en", Open: true}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if len(e.opened) != 1 || !strings.HasSuffix(e.opened[0], "evidence.pdf") {
		t.Fatalf("--open opens the PDF once: %v", e.opened)
	}
	e.opened = nil
	evidence.BrowserExists = func(string) bool { return false }
	_ = runEvidence(evidenceOpts{Days: 7, Lang: "en", Open: true}, &bytes.Buffer{})
	if len(e.opened) != 1 || !strings.HasSuffix(e.opened[0], "evidence.html") {
		t.Fatalf("without a PDF it opens the html: %v", e.opened)
	}
}

func TestLangFromEnv(t *testing.T) {
	for in, want := range map[string]string{"es_CO.UTF-8": "es", "es": "es", "en_US.UTF-8": "en", "": "en", "C": "en", "POSIX": "en", "fr_FR.UTF-8": "en"} {
		if got := langFromEnv(in); got != want {
			t.Errorf("langFromEnv(%q) = %q, want %q", in, got, want)
		}
	}
}
