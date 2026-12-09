package evidence

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// ErrNoBrowser means no Chromium browser was found to print the PDF.
var ErrNoBrowser = errors.New("no Chromium browser found")

// pdfTimeout bounds the browser run; a var so tests can shorten it.
var pdfTimeout = 30 * time.Second

// BrowserExists and RunBrowser are the seams tests replace, so no test looks
// at the real /Applications or launches a browser.
var (
	BrowserExists = func(p string) bool { _, err := os.Stat(p); return err == nil }
	RunBrowser    = func(ctx context.Context, bin string, args ...string) error {
		return exec.CommandContext(ctx, bin, args...).Run()
	}
)

// BrowserPaths lists the browser executables to try, in order of preference:
// Chrome, Edge, Brave, Chromium; the system folder first, then the user's.
func BrowserPaths(home string) []string {
	apps := [][2]string{
		{"Google Chrome", "Google Chrome"}, {"Microsoft Edge", "Microsoft Edge"},
		{"Brave Browser", "Brave Browser"}, {"Chromium", "Chromium"},
	}
	var out []string
	for _, a := range apps {
		for _, root := range []string{"/Applications", filepath.Join(home, "Applications")} {
			out = append(out, filepath.Join(root, a[0]+".app", "Contents", "MacOS", a[1]))
		}
	}
	return out
}

// FindBrowser returns the first candidate that exists.
func FindBrowser(exists func(string) bool, home string) (string, bool) {
	for _, p := range BrowserPaths(home) {
		if exists(p) {
			return p, true
		}
	}
	return "", false
}

// MakePDF prints htmlPath to pdfPath with a headless Chromium browser. Both
// paths must be absolute. It runs only on the file the caller just wrote, with
// a throwaway profile (removed afterwards) and a 30 s limit.
func MakePDF(htmlPath, pdfPath string) error {
	if !filepath.IsAbs(htmlPath) || !filepath.IsAbs(pdfPath) {
		return fmt.Errorf("pdf: paths must be absolute")
	}
	home, _ := os.UserHomeDir()
	bin, ok := FindBrowser(BrowserExists, home)
	if !ok {
		return ErrNoBrowser
	}
	profile, err := os.MkdirTemp("", "mac-toolkit-evidence-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(profile)

	ctx, cancel := context.WithTimeout(context.Background(), pdfTimeout)
	defer cancel()
	if err := RunBrowser(ctx, bin, "--headless", "--disable-gpu", "--no-pdf-header-footer",
		"--user-data-dir="+profile, "--print-to-pdf="+pdfPath, "file://"+htmlPath); err != nil {
		os.Remove(pdfPath)
		return fmt.Errorf("pdf: %w", err)
	}
	if info, err := os.Stat(pdfPath); err != nil || info.Size() == 0 {
		return fmt.Errorf("pdf: the browser produced no file")
	}
	return nil
}
