package evidence

// Level is how a finding compares with its thresholds.
type Level string

const (
	LevelOK        Level = "ok"
	LevelAttention Level = "attention"
	LevelProblem   Level = "problem"
)

// Verdict is the overall reading of the findings.
type Verdict string

const (
	VerdictMemory    Verdict = "memory"
	VerdictCPU       Verdict = "cpu"
	VerdictDisk      Verdict = "disk"
	VerdictThermal   Verdict = "thermal"
	VerdictAttention Verdict = "attention"
	VerdictOK        Verdict = "ok"
	VerdictNoData    Verdict = "no_data"
)

// Minimum data needed to conclude anything: two different days and about two
// hours of samples (480 at the 15 s interval).
const (
	MinDays    = 2
	MinSamples = 480
)

// Finding is one rule with its measured value and thresholds, all shown in the
// report so a reader can reproduce the verdict. Values are percentages (of the
// samples, or the mean for swap).
type Finding struct {
	ID        string  `json:"id"`
	Level     Level   `json:"level"`
	Value     float64 `json:"value"`
	Attention float64 `json:"attention"`
	Problem   float64 `json:"problem"`
	Unit      string  `json:"unit"`
}

// Result is the evaluation of a Measures.
type Result struct {
	Verdict  Verdict   `json:"verdict"`
	Findings []Finding `json:"findings"`
}

// rule thresholds follow the table of docs/specs/2026-12-09-evidence.md. The
// alert thresholds they build on (swap, paging, load, disk) live in `watch`.
type rule struct {
	id        string
	attention float64
	problem   float64
	// anyAttention makes attention start at the first sample (> 0) instead of
	// at the attention value.
	anyAttention bool
	value        func(Measures) float64
}

var rules = []rule{
	{id: "memory_pressure", attention: 10, problem: 25, value: func(m Measures) float64 { return m.PressurePct }},
	{id: "swap_avg", attention: 25, problem: 50, value: func(m Measures) float64 { return m.SwapAvgPct }},
	{id: "paging", attention: 1, problem: 5, value: func(m Measures) float64 { return m.PagingPct }},
	{id: "cpu_busy", attention: 3, problem: 10, value: func(m Measures) float64 { return m.CPUBusyPct }},
	{id: "disk_low", attention: 0, problem: 10, anyAttention: true, value: func(m Measures) float64 { return m.DiskLowPct }},
	{id: "thermal", attention: 1, problem: 5, value: func(m Measures) float64 { return m.ThermalPct }},
}

func (r rule) level(v float64) Level {
	switch {
	case v >= r.problem:
		return LevelProblem
	case r.anyAttention && v > 0, !r.anyAttention && v >= r.attention:
		return LevelAttention
	}
	return LevelOK
}

// Evaluate applies the rules. With too little data it does not conclude.
func Evaluate(m Measures) Result {
	if m.DaysWithData < MinDays || m.Samples < MinSamples {
		return Result{Verdict: VerdictNoData}
	}
	res := Result{}
	level := map[string]Level{}
	for _, r := range rules {
		v := r.value(m)
		l := r.level(v)
		level[r.id] = l
		res.Findings = append(res.Findings, Finding{ID: r.id, Level: l, Value: v,
			Attention: r.attention, Problem: r.problem, Unit: "%"})
	}
	memProblems := 0
	for _, id := range []string{"memory_pressure", "swap_avg", "paging"} {
		if level[id] == LevelProblem {
			memProblems++
		}
	}
	anyAttention := false
	for _, l := range level {
		if l == LevelAttention || l == LevelProblem {
			anyAttention = true
		}
	}
	switch {
	case memProblems >= 2:
		res.Verdict = VerdictMemory
	case level["cpu_busy"] == LevelProblem:
		res.Verdict = VerdictCPU
	case level["disk_low"] == LevelProblem:
		res.Verdict = VerdictDisk
	case level["thermal"] == LevelProblem:
		res.Verdict = VerdictThermal
	case anyAttention:
		res.Verdict = VerdictAttention
	default:
		res.Verdict = VerdictOK
	}
	return res
}
