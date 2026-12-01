package chat

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"sort"
	"sync"
	"time"

	"github.com/arheanja-ops/mac-toolkit/internal/ai"
	"github.com/arheanja-ops/mac-toolkit/internal/analyzer"
	"github.com/arheanja-ops/mac-toolkit/internal/cleaner"
	"github.com/arheanja-ops/mac-toolkit/internal/core"
	"github.com/arheanja-ops/mac-toolkit/internal/monitor"
	"github.com/arheanja-ops/mac-toolkit/internal/reporter"
	"github.com/arheanja-ops/mac-toolkit/internal/watch"
)

// Deps is everything the tools read or change. Tests replace every field, so
// no test scans, cleans, opens or notifies anything on the machine.
type Deps struct {
	Analyze                                          func() []core.AnalysisResult
	Memory, CPU, Processes, Battery, System, Network func() (map[string]any, error)
	Metrics                                          func() ai.Metrics
	Disk                                             func() core.DiskSnapshot
	Engine                                           *watch.Engine // nil in `mac-toolkit chat`
	History                                          watch.Store
	Now                                              func() time.Time
	Home                                             string
	// Cleaner deletes the approved safe items (blacklist enforced inside).
	Cleaner func() Cleaner
	// AuditDir overrides the audit folder of a chat cleanup (tests); empty =
	// a new cleanup_<date> folder under the reports folder.
	AuditDir string
	// SaveReport, Open and Export are the report actions.
	SaveReport func([]core.AnalysisResult) (reporter.Saved, error)
	Open       func(runDir string, share bool) (string, error)
	Export     func(runDir, dest string, share bool) (string, []string, error)
}

// Cleaner is the part of cleaner.GenericCleaner the chat uses.
type Cleaner interface {
	Clean([]core.CleanableItem) []core.DeleteResult
}

// DefaultDeps wires the tools to the real machine. engine is the TUI's watch
// engine, or nil.
func DefaultDeps(engine *watch.Engine) Deps {
	home, _ := os.UserHomeDir()
	snap := func(m interface {
		Snapshot() (map[string]any, error)
	}) func() (map[string]any, error) {
		return m.Snapshot
	}
	return Deps{
		Analyze: func() []core.AnalysisResult {
			var tasks []core.RunnerTask
			for _, a := range analyzer.All() {
				tasks = append(tasks, core.RunnerTask{Domain: a.Domain(), AnalyzeFn: a.Analyze})
			}
			return core.RunAnalyzers(tasks, core.AnalyzerTimeoutSeconds)
		},
		Memory:    snap(&monitor.MemoryMonitor{}),
		CPU:       snap(&monitor.CPUMonitor{}),
		Processes: snap(&monitor.ProcessMonitor{}),
		Battery:   snap(&monitor.BatteryMonitor{}),
		System:    snap(&monitor.SystemMonitor{}),
		Network:   snap(&monitor.NetworkMonitor{}),
		Metrics:   ai.CollectMetrics,
		Disk:      core.ReadDiskSnapshot,
		Engine:    engine,
		History:   watch.Store{Dir: core.HistoryDir()},
		Now:       time.Now,
		Home:      home,
		Cleaner:   func() Cleaner { return cleaner.NewGenericCleaner(false, true) },
		SaveReport: func(results []core.AnalysisResult) (reporter.Saved, error) {
			return reporter.SaveReport(localReport(results, home))
		},
		Open:   reporter.OpenReport,
		Export: reporter.ExportReport,
	}
}

// localReport is reporter.Collect with the heuristic diagnosis: a report saved
// from the chat never calls Groq, whatever engine the chat uses.
func localReport(results []core.AnalysisResult, home string) reporter.Report {
	m := ai.CollectMetrics()
	disk := core.ReadDiskSnapshot()
	diag := ai.Diagnose(ai.SnapshotFromMetrics(results, m, disk), ai.Options{NoAI: true})
	return reporter.Build(reporter.Inputs{
		Now: time.Now(), Home: home, Results: results, Metrics: m, Disk: disk,
		Diagnosis: diag, Engine: ai.EngineLabel(diag.Engine),
	})
}

