package evidence

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/arheanja-ops/mac-toolkit/internal/reporter"
	"github.com/arheanja-ops/mac-toolkit/internal/watch"
)

// Report variants.
const (
	VariantFull  = "full"
	VariantShare = "share"
	// SchemaVersion changes when the JSON shape does.
	SchemaVersion = 1
)

// Inputs is everything Build needs, so tests never touch the machine.
type Inputs struct {
	Now         time.Time
	Days        int
	Lang        string
	Records     []watch.Record
	Host        reporter.Host
	Serial      string
	ToolVersion string
}

// Evidence is the single model every output (HTML, PDF, JSON) renders.
type Evidence struct {
	SchemaVersion int           `json:"schema_version"`
	Variant       string        `json:"variant"`
	GeneratedAt   time.Time     `json:"generated_at"`
	ToolVersion   string        `json:"toolkit_version"`
	Lang          string        `json:"lang"`
	Host          reporter.Host `json:"host"`
	Serial        string        `json:"serial,omitempty"`
	Measures      Measures      `json:"measures"`
	Result        Result        `json:"result"`
}

// Build measures the last in.Days days up to in.Now and evaluates them.
func Build(in Inputs) Evidence {
	from := in.Now.Add(-time.Duration(in.Days) * 24 * time.Hour)
	m := Measure(in.Records, from, in.Now)
	return Evidence{SchemaVersion: SchemaVersion, Variant: VariantFull, GeneratedAt: in.Now,
		ToolVersion: in.ToolVersion, Lang: in.Lang, Host: in.Host, Serial: in.Serial,
		Measures: m, Result: Evaluate(m)}
}

// Share returns the copy that is safe to hand to someone else: no serial number
// and no app names (they become "App 1", "App 2"…, keeping the counts).
func (e Evidence) Share() Evidence {
	s := e
	s.Variant = VariantShare
	s.Serial = ""
	s.Measures.TopCPU = anonymize(e.Measures.TopCPU)
	s.Measures.TopMem = anonymize(e.Measures.TopMem)
	return s
}

func anonymize(in []watch.NameCount) []watch.NameCount {
	out := make([]watch.NameCount, len(in))
	for i, n := range in {
		out[i] = watch.NameCount{Name: fmt.Sprintf("App %d", i+1), Count: n.Count}
	}
	return out
}

// JSON is the machine-readable form.
func (e Evidence) JSON() ([]byte, error) { return json.MarshalIndent(e, "", "  ") }
