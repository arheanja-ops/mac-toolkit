package evidence

import (
	"testing"
	"time"

	"github.com/arheanja-ops/mac-toolkit/internal/monitor"
	"github.com/arheanja-ops/mac-toolkit/internal/watch"
)

var t0 = time.Date(2026, 3, 2, 0, 0, 0, 0, time.Local)

func rec(at time.Time, mut func(*watch.Sample)) watch.Record {
	s := watch.Sample{Time: at}
	if mut != nil {
		mut(&s)
	}
	return watch.Record{Type: watch.RecordSample, Sample: &s}
}

func TestMeasurePressureShare(t *testing.T) {
	var recs []watch.Record
	for i := 0; i < 10; i++ {
		i := i
		recs = append(recs, rec(t0.Add(time.Duration(i)*time.Minute), func(s *watch.Sample) {
			s.MemOK = true
			switch {
			case i < 4:
				s.Pressure = monitor.PressureWarning
			case i == 4:
				s.Pressure = monitor.PressureCritical
			default:
				s.Pressure = monitor.PressureNormal
			}
		}))
	}
	m := Measure(recs, t0, t0.Add(24*time.Hour))
	if m.PressurePct != 50 {
		t.Fatalf("PressurePct = %v, want 50", m.PressurePct)
	}
}

func TestMeasureIgnoresNotOK(t *testing.T) {
	var recs []watch.Record
	for i := 0; i < 10; i++ { // swap not readable: must not count as 0 %
		recs = append(recs, rec(t0.Add(time.Duration(i)*time.Minute), nil))
	}
	for i := 10; i < 12; i++ {
		recs = append(recs, rec(t0.Add(time.Duration(i)*time.Minute), func(s *watch.Sample) { s.SwapOK, s.SwapUsedPct = true, 80 }))
	}
	if got := Measure(recs, t0, t0.Add(24*time.Hour)).SwapAvgPct; got != 80 {
		t.Fatalf("SwapAvgPct = %v, want 80", got)
	}
}

func TestMeasureCoverageHasGaps(t *testing.T) {
	recs := []watch.Record{
		rec(t0.Add(time.Hour), nil),
		rec(t0.Add(48*time.Hour+time.Hour), nil),
	}
	m := Measure(recs, t0, t0.Add(72*time.Hour))
	if len(m.Days) != 3 || m.Days[1].Samples != 0 || m.DaysWithData != 2 {
		t.Fatalf("coverage wrong: %+v withData=%d", m.Days, m.DaysWithData)
	}
	if m.Days[0].Day != "2026-03-02" {
		t.Fatalf("day label = %q", m.Days[0].Day)
	}
}

func TestMeasurePagingAndCPU(t *testing.T) {
	recs := []watch.Record{
		rec(t0, func(s *watch.Sample) { s.RateOK, s.SwapOutMBps = true, watch.PagingMBps+1 }),
		rec(t0.Add(time.Minute), func(s *watch.Sample) { s.RateOK, s.SwapOutMBps = true, 1 }),
		rec(t0.Add(2*time.Minute), func(s *watch.Sample) {
			s.LoadOK, s.Cores, s.Load5 = true, 8, 8*(watch.LoadPerCoreHigh+1)
			s.CPUOK, s.IdlePct = true, watch.IdleBusyPct-1
		}),
		rec(t0.Add(3*time.Minute), func(s *watch.Sample) {
			s.LoadOK, s.Cores, s.Load5 = true, 8, 1
			s.CPUOK, s.IdlePct = true, 90
		}),
	}
	m := Measure(recs, t0, t0.Add(24*time.Hour))
	if m.PagingPct != 50 || m.CPUBusyPct != 50 {
		t.Fatalf("paging=%v cpu=%v, want 50 and 50", m.PagingPct, m.CPUBusyPct)
	}
}

func TestMeasureBuckets30m(t *testing.T) {
	at := func(h, m int) time.Time { return time.Date(2026, 3, 2, h, m, 0, 0, time.Local) }
	mem := func(v float64) func(*watch.Sample) { return func(s *watch.Sample) { s.MemOK, s.MemUsedPct = true, v } }
	recs := []watch.Record{rec(at(10, 5), mem(60)), rec(at(10, 20), mem(80)), rec(at(10, 35), mem(90))}
	m := Measure(recs, at(0, 0), at(23, 59))
	if len(m.Buckets) != 2 || m.Buckets[0].MemPct != 70 || m.Buckets[1].MemPct != 90 {
		t.Fatalf("buckets = %+v", m.Buckets)
	}
}

func TestMeasureEmpty(t *testing.T) {
	m := Measure(nil, t0, t0.Add(48*time.Hour))
	if m.Samples != 0 || len(m.Days) != 2 || m.DaysWithData != 0 {
		t.Fatalf("empty history: %+v", m)
	}
}
