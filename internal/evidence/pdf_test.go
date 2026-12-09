package evidence

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeBrowser installs a browser that exists and a runner; it restores both.
func fakeBrowser(t *testing.T, run func(ctx context.Context, bin string, args ...string) error) {
	t.Helper()
	oldExists, oldRun := browserExists, RunBrowser
	browserExists = func(p string) bool { return strings.Contains(p, "Google Chrome") }
	RunBrowser = run
	t.Cleanup(func() { browserExists, RunBrowser = oldExists, oldRun })
}

func paths(t *testing.T) (html, pdf string) {
	d := t.TempDir()
	html = filepath.Join(d, "evidence.html")
	if err := os.WriteFile(html, []byte("<html></html>"), 0o600); err != nil {
		t.Fatal(err)
	}
	return html, filepath.Join(d, "evidence.pdf")
}

func arg(args []string, prefix string) string {
	for _, a := range args {
		if strings.HasPrefix(a, prefix) {
			return strings.TrimPrefix(a, prefix)
		}
	}
	return ""
}

func TestMakePDFArgsAndCleanup(t *testing.T) {
	html, pdf := paths(t)
	var profile string
	fakeBrowser(t, func(ctx context.Context, bin string, args ...string) error {
		profile = arg(args, "--user-data-dir=")
		if _, err := os.Stat(profile); err != nil {
			t.Errorf("profile dir must exist while the browser runs: %v", err)
		}
		for _, want := range []string{"--headless", "--disable-gpu", "--no-pdf-header-footer"} {
			found := false
			for _, a := range args {
				found = found || a == want
			}
			if !found {
				t.Errorf("missing flag %s in %v", want, args)
			}
		}
		if arg(args, "--print-to-pdf=") != pdf || args[len(args)-1] != "file://"+html {
			t.Errorf("wrong output or input: %v", args)
		}
		return os.WriteFile(pdf, []byte("%PDF-1.4"), 0o600)
	})
	if err := MakePDF(html, pdf); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(profile); !os.IsNotExist(err) {
		t.Fatalf("temporary profile must be removed: %v", err)
	}
}

func TestMakePDFNoBrowser(t *testing.T) {
	html, pdf := paths(t)
	old := browserExists
	browserExists = func(string) bool { return false }
	t.Cleanup(func() { browserExists = old })
	if err := MakePDF(html, pdf); !errors.Is(err, ErrNoBrowser) {
		t.Fatalf("want ErrNoBrowser, got %v", err)
	}
}

func TestMakePDFBrowserErrorLeavesNoPDF(t *testing.T) {
	html, pdf := paths(t)
	var profile string
	fakeBrowser(t, func(ctx context.Context, bin string, args ...string) error {
		profile = arg(args, "--user-data-dir=")
		return errors.New("boom")
	})
	if err := MakePDF(html, pdf); err == nil {
		t.Fatal("a failing browser must be an error")
	}
	if _, err := os.Stat(pdf); err == nil {
		t.Fatal("no PDF expected")
	}
	if _, err := os.Stat(profile); !os.IsNotExist(err) {
		t.Fatal("profile must be removed on failure too")
	}
}

func TestMakePDFEmptyOutputIsAnError(t *testing.T) {
	html, pdf := paths(t)
	fakeBrowser(t, func(ctx context.Context, bin string, args ...string) error { return nil })
	if err := MakePDF(html, pdf); err == nil {
		t.Fatal("a browser that writes nothing must be an error")
	}
}

func TestMakePDFTimeout(t *testing.T) {
	html, pdf := paths(t)
	old := pdfTimeout
	pdfTimeout = 50 * time.Millisecond
	t.Cleanup(func() { pdfTimeout = old })
	fakeBrowser(t, func(ctx context.Context, bin string, args ...string) error {
		<-ctx.Done()
		return ctx.Err()
	})
	start := time.Now()
	if err := MakePDF(html, pdf); err == nil || time.Since(start) > 3*time.Second {
		t.Fatalf("a hanging browser must time out quickly: err=%v after %v", err, time.Since(start))
	}
}

func TestMakePDFRejectsRelativePaths(t *testing.T) {
	fakeBrowser(t, func(ctx context.Context, bin string, args ...string) error { return nil })
	if err := MakePDF("evidence.html", "/tmp/x.pdf"); err == nil {
		t.Fatal("relative html path must be rejected")
	}
	if err := MakePDF("/tmp/x.html", "x.pdf"); err == nil {
		t.Fatal("relative pdf path must be rejected")
	}
}

func TestFindBrowserOrder(t *testing.T) {
	got, ok := FindBrowser(func(p string) bool { return strings.Contains(p, "Edge") || strings.Contains(p, "Brave") }, "/Users/someone")
	if !ok || !strings.Contains(got, "Edge") {
		t.Fatalf("Chrome > Edge > Brave > Chromium order, got %q", got)
	}
	if _, ok := FindBrowser(func(string) bool { return false }, "/Users/someone"); ok {
		t.Fatal("no browser must report false")
	}
	for _, p := range BrowserPaths("/Users/someone") {
		if !filepath.IsAbs(p) {
			t.Errorf("candidate %q is not absolute", p)
		}
	}
}
