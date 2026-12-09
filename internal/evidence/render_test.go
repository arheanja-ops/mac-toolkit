package evidence

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/arheanja-ops/mac-toolkit/internal/monitor"
	"github.com/arheanja-ops/mac-toolkit/internal/reporter"
	"github.com/arheanja-ops/mac-toolkit/internal/watch"
)

var tNow = time.Date(2026, 3, 6, 12, 0, 0, 0, time.Local)

// badHistory is 3 days with memory under pressure and a full swap.
func badHistory() []watch.Record {
	var recs []watch.Record
	for d := 1; d <= 3; d++ {
		for i := 0; i < 400; i++ {
			at := time.Date(2026, 3, 1+d, 9, 0, 0, 0, time.Local).Add(time.Duration(i) * time.Minute)
			recs = append(recs, rec(at, func(s *watch.Sample) {
				s.MemOK, s.MemUsedPct, s.Pressure = true, 88, monitor.PressureWarning
				s.SwapOK, s.SwapUsedPct = true, 92
				s.TopCPUApp, s.TopMemApp = "<script>alert(1)</script> & Co", "ZetaApp"
			}))
		}
	}
	return recs
}

func build(lang string, recs []watch.Record, serial string) Evidence {
	return Build(Inputs{Now: tNow, Days: 7, Lang: lang, Records: recs,
		Host:   reporter.Host{Model: "TestBook1,1", Chip: "Test Chip", RAM: "16 GB", OS: "26.0"},
		Serial: serial, ToolVersion: "v0.0.0"})
}

func TestHTMLHasNoExternalResources(t *testing.T) {
	for _, lang := range []string{"es", "en"} {
		h, err := build(lang, badHistory(), "").HTML()
		if err != nil {
			t.Fatal(err)
		}
		if re := regexp.MustCompile(`(?i)https?://|<script|<link|@import|<img`); re.Match(h) {
			t.Fatalf("%s: external resource or script in the html: %q", lang, re.Find(h))
		}
	}
}

func TestHTMLEscapesAppNames(t *testing.T) {
	h, _ := build("en", badHistory(), "").HTML()
	if strings.Contains(string(h), "<script>alert(1)") || !strings.Contains(string(h), "&lt;script&gt;") {
		t.Fatal("app names must be escaped")
	}
}

func TestHTMLShowsRulesAndFigures(t *testing.T) {
	for _, lang := range []string{"es", "en"} {
		e := build(lang, badHistory(), "")
		if e.Result.Verdict != VerdictMemory {
			t.Fatalf("fixture should give a memory verdict, got %q", e.Result.Verdict)
		}
		h := string(mustHTML(t, e))
		for _, want := range []string{Text(lang, "verdict_memory"), Text(lang, "finding_memory_pressure"), "100", "25", "92", "50", "TestBook1,1"} {
			if !strings.Contains(h, want) {
				t.Errorf("%s: html misses %q", lang, want)
			}
		}
		if strings.Contains(h, "??") {
			t.Errorf("%s: a text key is missing: %s", lang, regexp.MustCompile(`\?\?[a-z_]+\?\?`).FindString(h))
		}
	}
}

func TestHTMLNoDataHasNoVerdictBanner(t *testing.T) {
	for _, lang := range []string{"es", "en"} {
		h := string(mustHTML(t, build(lang, nil, "")))
		if strings.Contains(h, `class="verdict`) || !strings.Contains(h, Text(lang, "no_data_hint")) {
			t.Errorf("%s: no-data report must explain, not conclude", lang)
		}
	}
}

func TestShareDropsIdentifiers(t *testing.T) {
	e := build("en", badHistory(), "SERIAL-XYZ-123").Share()
	js, _ := json.Marshal(e)
	h := mustHTML(t, e)
	for _, out := range []string{string(js), string(h)} {
		for _, secret := range []string{"SERIAL-XYZ-123", "ZetaApp", "alert(1)"} {
			if strings.Contains(out, secret) {
				t.Errorf("share variant leaks %q", secret)
			}
		}
	}
	if e.Variant != VariantShare {
		t.Fatalf("variant = %q", e.Variant)
	}
}

func TestI18nKeysComplete(t *testing.T) {
	for k := range es {
		if _, ok := en[k]; !ok {
			t.Errorf("key %q only in es", k)
		}
	}
	for k := range en {
		if _, ok := es[k]; !ok {
			t.Errorf("key %q only in en", k)
		}
	}
	if Text("fr", "title") != en["title"] || Text("", "title") != en["title"] {
		t.Fatal("unknown languages fall back to English")
	}
}

func mustHTML(t *testing.T, e Evidence) []byte {
	t.Helper()
	h, err := e.HTML()
	if err != nil {
		t.Fatal(err)
	}
	return h
}