// Tool is one function offered to the model. A read tool has Run; an action
// has Plan and never runs without the human "si" (see Session).
type Tool struct {
	Def     ToolDef
	Action  bool
	TUIOnly bool
	Run     func(ctx context.Context, args json.RawMessage) (string, error)
	Plan    func(ctx context.Context, args json.RawMessage) (*Plan, error)
}

// Toolbox is the set of tools of one chat session, with its analysis cache.
type Toolbox struct {
	Remote bool
	deps   Deps
	tui    bool
	tools  map[string]Tool

	mu         sync.Mutex
	analysis   []core.AnalysisResult
	analysisAt time.Time
}

// NewToolbox registers the read tools and the actions. remote means the
// engine is Groq: results are aggregates and redacted. tui enables the
// watch actions, which only exist inside the TUI.
func NewToolbox(d Deps, remote, tui bool) *Toolbox {
	t := &Toolbox{Remote: remote, deps: d, tui: tui, tools: map[string]Tool{}}
	t.registerRead()
	t.registerActions()
	return t
}

func (t *Toolbox) add(tool Tool) {
	if tool.TUIOnly && !t.tui {
		return
	}
	t.tools[tool.Def.Name] = tool
}

// Defs lists the tools offered to the model, sorted by name.
func (t *Toolbox) Defs() []ToolDef {
	defs := make([]ToolDef, 0, len(t.tools))
	for _, tool := range t.tools {
		defs = append(defs, tool.Def)
	}
	sort.Slice(defs, func(i, j int) bool { return defs[i].Name < defs[j].Name })
	return defs
}

// Lookup finds a tool by name.
func (t *Toolbox) Lookup(name string) (Tool, bool) {
	tool, ok := t.tools[name]
	return tool, ok
}

// Analysis returns the session's disk analysis, running it the first time or
// when refresh is asked.
func (t *Toolbox) Analysis(refresh bool) ([]core.AnalysisResult, time.Time) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if refresh || t.analysisAt.IsZero() {
		t.analysis = t.deps.Analyze()
		t.analysisAt = t.deps.Now()
	}
	return t.analysis, t.analysisAt
}

// forgetAnalysis drops the cache after a cleanup, so the next analyze is fresh.
func (t *Toolbox) forgetAnalysis() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.analysis, t.analysisAt = nil, time.Time{}
}

// cachedAnalysis returns the analysis only if one already ran.
func (t *Toolbox) cachedAnalysis() ([]core.AnalysisResult, time.Time, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.analysis, t.analysisAt, !t.analysisAt.IsZero()
}

// schema builds a JSON-schema object with the given properties.
func schema(props map[string]any) map[string]any {
	if props == nil {
		props = map[string]any{}
	}
	return map[string]any{"type": "object", "properties": props}
}

var (
	boolProp   = func(desc string) map[string]any { return map[string]any{"type": "boolean", "description": desc} }
	stringProp = func(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }
)

// decodeArgs reads the model's arguments; empty means none.
func decodeArgs(raw json.RawMessage, v any) error {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	return json.Unmarshal(raw, v)
}

// toJSON marshals a tool result with floats rounded to 2 decimals (fewer
// tokens, same meaning); remote results pass through RedactResult.
func (t *Toolbox) toJSON(v any) (string, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	var plain any
	if json.Unmarshal(b, &plain) == nil {
		if r, err := json.Marshal(roundFloats(plain)); err == nil {
			b = r
		}
	}
	if t.Remote {
		return RedactResult(string(b)), nil
	}
	return string(b), nil
}

// roundFloats rounds every number of a decoded JSON value to 2 decimals.
func roundFloats(v any) any {
	switch x := v.(type) {
	case map[string]any:
		for k, e := range x {
			x[k] = roundFloats(e)
		}
	case []any:
		for i, e := range x {
			x[i] = roundFloats(e)
		}
	case float64:
		return math.Round(x*100) / 100
	}
	return v
}
