// Package egresstest helps tests of the limits on vendor responses.
package egresstest

import (
	"runtime"
	"runtime/metrics"
	"time"
)

// PeakHeap runs f and returns how far the live and not yet collected heap rose
// above where it started. It is meant for bounds of tens of MiB and more.
func PeakHeap(f func()) uint64 {
	sample := []metrics.Sample{{Name: "/memory/classes/heap/objects:bytes"}}
	read := func() uint64 {
		metrics.Read(sample)
		return sample[0].Value.Uint64()
	}
	runtime.GC()
	start := read()
	peak := start
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		for {
			peak = max(peak, read())
			select {
			case <-stop:
				return
			case <-time.After(2 * time.Millisecond):
			}
		}
	}()
	f()
	close(stop)
	<-done
	return peak - start
}
