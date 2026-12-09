package reporter

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/arheanja-ops/mac-toolkit/internal/core"
)

func TestExportReportCopiesTheChosenVariant(t *testing.T) {
	withReportsDir(t)
	saved, err := SaveReport(Build(sampleInputs()))
	if err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(t.TempDir(), "nueva", "carpeta") // created on demand

	out, files, err := ExportReport(saved.Dir, dest, false)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(out) != dest || !strings.HasPrefix(filepath.Base(out), ExportPrefix) {
		t.Fatalf("export folder %q must be a new folder under %q", out, dest)
	}
	if len(files) != 3 {
		t.Fatalf("want md, json and html, got %v", files)
	}
	for i, p := range files {
		got, _ := os.ReadFile(p)
		want, _ := os.ReadFile(saved.Full[i])
		if string(got) != string(want) || len(got) == 0 {
			t.Fatalf("%s is not a copy of %s", p, saved.Full[i])
		}
		if info, _ := os.Stat(p); info.Mode().Perm() != 0o600 {
			t.Fatalf("%s must be private, got %v", p, info.Mode().Perm())
		}
	}

	// A second export of the same run never overwrites the first one.
	out2, _, err := ExportReport(saved.Dir, dest, false)
	if err != nil || out2 == out {
		t.Fatalf("second export must land in a new folder: %q (%v)", out2, err)
	}

	shareOut, shareFiles, err := ExportReport(saved.Dir, dest, true)
	if err != nil || !strings.HasSuffix(shareOut, "-share") || len(shareFiles) != 3 {
		t.Fatalf("share export: %q %v %v", shareOut, shareFiles, err)
	}
	got, _ := os.ReadFile(shareFiles[0])
	want, _ := os.ReadFile(saved.Share[0])
	if string(got) != string(want) {
		t.Fatal("share export must copy the share variant")
	}
}

func TestExportReportRefusesBadInput(t *testing.T) {
	root := withReportsDir(t)
	saved, err := SaveReport(Build(sampleInputs()))
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "un-archivo")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	cases := map[string]struct{ run, dest string }{
		"run outside the reports folder": {outside, t.TempDir()},
		"relative destination":           {saved.Dir, "relativa"},
		"empty destination":              {saved.Dir, "  "},
		"destination is a file":          {saved.Dir, file},
		"destination inside the reports": {saved.Dir, root},
	}
	for name, c := range cases {
		if _, _, err := ExportReport(c.run, c.dest, false); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}

func TestExpandHome(t *testing.T) {
	for in, want := range map[string]string{
		"~":              "/Users/someone",
		"~/Downloads":    "/Users/someone/Downloads",
		" /tmp/x ":       "/tmp/x",
		"~otro/Download": "~otro/Download",
	} {
		if got := ExpandHome(in, "/Users/someone"); got != want {
			t.Errorf("ExpandHome(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestValidateDestMatchesExportRules(t *testing.T) {
	reports := t.TempDir()
	old := core.ReportsDirOverride
	core.ReportsDirOverride = reports
	t.Cleanup(func() { core.ReportsDirOverride = old })
	for name, dest := range map[string]string{"relative": "out", "empty": "", "inside reports": filepath.Join(reports, "x")} {
		if _, err := ValidateDest(dest); err == nil {
			t.Errorf("%s must be rejected", name)
		}
	}
	if got, err := ValidateDest(filepath.Join(t.TempDir(), "ok")); err != nil || got == "" {
		t.Fatalf("a fresh absolute folder is valid: %q %v", got, err)
	}
}

func TestOpenFileGuards(t *testing.T) {
	reports := t.TempDir()
	old, oldOpen := core.ReportsDirOverride, OpenFn
	core.ReportsDirOverride = reports
	var opened []string
	OpenFn = func(p string) error { opened = append(opened, p); return nil }
	t.Cleanup(func() { core.ReportsDirOverride, OpenFn = old, oldOpen })

	inside := filepath.Join(reports, "evidence_x", "evidence.pdf")
	if err := os.MkdirAll(filepath.Dir(inside), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(inside, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "f.pdf")
	_ = os.WriteFile(outside, []byte("x"), 0o600)

	if err := OpenFile(outside); err == nil || len(opened) != 0 {
		t.Fatal("a file outside the reports folder must be refused")
	}
	if err := OpenFile("relative.pdf"); err == nil {
		t.Fatal("a relative path must be refused")
	}
	if err := OpenFile(filepath.Join(reports, "evidence_x", "missing.pdf")); err == nil {
		t.Fatal("a missing file must be refused")
	}
	if err := OpenFile(inside); err != nil || len(opened) != 1 || opened[0] != inside {
		t.Fatalf("inside file must open once: %v %v", err, opened)
	}
}
