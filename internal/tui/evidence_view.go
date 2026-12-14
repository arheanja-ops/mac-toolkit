package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/arheanja-ops/mac-toolkit/internal/ai"
	"github.com/arheanja-ops/mac-toolkit/internal/core"
	"github.com/arheanja-ops/mac-toolkit/internal/evidence"
	"github.com/arheanja-ops/mac-toolkit/internal/reporter"
	"github.com/arheanja-ops/mac-toolkit/internal/watch"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// evidenceDays is the history window of the TUI entry: the whole retention.
const evidenceDays = 7

// Package vars so tests never read the real history, probe the machine or read
// the clock. Saving, the browser and the opener are injected one level down
// (evidence.RunBrowser, reporter.OpenFn), as in the command's tests.
var (
	evidenceNowFn     = time.Now
	evidenceHostFn    = func() reporter.Host { return reporter.HostFromMetrics(ai.CollectMetrics()) }
	evidenceRecordsFn = func(from, to time.Time) ([]watch.Record, error) {
		return watch.Store{Dir: core.HistoryDir()}.Read(from, to)
	}
)

// lastEvidence is the run saved by this session. The view runs off the event
// loop, so it is shared through a mutex instead of a model field.
var (
	lastEvidenceMu sync.Mutex
	lastEvidence   *evidence.Saved
)

func setLastEvidence(s *evidence.Saved) {
	lastEvidenceMu.Lock()
	defer lastEvidenceMu.Unlock()
	lastEvidence = s
}

func getLastEvidence() (evidence.Saved, bool) {
	lastEvidenceMu.Lock()
	defer lastEvidenceMu.Unlock()
	if lastEvidence == nil {
		return evidence.Saved{}, false
	}
	return *lastEvidence, true
}

// runEvidence builds the report from the listening history and saves it in the
// reports folder (html, json and, when a browser exists, pdf). It writes only
// there and reads the system only through the injected sources.
func runEvidence(width, days int) (string, error) {
	w := usableWidth(width)
	lang := evidence.LangFromEnv(os.Getenv("LANG"))
	now := evidenceNowFn()
	recs, err := evidenceRecordsFn(now.Add(-time.Duration(days)*24*time.Hour), now)
	if err != nil {
		return "", err
	}
	e := evidence.Build(evidence.Inputs{Now: now, Days: days, Lang: lang, Records: recs,
		Host: evidenceHostFn(), ToolVersion: reporter.ToolVersion})
	saved, err := evidence.Save(e, true)
	if err != nil {
		return "", err
	}
	setLastEvidence(&saved)
	return strings.Join(evidenceLines(e, saved, lang, w), "\n") + "\n", nil
}

// evidenceLines lays out verdict, rules and saved paths for the width w.
func evidenceLines(e evidence.Evidence, saved evidence.Saved, lang string, w int) []string {
	v := evidence.Text(lang, "verdict_"+string(e.Result.Verdict))
	lines := []string{lipgloss.NewStyle().Foreground(evidenceColor(e.Result.Verdict)).Bold(true).
		Render(truncateToWidth(v, w)), ""}
	if e.Result.Verdict == evidence.VerdictNoData {
		m := e.Measures
		lines = append(lines,
			kvLine("Cobertura", fmt.Sprintf("%d días · %d muestras", m.DaysWithData, m.Samples), w))
		lines = append(lines, noteLines(evidence.Textf(lang, "no_data_need", evidence.MinDays, evidence.MinSamples), w)...)
		lines = append(lines, noteLines(evidence.Text(lang, "no_data_hint"), w)...)
	} else {
		for _, f := range e.Result.Findings {
			lines = append(lines, findingLine(f, lang, w))
		}
	}
	lines = append(lines, "", kvLine("Carpeta", "", w),
		"  "+hdrLabelStyle.Render(truncateToWidth(tildePath(saved.Dir), w-2)),
		kvLine("Archivos", savedNames(saved), w))
	if !saved.PDF {
		lines = append(lines, noteLines(pdfNotice(saved.PDFErr), w)...)
	}
	return append(lines, "", hdrLabelStyle.Render(truncateToWidth(evidenceKeys(saved), w)))
}

func evidenceKeys(saved evidence.Saved) string {
	if saved.PDF {
		return "⏎ abrir el pdf · e exportar · r regenerar"
	}
	return "⏎ abrir el html · e exportar · r regenerar"
}

