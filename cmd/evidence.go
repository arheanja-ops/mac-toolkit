package cmd

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/arheanja-ops/mac-toolkit/internal/ai"
	"github.com/arheanja-ops/mac-toolkit/internal/core"
	"github.com/arheanja-ops/mac-toolkit/internal/evidence"
	"github.com/arheanja-ops/mac-toolkit/internal/reporter"
	"github.com/arheanja-ops/mac-toolkit/internal/watch"

	"github.com/spf13/cobra"
)

// maxEvidenceDays is the listening history retention (7 days).
const maxEvidenceDays = 7

type evidenceOpts struct {
	Days          int
	Lang          string
	Share         bool
	IncludeSerial bool
	Out           string
	NoPDF         bool
	Open          bool
}

// collectHost reads the machine description; a var so tests stay off the system.
var collectHost = func() reporter.Host { return reporter.HostFromMetrics(ai.CollectMetrics()) }

var evidenceFlags evidenceOpts

var evidenceCmd = &cobra.Command{
	Use:   "evidence",
	Short: "Build a PDF report of the equipment state from the listening history",
	Long: "Reads the listening history (up to 7 days) and writes an evidence report with a verdict " +
		"whose rules and thresholds are shown in the report itself. Output: evidence.html, " +
		"evidence.json and, when Chrome, Edge, Brave or Chromium is installed, evidence.pdf. " +
		"With too little data it says so instead of concluding. The serial number is only " +
		"included with --include-serial; --share removes it and the app names.",
	RunE: func(cmd *cobra.Command, args []string) error {
		o := evidenceFlags
		if !cmd.Flags().Changed("lang") {
			o.Lang = langFromEnv(os.Getenv("LANG"))
		}
		return runEvidence(o, cmd.OutOrStdout())
	},
}

func init() {
	f := evidenceCmd.Flags()
	f.IntVar(&evidenceFlags.Days, "days", maxEvidenceDays, "days of history to cover (1-7)")
	f.StringVar(&evidenceFlags.Lang, "lang", "", "report language: es or en (default from $LANG)")
	f.BoolVar(&evidenceFlags.Share, "share", false, "shareable variant: no serial number or app names")
	f.BoolVar(&evidenceFlags.IncludeSerial, "include-serial", false, "include the machine serial number")
	f.StringVar(&evidenceFlags.Out, "out", "", "also copy the report into a new folder inside this one (absolute path or ~/…)")
	f.BoolVar(&evidenceFlags.NoPDF, "no-pdf", false, "do not make the PDF (HTML and JSON only)")
	f.BoolVar(&evidenceFlags.Open, "open", false, "open the PDF (or the HTML) when done")
	rootCmd.AddCommand(evidenceCmd)
}

// langFromEnv maps $LANG to a report language: es_* → es, anything else → en.
func langFromEnv(lang string) string {
	if strings.HasPrefix(strings.ToLower(lang), "es") {
		return "es"
	}
	return "en"
}

func runEvidence(o evidenceOpts, out io.Writer) error {
	if o.Days < 1 || o.Days > maxEvidenceDays {
		return fmt.Errorf("--days must be between 1 and %d (the listening history keeps %d days)", maxEvidenceDays, maxEvidenceDays)
	}
	if o.Lang != "" && o.Lang != "es" && o.Lang != "en" {
		return fmt.Errorf("--lang must be es or en")
	}
	if o.Share && o.IncludeSerial {
		return fmt.Errorf("--share and --include-serial cannot be used together: the shareable variant never carries the serial number")
	}
	if o.Lang == "" {
		o.Lang = "en"
	}
	dest := ""
	if o.Out != "" {
		home, _ := os.UserHomeDir()
		var err error
		if dest, err = reporter.ValidateDest(reporter.ExpandHome(o.Out, home)); err != nil {
			return err
		}
	}

	now := time.Now()
	recs, err := watch.Store{Dir: core.HistoryDir()}.Read(now.Add(-time.Duration(o.Days)*24*time.Hour), now)
	if err != nil {
		return err
	}
	serial := ""
	if o.IncludeSerial {
		if serial, err = evidence.ReadSerial(); err != nil {
			fmt.Fprintf(out, "! serial number not available: %v\n", err)
		}
	}
	e := evidence.Build(evidence.Inputs{Now: now, Days: o.Days, Lang: o.Lang, Records: recs,
		Host: collectHost(), Serial: serial, ToolVersion: reporter.ToolVersion})
	if o.Share {
		e = e.Share()
	}

	saved, err := evidence.Save(e, !o.NoPDF)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "%s\n", evidence.Text(o.Lang, "verdict_"+string(e.Result.Verdict)))
	for _, f := range saved.Files {
		fmt.Fprintf(out, "  %s\n", f)
	}
	if !o.NoPDF && !saved.PDF {
		if saved.PDFErr == evidence.ErrNoBrowser {
			fmt.Fprintln(out, "! No PDF: install Chrome, Edge, Brave or Chromium, or open evidence.html and print it to PDF.")
		} else {
			fmt.Fprintf(out, "! No PDF (%v): evidence.html is complete; open it and print it to PDF.\n", saved.PDFErr)
		}
	}
	if dest != "" {
		folder, _, err := evidence.Export(saved, dest)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "Copy: %s\n", folder)
	}
	if o.Open {
		target := filepath.Join(saved.Dir, evidence.FileHTML)
		if saved.PDF {
			target = filepath.Join(saved.Dir, evidence.FilePDF)
		}
		if err := reporter.OpenFile(target); err != nil {
			return err
		}
	}
	return nil
}
