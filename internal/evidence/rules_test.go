package evidence

import "testing"

// ok returns measures with enough data and every metric at zero.
func ok() Measures { return Measures{Samples: MinSamples, DaysWithData: MinDays} }

func level(r Result, id string) Level {
	for _, f := range r.Findings {
		if f.ID == id {
			return f.Level
		}
	}
	return ""
}

func TestEvaluateThresholds(t *testing.T) {
	cases := []struct {
		id        string
		set       func(*Measures, float64)
		attention float64
		problem   float64
	}{
		{"memory_pressure", func(m *Measures, v float64) { m.PressurePct = v }, 10, 25},
		{"swap_avg", func(m *Measures, v float64) { m.SwapAvgPct = v }, 25, 50},
		{"paging", func(m *Measures, v float64) { m.PagingPct = v }, 1, 5},
		{"cpu_busy", func(m *Measures, v float64) { m.CPUBusyPct = v }, 3, 10},
		{"thermal", func(m *Measures, v float64) { m.ThermalPct = v }, 1, 5},
	}
	for _, c := range cases {
		for _, tc := range []struct {
			v    float64
			want Level
		}{{c.attention - 0.01, LevelOK}, {c.attention, LevelAttention}, {c.problem - 0.01, LevelAttention}, {c.problem, LevelProblem}} {
			m := ok()
			c.set(&m, tc.v)
			if got := level(Evaluate(m), c.id); got != tc.want {
				t.Errorf("%s at %v: got %q, want %q", c.id, tc.v, got, tc.want)
			}
		}
	}
	m := ok()
	if got := level(Evaluate(m), "disk_low"); got != LevelOK {
		t.Errorf("disk_low at 0: %q", got)
	}
	m.DiskLowPct = 0.5
	if got := level(Evaluate(m), "disk_low"); got != LevelAttention {
		t.Errorf("disk_low any sample must be attention: %q", got)
	}
	m.DiskLowPct = 10
	if got := level(Evaluate(m), "disk_low"); got != LevelProblem {
		t.Errorf("disk_low at 10: %q", got)
	}
}

func TestEvaluateVerdictPriority(t *testing.T) {
	mem2 := func(m *Measures) { m.PressurePct, m.SwapAvgPct = 97, 92 }
	cases := []struct {
		name string
		set  func(*Measures)
		want Verdict
	}{
		{"two memory problems", mem2, VerdictMemory},
		{"ticket-like with cpu attention", func(m *Measures) { mem2(m); m.PagingPct, m.CPUBusyPct = 12, 6 }, VerdictMemory},
		{"memory wins over cpu", func(m *Measures) { mem2(m); m.CPUBusyPct = 50 }, VerdictMemory},
		{"cpu problem", func(m *Measures) { m.CPUBusyPct = 20 }, VerdictCPU},
		{"disk problem", func(m *Measures) { m.DiskLowPct = 30 }, VerdictDisk},
		{"thermal problem", func(m *Measures) { m.ThermalPct = 9 }, VerdictThermal},
		{"cpu wins over disk", func(m *Measures) { m.CPUBusyPct, m.DiskLowPct = 20, 30 }, VerdictCPU},
		{"only attention", func(m *Measures) { m.CPUBusyPct = 4 }, VerdictAttention},
		{"lone memory problem is attention", func(m *Measures) { m.PressurePct = 97 }, VerdictAttention},
		{"all green", func(m *Measures) {}, VerdictOK},
	}
	for _, c := range cases {
		m := ok()
		c.set(&m)
		if got := Evaluate(m).Verdict; got != c.want {
			t.Errorf("%s: verdict %q, want %q", c.name, got, c.want)
		}
	}
}

func TestEvaluateNoData(t *testing.T) {
	for name, m := range map[string]Measures{
		"one day":     {Samples: 5000, DaysWithData: 1, PressurePct: 99},
		"few samples": {Samples: MinSamples - 1, DaysWithData: 3, PressurePct: 99},
		"empty":       {},
	} {
		r := Evaluate(m)
		if r.Verdict != VerdictNoData || len(r.Findings) != 0 {
			t.Errorf("%s: %+v", name, r)
		}
	}
}