func pdfNotice(err error) string {
	if err == evidence.ErrNoBrowser {
		return "Sin PDF: instala Chrome, Edge, Brave o Chromium, o imprime el html a PDF."
	}
	return "Sin PDF: el html está completo; ábrelo e imprímelo a PDF."
}

func savedNames(s evidence.Saved) string {
	names := make([]string, len(s.Files))
	for i, f := range s.Files {
		names[i] = filepath.Base(f)
	}
	return strings.Join(names, " · ")
}

// findingLine is "mark name  value  umbral a/p %". Below 50 cells the word
// "umbral" goes first, then the name is cut; the value always survives.
func findingLine(f evidence.Finding, lang string, w int) string {
	mark, color := levelMark(f.Level)
	tail := fmt.Sprintf("%3.0f%%  umbral %g/%g%%", f.Value, f.Attention, f.Problem)
	if w < 50 {
		tail = fmt.Sprintf("%3.0f%% %g/%g%%", f.Value, f.Attention, f.Problem)
	}
	nameW := max(w-lipgloss.Width(tail)-3, 4)
	name := padCell(truncateToWidth(evidence.Text(lang, "finding_"+f.ID), nameW), nameW)
	return truncateToWidth(lipgloss.NewStyle().Foreground(color).Render(mark)+" "+name+" "+tail, w)
}

func levelMark(l evidence.Level) (string, lipgloss.Color) {
	switch l {
	case evidence.LevelProblem:
		return "✗", riskDanger
	case evidence.LevelAttention:
		return "⚠", riskWarn
	}
	return "✓", riskSafe
}

func evidenceColor(v evidence.Verdict) lipgloss.Color {
	switch v {
	case evidence.VerdictOK:
		return riskSafe
	case evidence.VerdictAttention, evidence.VerdictNoData:
		return riskWarn
	}
	return riskDanger
}

// execEvidenceEnter is Enter on Evidence: with the view already open and a run
// saved it opens the PDF (or the html without one); otherwise it generates.
func (m model) execEvidenceEnter() (tea.Model, tea.Cmd) {
	saved, ok := getLastEvidence()
	if m.openView != viewEvidence || !ok {
		return m.runView(viewEvidence)
	}
	target := filepath.Join(saved.Dir, evidence.FileHTML)
	if saved.PDF {
		target = filepath.Join(saved.Dir, evidence.FilePDF)
	}
	if err := reporter.OpenFile(target); err != nil {
		m.detail.SetContent(padLines("Error: " + err.Error()))
	}
	return m, nil
}

// renderEvidenceExportForm is the export form when it targets the evidence.
func renderEvidenceExportForm(input string, w int) string {
	lines := []string{
		tableHeaderStyle.Render(truncateToWidth("Exportar la evidencia", w)),
		"",
		truncateToWidth("Carpeta de destino:", w),
		truncateToWidth("> "+input+"_", w),
		"",
		hdrLabelStyle.Render(truncateToWidth("Se crea una carpeta nueva; nada se sobrescribe.", w)),
		hdrLabelStyle.Render(truncateToWidth("⏎ exportar · Esc cancelar", w)),
	}
	return strings.Join(lines, "\n") + "\n"
}

// runExportEvidence copies the evidence generated in this session into a new
// folder under dest (evidence.Export: absolute path, never overwrites).
func runExportEvidence(width int, dest string) (string, error) {
	w := usableWidth(width)
	saved, ok := getLastEvidence()
	if !ok {
		return truncateToWidth("Genera primero la evidencia (⏎ en Evidence) y luego expórtala con e.", w) + "\n", nil
	}
	home, _ := os.UserHomeDir()
	dir, files, err := evidence.Export(saved, reporter.ExpandHome(dest, home))
	if err != nil {
		return "", err
	}
	lines := []string{
		lipgloss.NewStyle().Foreground(riskSafe).Bold(true).Render("✓ Evidencia exportada"),
		"",
		kvLine("Carpeta", "", w),
		"  " + hdrLabelStyle.Render(truncateToWidth(tildePath(dir), w-2)),
		kvLine("Archivos", files2names(files), w),
	}
	return strings.Join(lines, "\n") + "\n", nil
}
