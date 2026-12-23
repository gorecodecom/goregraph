package watch

import (
	"runtime/metrics"
	"sync"
	"time"
)

var (
	// peakSampleInterval is how often the memory in use is sampled while an update runs.
	peakSampleInterval = 500 * time.Millisecond
	// memoryInUse reads the memory the Go runtime currently holds; tests replace it.
	memoryInUse = runtimeMemoryInUse
)

// runtimeMemoryInUse is the memory the Go runtime maps and has not returned to
// the operating system. It is runtime-managed memory, not the process RSS.
func runtimeMemoryInUse() uint64 {
	samples := []metrics.Sample{{Name: "/memory/classes/total:bytes"}, {Name: "/memory/classes/heap/released:bytes"}}
	metrics.Read(samples)
	if samples[0].Value.Kind() != metrics.KindUint64 || samples[1].Value.Kind() != metrics.KindUint64 {
		return 0
	}
	total, released := samples[0].Value.Uint64(), samples[1].Value.Uint64()
	if released > total {
		return 0
	}
	return total - released
}

// trackPeakMemory samples memoryInUse now, every peakSampleInterval, and when
// the returned function is called. That function stops the sampler, waits for
// it to exit and returns the maximum observed.
func trackPeakMemory() func() uint64 {
	var mutex sync.Mutex
	peak := memoryInUse()
	observe := func() {
		value := memoryInUse()
		mutex.Lock()
		peak = max(peak, value)
		mutex.Unlock()
	}
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(peakSampleInterval)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				observe()
			}
		}
	}()
	var once sync.Once
	return func() uint64 {
		once.Do(func() {
			close(stop)
			<-done
			observe()
		})
		mutex.Lock()
		defer mutex.Unlock()
		return peak
	}
}
