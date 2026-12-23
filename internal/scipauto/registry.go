// Package scipauto manages user-approved, project-local SCIP analysis.
package scipauto

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/gorecodecom/goregraph/internal/scip"
)

// Status describes the most recent attempt for one authorized project.
type Status struct {
	State  string `json:"state"`
	Count  int    `json:"count,omitempty"`
	Tools  []Tool `json:"tools,omitempty"`
	Reason string `json:"reason,omitempty"`
}

type grant struct {
	Root     string
	Identity string
	ID       string
	Tools    []Tool
}

type result struct {
	State   string
	Reason  string
	Count   int
	Digest  string
	Updated int64
	Cache   string
	// Unsettled counts consecutive runs whose inputs changed during indexing.
	Unsettled int
}

func projectRoot(root string) (string, error) {
	resolved, err := canonicalDirectory(root)
	if err != nil {
		return "", err
	}
	if filepath.Dir(resolved) == resolved {
		return "", fmt.Errorf("expected a project directory")
	}
	return resolved, nil
}

func storeDir() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil || !filepath.IsAbs(dir) {
		return "", fmt.Errorf("no absolute user configuration directory")
	}
	return filepath.Join(dir, "goregraph", "scip"), nil
}

func key(root string) string {
	sum := sha256.Sum256([]byte(root))
	return hex.EncodeToString(sum[:])
}

func filename(root string) (string, error) {
	dir, err := storeDir()
	if err != nil {
		return "", err
	}
	if rel, err := filepath.Rel(root, dir); err == nil && filepath.IsLocal(rel) {
		return "", fmt.Errorf("SCIP approval must be stored outside the project")
	}
	return filepath.Join(dir, key(root)+".json"), nil
}

func (g grant) dir() string {
	dir, _ := storeDir()
	return filepath.Join(dir, key(g.Root), g.ID)
}

func readJSON(path string, value any, limit int64) error {
	data, err := readState(path, limit)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, value)
}

func readState(path string, limit int64) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > limit {
		return nil, fmt.Errorf("invalid SCIP state file")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil || int64(len(data)) > limit {
		return nil, fmt.Errorf("invalid SCIP state size")
	}
	return data, nil
}

func writeJSON(path string, value any) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".scip-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(value)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}

// Enable approves the tools that Detect returned and the user has confirmed. It
// refuses if detection now gives another result, so nothing unseen is approved.
func Enable(root string, confirmed []Tool) error {
	root, err := projectRoot(root)
	if err != nil {
		return err
	}
	path, err := filename(root)
	if err != nil {
		return err
	}
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return err
	}
	identity, err := directoryIdentity(root)
	if err != nil {
		return err
	}
	g := grant{Root: root, Identity: identity, ID: hex.EncodeToString(nonce[:])}
	detected := Detect(root)
	if !sameTools(detected, confirmed) {
		return errors.New("detected indexers changed during setup, repeat the command")
	}
	for _, t := range detected {
		if t.Path != "" {
			g.Tools = append(g.Tools, t)
		}
	}
	if len(g.Tools) == 0 {
		return fmt.Errorf("no supported indexer found on PATH for this project")
	}
	if old, ok := approved(root); ok && sameTools(old.Tools, g.Tools) {
		return nil
	}
	return writeJSON(path, g)
}

func sameTools(a, b []Tool) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// revocationRoot resolves root like projectRoot, but keeps the path of a deleted
// project addressable through its nearest existing parent.
func revocationRoot(root string) (string, error) {
	resolved, err := projectRoot(root)
	if !errors.Is(err, os.ErrNotExist) {
		return resolved, err
	}
	absolute, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(absolute))
	if errors.Is(err, os.ErrNotExist) && filepath.Dir(absolute) != absolute {
		parent, err = revocationRoot(filepath.Dir(absolute))
	}
	if err != nil {
		return "", err
	}
	return filepath.Join(parent, filepath.Base(absolute)), nil
}

// ErrNotApproved reports that no stored grant matches the project.
var ErrNotApproved = errors.New("no SCIP approval found")

