package watch

import (
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"
)

// MemoryLimitEnv names the environment variable that bounds the memory a
// foreground watcher may use while updating.
const MemoryLimitEnv = "GOREGRAPH_WATCH_MEMORY_LIMIT_MB"

const defaultMemoryLimitMB = 4096

var (
	// shutdownGrace bounds how long a cancelled update may keep running before
	// the watcher gives up on it and exits.
	shutdownGrace = 10 * time.Second
	// resourceRetryInterval delays the retry of an update that exceeded the
	// memory limit; only a changed fingerprint triggers an earlier update.
	resourceRetryInterval = 15 * time.Minute
	memorySampleInterval  = 250 * time.Millisecond
)

var (
	// ErrResourceLimit marks an update that was cancelled by the memory guard.
	ErrResourceLimit = errors.New("watcher memory limit exceeded")
	// ErrShutdownTimeout marks an update that did not stop after cancellation.
	ErrShutdownTimeout = errors.New("watcher update did not stop within the shutdown grace period")
)

// MemoryLimitFromEnv returns the watcher memory limit in MiB. Unset selects
// the default, 0 disables the guard, anything else must be a positive integer.
func MemoryLimitFromEnv() (uint64, error) {
	value := strings.TrimSpace(os.Getenv(MemoryLimitEnv))
	if value == "" {
		return defaultMemoryLimitMB, nil
	}
	limit, err := strconv.ParseUint(value, 10, 32)
	if err != nil {
		return 0, fmt.Errorf("%s must be a non-negative integer number of MiB (0 disables the limit), got %q", MemoryLimitEnv, value)
	}
	return limit, nil
}

// Options configures a watcher run beyond the update function.
type Options struct {
	// Log receives one timestamped line per notable watcher event; nil discards.
	Log io.Writer
	// MemoryLimitMB cancels a running update that exceeds this many MiB of Go
	// process memory. Zero disables the guard.
	MemoryLimitMB uint64
}

type runSettings struct {
	log          *eventLog
	memoryLimit  uint64
	sampleMemory func() uint64
}

func newRunSettings(options Options) runSettings {
	if options.MemoryLimitMB > 0 && os.Getenv("GOMEMLIMIT") == "" {
		debug.SetMemoryLimit(int64(options.MemoryLimitMB) << 20)
	}
	return runSettings{log: &eventLog{out: options.Log}, memoryLimit: options.MemoryLimitMB << 20, sampleMemory: processMemory}
}

func processMemory() uint64 {
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)
	return stats.Sys - stats.HeapReleased
}

// guardMemory reports a wrapped ErrResourceLimit once when sampled memory
// exceeds the limit. The returned function stops sampling.
func (s runSettings) guardMemory(tripped chan<- error) func() {
	if s.memoryLimit == 0 {
		return func() {}
	}
	stop := make(chan struct{})
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		ticker := time.NewTicker(memorySampleInterval)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				if measured := s.sampleMemory(); measured > s.memoryLimit {
					tripped <- fmt.Errorf("%w: process memory %d MiB exceeds the limit of %d MiB", ErrResourceLimit, measured>>20, s.memoryLimit>>20)
					return
				}
			}
		}
	}()
	var once sync.Once
	return func() {
		once.Do(func() { close(stop) })
		<-finished
	}
}

type eventLog struct {
	mutex sync.Mutex
	out   io.Writer
}

func (l *eventLog) printf(format string, args ...any) {
	if l == nil || l.out == nil {
		return
	}
	l.mutex.Lock()
	defer l.mutex.Unlock()
	_, _ = fmt.Fprintf(l.out, "%s %s\n", time.Now().Format(time.RFC3339), fmt.Sprintf(format, args...))
}

func oneLine(text string) string {
	return strings.Join(strings.Fields(text), " ")
}
