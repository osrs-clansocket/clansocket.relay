package readers

import (
	"os"
	"runtime"
	"time"

	"relay/core/types"
)

const procFDs = "/proc/self/fd"

func Process() types.Process {
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	p := types.Process{
		MemoryBytes: mem.Sys,
		HeapBytes:   mem.HeapAlloc,
		Goroutines:  runtime.NumGoroutine(),
		GCCycles:    mem.NumGC,
	}
	if mem.NumGC > 0 {
		p.GCPauseMs = float64(mem.PauseNs[(mem.NumGC+255)%256]) / float64(time.Millisecond)
	}
	if fds, err := os.ReadDir(procFDs); err == nil {
		p.OpenFiles = len(fds)
	}
	return p
}