// grantFile locates the stored grant of root. An existing directory also matches
// by identity, so another spelling of its path still finds the grant.
func grantFile(root string) (string, error) {
	path, err := filename(root)
	if err != nil {
		return "", err
	}
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		return path, err
	}
	dir := filepath.Dir(path)
	entries, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	info, statErr := os.Stat(root)
	for _, entry := range entries {
		var g grant
		candidate := filepath.Join(dir, entry.Name())
		if statErr != nil || !strings.HasSuffix(entry.Name(), ".json") || readJSON(candidate, &g, 64<<10) != nil || entry.Name() != key(g.Root)+".json" {
			continue
		}
		if other, err := os.Stat(g.Root); err == nil && os.SameFile(info, other) {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("%w for %s", ErrNotApproved, root)
}

// Disable revokes the grant, also for a project directory that no longer exists.
// It returns ErrNotApproved if there is none, so a mistyped path is not mistaken
// for a revocation. Previous results cannot be reused after re-enabling.
func Disable(root string) error {
	root, err := revocationRoot(root)
	if err != nil {
		return err
	}
	path, err := grantFile(root)
	if err != nil {
		return err
	}
	return os.Remove(path)
}

func approved(root string) (grant, bool) {
	path, err := filename(root)
	var g grant
	if err != nil || readJSON(path, &g, 64<<10) != nil || g.Root != root || len(g.Tools) == 0 || len(g.ID) != 32 {
		return grant{}, false
	}
	if _, err := hex.DecodeString(g.ID); err != nil {
		return grant{}, false
	}
	canonical, err := projectRoot(root)
	if err != nil || canonical != root {
		return grant{}, false
	}
	id, err := directoryIdentity(root)
	return g, err == nil && id == g.Identity
}

// EnabledProjects lists only explicitly approved paths under root, in stable order.
func EnabledProjects(root string) []string {
	dir, err := storeDir()
	if err != nil {
		return nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	root, err = projectRoot(root)
	if err != nil {
		return nil
	}
	var roots []string
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		var g grant
		if readJSON(filepath.Join(dir, entry.Name()), &g, 64<<10) != nil || entry.Name() != key(g.Root)+".json" {
			continue
		}
		rel, err := filepath.Rel(root, g.Root)
		if err != nil || !filepath.IsLocal(rel) {
			continue
		}
		if _, ok := approved(g.Root); ok {
			roots = append(roots, g.Root)
		}
	}
	return roots
}

func latest(g grant) result {
	var r result
	if readJSON(filepath.Join(g.dir(), "status.json"), &r, 16384) != nil {
		return result{State: "pending"}
	}
	return r
}

// Inspect reports background status without starting a tool or loading the graph.
func Inspect(root string) Status {
	_, status := current(root, false)
	return status
}

// Current returns only references whose approved inputs match the recorded generation.
func Current(root string) ([]scip.Reference, Status) {
	return current(root, true)
}

func current(root string, load bool) ([]scip.Reference, Status) {
	dir, err := projectRoot(root)
	if err != nil {
		return nil, Status{State: "disabled"}
	}
	g, ok := approved(dir)
	if !ok {
		return nil, Status{State: "disabled"}
	}
	r := latest(g)
	s := Status{State: r.State, Reason: r.Reason, Tools: g.Tools}
	for i, tool := range s.Tools {
		if validateExecutable(dir, tool.Path) != nil {
			s.Tools[i].Path = ""
			s.State = "missing"
			s.Reason = "approved executable unavailable, repeat setup"
		}
	}
	if s.State != "ready" {
		return nil, s
	}
	digest, err := fingerprint(dir)
	if err != nil || digest != r.Digest {
		s.State = "stale"
		return nil, s
	}
	var refs []scip.Reference
	data, checksum := cacheData(g)
	if checksum == "" || checksum != r.Cache || load && (json.Unmarshal(data, &refs) != nil || len(refs) != r.Count) {
		s.State = "stale"
		return nil, s
	}
	if active, ok := approved(dir); !ok || active.ID != g.ID || latest(g) != r {
		return nil, Status{State: "stale"}
	}
	s.Count = r.Count
	return refs, s
}

func cacheData(g grant) ([]byte, string) {
	data, err := readState(filepath.Join(g.dir(), "references.json"), maxCacheBytes)
	if err != nil {
		return nil, ""
	}
	digest := sha256.Sum256(data)
	return data, hex.EncodeToString(digest[:])
}
