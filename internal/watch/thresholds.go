package watch

// Alert thresholds, exported so other reports (e.g. `evidence`) judge the
// machine with the same numbers as the listening mode.
const (
	SwapFullPct     = swapFullPct
	PagingMBps      = pagingMBps
	LoadPerCoreHigh = loadPerCoreHigh
	IdleBusyPct     = idleBusyPct
	DiskLowGB       = diskLowGB
	DiskLowPct      = diskLowPct
)
