package evidence

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/arheanja-ops/mac-toolkit/internal/core"
)

func tempReports(t *testing.T) string {
	t.Helper()
	old := core.ReportsDirOverride
	core.ReportsDirOverride = filepath.Join(t.TempDir(), "reports")
	t.Cleanup(func() { core.ReportsDirOverride = old })
	return core.ReportsDirOverride
}

func writePDF(t *testing.T) {
	fakeBrowser(t, func(ctx context.Context, bin string, args ...string) error {
		return os.WriteFile(arg(args, "--print-to-pdf="), []byte("%PDF-1.4"), 0o600)
	})
}

func TestSaveWritesPrivateFiles(t *testing.T) {
	reports := tempReports(t)
	writePDF(t)
	s, err := Save(build("en", badHistory(), ""), true)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(s.Dir) != reports || !strings.HasPrefix(filepath.Base(s.Dir), "evidence_") || !s.PDF {
		t.Fatalf("unexpected save: %+v", s)
	}
	if info, _ := os.Stat(s.Dir); info.Mode().Perm() != 0o700 {
		t.Fatalf("dir mode %v", info.Mode().Perm())
	}
	for _, name := range []string{"evidence.html", "evidence.json", "evidence.pdf"} {
		info, err := os.Stat(filepath.Join(s.Dir, name))
		if err != nil || info.Mode().Perm() != 0o600 {
			t.Fatalf("%s: %v mode=%v", name, err, info)
		}
	}
}

func TestSaveShareFolderName(t *testing.T) {
	tempReports(t)
	s, err := Save(build("en", badHistory(), "").Share(), false)
	if err != nil || !strings.HasSuffix(s.Dir, "_share") {
		t.Fatalf("share folder: %v %q", err, s.Dir)
	}
}

func TestSavePDFFailureKeepsHTML(t *testing.T) {
	tempReports(t)
	old := browserExists
	browserExists = func(string) bool { return false }
	t.Cleanup(func() { browserExists = old })
	s, err := Save(build("en", badHistory(), ""), true)
	if err != nil {
		t.Fatalf("a missing browser must not fail the save: %v", err)
	}
	if s.PDF || !errors.Is(s.PDFErr, ErrNoBrowser) {
		t.Fatalf("want no PDF and ErrNoBrowser, got %+v", s)
	}
	if _, err := os.Stat(filepath.Join(s.Dir, "evidence.html")); err != nil {
		t.Fatal("html must be there")
	}
}

func TestTwoSavesNeverShareAFolder(t *testing.T) {
	tempReports(t)
	a, err1 := Save(build("en", nil, ""), false)
	b, err2 := Save(build("en", nil, ""), false)
	if err1 != nil || err2 != nil || a.Dir == b.Dir {
		t.Fatalf("saves collided: %v %v %q %q", err1, err2, a.Dir, b.Dir)
	}
}

func TestExportCopiesAndNeverOverwrites(t *testing.T) {
	tempReports(t)
	writePDF(t)
	s, _ := Save(build("en", badHistory(), ""), true)
	dest := filepath.Join(t.TempDir(), "out")
	first, files, err := Export(s, dest)
	if err != nil || len(files) != 3 {
		t.Fatalf("export: %v %v", err, files)
	}
	second, _, err := Export(s, dest)
	if err != nil || second == first || !strings.HasSuffix(second, "-2") {
		t.Fatalf("second export must get a suffix: %v %q", err, second)
	}
}

func TestExportRejectsUnsafeDestinations(t *testing.T) {
	reports := tempReports(t)
	s, _ := Save(build("en", nil, ""), false)
	for name, dest := range map[string]string{"relative": "out", "inside reports": filepath.Join(reports, "x"), "empty": ""} {
		if _, _, err := Export(s, dest); err == nil {
			t.Errorf("%s destination must be rejected", name)
		}
	}
}

func TestParseSerial(t *testing.T) {
	got, err := parseSerial([]byte(`{"SPHardwareDataType":[{"machine_model":"TestBook1,1","serial_number":"ABC123XYZ"}]}`))
	if err != nil || got != "ABC123XYZ" {
		t.Fatalf("serial = %q, %v", got, err)
	}
	if _, err := parseSerial([]byte(`{"SPHardwareDataType":[]}`)); err == nil {
		t.Fatal("no hardware entry must be an error")
	}
	if _, err := parseSerial([]byte(`not json`)); err == nil {
		t.Fatal("bad json must be an error")
	}
}
