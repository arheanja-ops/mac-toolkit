package evidence

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/arheanja-ops/mac-toolkit/internal/core"
	"github.com/arheanja-ops/mac-toolkit/internal/reporter"
)

// Files of an evidence folder.
const (
	FileHTML = "evidence.html"
	FileJSON = "evidence.json"
	FilePDF  = "evidence.pdf"
)

// Saved is what Save wrote. PDF is false when the PDF was not asked for or
// could not be made; PDFErr says why in the second case.
type Saved struct {
	Dir    string
	Files  []string
	PDF    bool
	PDFErr error
}

// Save writes the report in a new folder under the reports folder
// (evidence_<time>, or evidence_<time>_share). A PDF problem never fails the
// save: the HTML and JSON are always delivered.
func Save(e Evidence, withPDF bool) (Saved, error) {
	dir := core.NewReportDir("evidence_")
	if e.Variant == VariantShare {
		dir += "_share"
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0o700); err != nil {
		return Saved{}, fmt.Errorf("creating reports dir: %w", err)
	}
	dir, err := newDir(dir)
	if err != nil {
		return Saved{}, err
	}
	s := Saved{Dir: dir}
	html, err := e.HTML()
	if err != nil {
		return s, err
	}
	js, err := e.JSON()
	if err != nil {
		return s, err
	}
	for _, f := range []struct {
		name string
		data []byte
	}{{FileHTML, html}, {FileJSON, js}} {
		p := filepath.Join(dir, f.name)
		if err := os.WriteFile(p, f.data, 0o600); err != nil {
			return s, fmt.Errorf("writing %s: %w", f.name, err)
		}
		s.Files = append(s.Files, p)
	}
	if withPDF {
		pdf := filepath.Join(dir, FilePDF)
		if s.PDFErr = MakePDF(filepath.Join(dir, FileHTML), pdf); s.PDFErr == nil {
			s.PDF = true
			s.Files = append(s.Files, pdf)
		}
	}
	return s, nil
}

// newDir creates path, or path-2, -3… when it exists: two saves in the same
// second never share a folder.
func newDir(path string) (string, error) {
	for i := 1; i <= 99; i++ {
		p := path
		if i > 1 {
			p = fmt.Sprintf("%s-%d", path, i)
		}
		err := os.Mkdir(p, 0o700)
		if err == nil {
			return p, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return "", fmt.Errorf("creating %s: %w", p, err)
		}
	}
	return "", fmt.Errorf("too many evidence folders named %s", path)
}

// Export copies a saved run to dest with the same safe copy as `report --out`.
func Export(s Saved, dest string) (string, []string, error) {
	names := make([]string, len(s.Files))
	for i, f := range s.Files {
		names[i] = filepath.Base(f)
	}
	return reporter.ExportFolder(s.Dir, dest, reporter.ExportPrefix+filepath.Base(s.Dir), names)
}
