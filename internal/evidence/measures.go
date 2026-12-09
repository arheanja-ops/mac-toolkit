// Package evidence builds the equipment-evidence report: measures from the
// listening history, a verdict whose rules are visible, and an A4 HTML/PDF.
package evidence

import (
	"sort"
	"time"

	"github.com/arheanja-ops/mac-toolkit/internal/monitor"
	"github.com/arheanja-ops/mac-toolkit/internal/watch"
)

// DayCover is how many samples one local day has (0 = a gap in the history).
type DayCover struct {
	Day     string `json:"day"` // local 2006-01-02
	Samples int    `json:"samples"`
}

// Bucket is the mean of the OK samples of one 30-minute slot (local time).
type Bucket struct {
	T           time.Time `json:"t"`
	MemPct      float64   `json:"mem_pct"`
	SwapPct     float64   `json:"swap_pct"`
	LoadPerCore float64   `json:"load_per_core"`
}

// Measures is what the history says about a range. Every percentage is over
// the samples where that metric could be read, so an unreadable metric never
// counts as zero.
type Measures struct {
	From         time.Time         `json:"from"`
	To           time.Time         `json:"to"`
	Samples      int               `json:"samples"`
	Hours        float64           `json:"hours"`
	DaysWithData int               `json:"days_with_data"`
	Days         []DayCover        `json:"days"`
	PressurePct  float64           `json:"pressure_pct"`
	SwapAvgPct   float64           `json:"swap_avg_pct"`
	PagingPct    float64           `json:"paging_pct"`
	CPUBusyPct   float64           `json:"cpu_busy_pct"`
	DiskLowPct   float64           `json:"disk_low_pct"`
	ThermalPct   float64           `json:"thermal_pct"`
	TopCPU       []watch.NameCount `json:"top_cpu_apps,omitempty"`
	TopMem       []watch.NameCount `json:"top_mem_apps,omitempty"`
	Buckets      []Bucket          `json:"buckets,omitempty"`
}

// ratio counts hits over a denominator, as a percentage.
type ratio struct{ hit, n int }

func (r *ratio) add(hit bool) {
	r.n++
	if hit {
		r.hit++
	}
}

func (r ratio) pct() float64 {
	if r.n == 0 {
		return 0
	}
	return 100 * float64(r.hit) / float64(r.n)
}

type acc struct {
	sum float64
	n   int
}

func (a *acc) add(v float64) { a.sum += v; a.n++ }
func (a acc) mean() float64 {
	if a.n == 0 {
		return 0
	}
	return a.sum / float64(a.n)
}

type bucketAcc struct{ mem, swap, load acc }

const bucketSize = 30 * time.Minute

// Measure folds the records of [from, to).
func Measure(recs []watch.Record, from, to time.Time) Measures {
	m := Measures{From: from, To: to}
	perDay := map[string]int{}
	var pressure, paging, cpu, disk, thermal ratio
	var swap acc
	buckets := map[time.Time]*bucketAcc{}
	for _, r := range recs {
		s := r.Sample
		if s == nil || s.Time.Before(from) || !s.Time.Before(to) {
			continue
		}
		m.Samples++
		perDay[s.Time.Local().Format("2006-01-02")]++
		b := buckets[s.Time.Local().Truncate(bucketSize)]
		if b == nil {
			b = &bucketAcc{}
			buckets[s.Time.Local().Truncate(bucketSize)] = b
		}
		if s.MemOK {
			pressure.add(s.Pressure == monitor.PressureWarning || s.Pressure == monitor.PressureCritical)
			b.mem.add(s.MemUsedPct)
		}
		if s.SwapOK {
			swap.add(s.SwapUsedPct)
			b.swap.add(s.SwapUsedPct)
		}
		if s.RateOK {
			paging.add(s.SwapOutMBps > watch.PagingMBps)
		}
		if s.LoadOK && s.Cores > 0 {
			b.load.add(s.LoadPerCore())
			if s.CPUOK {
				cpu.add(s.LoadPerCore() > watch.LoadPerCoreHigh && s.IdlePct < watch.IdleBusyPct)
			}
		}
		if s.DiskOK {
			disk.add(s.DiskFreeGB < watch.DiskLowGB || s.DiskFreePct < watch.DiskLowPct)
		}
		if s.Thermal != "" {
			thermal.add(monitor.IsThermalAlert(s.Thermal))
		}
	}
	m.Hours = float64(m.Samples) * watch.DefaultInterval.Hours()
	m.PressurePct, m.SwapAvgPct, m.PagingPct = pressure.pct(), swap.mean(), paging.pct()
	m.CPUBusyPct, m.DiskLowPct, m.ThermalPct = cpu.pct(), disk.pct(), thermal.pct()

	day := time.Date(from.Year(), from.Month(), from.Day(), 0, 0, 0, 0, time.Local)
	for ; day.Before(to); day = day.AddDate(0, 0, 1) {
		key := day.Format("2006-01-02")
		m.Days = append(m.Days, DayCover{Day: key, Samples: perDay[key]})
		if perDay[key] > 0 {
			m.DaysWithData++
		}
	}
	sum := watch.Summarize(recs, from, to)
	m.TopCPU, m.TopMem = sum.TopCPU, sum.TopMem
	for t, b := range buckets {
		m.Buckets = append(m.Buckets, Bucket{T: t, MemPct: b.mem.mean(), SwapPct: b.swap.mean(), LoadPerCore: b.load.mean()})
	}
	sort.Slice(m.Buckets, func(i, j int) bool { return m.Buckets[i].T.Before(m.Buckets[j].T) })
	return m
}
