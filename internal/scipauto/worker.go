package scipauto

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/gorecodecom/goregraph/internal/scip"
)

// Worker coalesces changes while one background goroutine runs approved tools.
type Worker struct {
	wake   chan struct{}
	cancel context.CancelFunc
	done   chan struct{}
}

// Start schedules work only after a normal watcher update or a local grant change.
func Start(parent context.Context, root string, eligible func(string) bool) *Worker {
	ctx, cancel := context.WithCancel(parent)
	w := &Worker{wake: make(chan struct{}, 1), cancel: cancel, done: make(chan struct{})}
	go func() {
		defer close(w.done)
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		last := make(map[string]time.Time)
		for {
			event := false
			select {
			case <-ctx.Done():
				return
			case <-w.wake:
				event = true
			case <-ticker.C:
			}
			for _, project := range EnabledProjects(root) {
				if ctx.Err() != nil {
					return
				}
				g, ok := approved(project)
				if !ok || (!event && time.Since(last[g.ID]) < time.Minute) || !eligible(project) {
					continue
				}
				last[g.ID] = time.Now()
				refresh(ctx, g, Run)
			}
		}
	}()
	return w
}

// Notify schedules a check without delaying the watcher's normal update loop.
func (w *Worker) Notify() {
	select {
	case w.wake <- struct{}{}:
	default:
	}
}

// Close cancels active processes and bounds shutdown if a filesystem is unresponsive.
func (w *Worker) Close() {
	w.cancel()
	select {
	case <-w.done:
	case <-time.After(5 * time.Second):
	}
}

const (
	failureBackoff      = 5 * time.Minute
	minUnsettledBackoff = time.Minute
	maxUnsettledBackoff = time.Hour
)

// unsettledBackoff delays another run after inputs changed during indexing and
// not again since. Later changes shorten the wait to minUnsettledBackoff. The
// first retry is immediate, since an ordinary edit or a one-time generated file
// settles. Later ones slow down, so an indexer that rewrites project files on
// every run cannot keep building without end.
func unsettledBackoff(runs int) time.Duration {
	if runs < 2 {
		return 0
	}
	delay := minUnsettledBackoff
	for i := 2; i < runs && delay < maxUnsettledBackoff; i++ {
		delay *= 2
	}
	return min(delay, maxUnsettledBackoff)
}

type runner func(context.Context, string, Tool, string) error

func refresh(ctx context.Context, g grant, run runner) {
	start, err := fingerprint(g.Root)
	prev := latest(g)
	if ctx.Err() != nil {
		return
	}
	save := func(r result) error {
		r.Updated = time.Now().Unix()
		r.Digest = start
		return writeJSON(filepath.Join(g.dir(), "status.json"), r)
	}
	if err != nil {
		_ = save(result{State: "failed", Reason: "cannot verify project inputs", Unsettled: prev.Unsettled})
		return
	}
	elapsed := time.Since(time.Unix(prev.Updated, 0))
	if start == prev.Digest {
		if prev.State == "ready" {
			if _, sum := cacheData(g); sum != "" && sum == prev.Cache {
				return
			}
		}
	}
	wait := unsettledBackoff(prev.Unsettled)
	if start != prev.Digest {
		// Something may keep rewriting inputs, so even new changes wait briefly
		// once repeated runs did not settle.
		wait = min(wait, minUnsettledBackoff)
	} else if prev.Unsettled == 0 && (prev.State == "failed" || prev.State == "missing") {
		wait = failureBackoff
	}
	if elapsed < wait {
		return
	}
	// Recheck authorization before every external command and before publication.
	authorized := func() bool {
		active, ok := approved(g.Root)
		return ok && active.ID == g.ID && ctx.Err() == nil
	}
	if !authorized() || save(result{State: "running", Unsettled: prev.Unsettled}) != nil {
		return
	}
	// Inputs can change during a run through a user's edit or through the tool
	// itself. Recording the inputs left behind and counting such runs retries
	// after an edit without letting a tool that changes files trigger itself.
	unsettled := func() int {
		after, err := fingerprint(g.Root)
		if err == nil && after == start {
			return 0
		}
		if err == nil {
			start = after
		}
		return prev.Unsettled + 1
	}
	stop := func(state, reason string) {
		runs := unsettled()
		_ = save(result{State: state, Reason: reason, Unsettled: runs})
	}
	work, err := os.MkdirTemp(g.dir(), ".attempt-")
	if err != nil {
		_ = save(result{State: "failed", Reason: "cannot create private working directory"})
		return
	}
	defer os.RemoveAll(work)
	var refs []scip.Reference
	var size int64
	for i, tool := range g.Tools {
		if !authorized() {
			return
		}
		if _, err := os.Stat(tool.Path); err != nil {
			stop("missing", tool.Name+" unavailable, repeat setup")
			return
		}
		out := filepath.Join(work, fmt.Sprintf("index-%d.scip", i))
		if err := runApproved(ctx, g, tool, out, run); err != nil {
			stop("failed", tool.Name+" did not finish, check the project toolchain")
			return
		}
		links, err := readArtifact(out)
		if err != nil {
			stop("failed", tool.Name+" returned an invalid SCIP index")
			return
		}
		for _, ref := range links {
			size += int64(len(ref.Symbol) + len(ref.ReferencePath) + len(ref.DefinitionPath) + 128)
			if size > maxCacheBytes {
				stop("failed", "reference cache exceeds the size limit")
				return
			}
		}
		refs = append(refs, links...)
	}
	if !authorized() {
		return
	}
	if runs := unsettled(); runs > 0 {
		reason := "project changed during indexing"
		if runs > 1 {
			reason = "project changed during repeated indexing, retrying less often, check whether the indexer rewrites project files"
		}
		_ = save(result{State: "stale", Reason: reason, Unsettled: runs})
		return
	}
	path := filepath.Join(g.dir(), "references.json")
	if err := writeJSON(path, refs); err != nil {
		_ = save(result{State: "failed", Reason: "cannot save SCIP references"})
		return
	}
	r := result{State: "ready", Count: len(refs)}
	_, r.Cache = cacheData(g)
	if r.Cache == "" {
		_ = save(result{State: "failed", Reason: "invalid or oversized SCIP cache"})
		return
	}
	_ = save(r)
}

func runApproved(parent context.Context, g grant, tool Tool, out string, run runner) error {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if current, ok := approved(g.Root); !ok || current.ID != g.ID {
					cancel()
					return
				}
			}
		}
	}()
	return run(ctx, g.Root, tool, out)
}

func readArtifact(path string) ([]scip.Reference, error) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil, errors.New("invalid output")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return scip.Read(f)
}
