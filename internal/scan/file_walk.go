package scan

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gorecodecom/goregraph/internal/config"
	"github.com/gorecodecom/goregraph/internal/gitignore"
)

// WalkedFile describes an eligible file relative to the project root.
type WalkedFile struct {
	Path string
	Size int64
	// Info is the file metadata the walk obtained before visiting; for followed
	// symlinks it describes the target.
	Info os.FileInfo
}

// FileWalkReport records selection outcomes independently of extraction.
type FileWalkReport struct {
	Visited            int
	SkippedDirectories int
	Skipped            map[string]int
	IgnoreDigest       string
}

// WalkProjectFiles enumerates eligible files with directory-scoped ignore rules.
// An incomplete inventory is an error, never evidence that a file was deleted.
func WalkProjectFiles(ctx context.Context, root string, cfg config.Config, visit func(WalkedFile) error) (FileWalkReport, error) {
	return walkProjectFiles(ctx, root, cfg, gitignore.Matcher{}, nil, visit)
}

// walkProjectFiles is WalkProjectFiles with an optional name filter. Files the
// filter rejects are neither stat'ed nor counted; directories are never filtered.
func walkProjectFiles(ctx context.Context, root string, cfg config.Config, initial gitignore.Matcher, include func(name string) bool, visit func(WalkedFile) error) (FileWalkReport, error) {
	report := FileWalkReport{Skipped: map[string]int{}}
	resolved, err := filepath.Abs(root)
	if err != nil {
		return report, err
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return report, err
	}
	if !info.IsDir() {
		return report, fmt.Errorf("scan root %q is not a directory", root)
	}
	output := filepath.Clean(filepath.Join(resolved, cfg.OutputDir))
	unity := unityProjectRoot(resolved)
	digest := sha256.New()
	// The digest covers the built-in volatile file rules so a change of those
	// rules rebuilds existing indexes once.
	fmt.Fprintf(digest, "volatile-rules\x00%d\x00%t\x00", volatileRulesVersion, unity)
	var walk func(string, string, gitignore.Matcher) error
	walk = func(directory, relative string, matcher gitignore.Matcher) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if cfg.UseGitignore {
			body, err := os.ReadFile(filepath.Join(directory, ".gitignore"))
			if err != nil && !os.IsNotExist(err) {
				return fmt.Errorf("read ignore rules %s: %w", relative, err)
			}
			if err == nil {
				matcher = matcher.WithFile(relative, string(body))
				fmt.Fprintf(digest, "%s\x00%d\x00", relative, len(body))
				_, _ = digest.Write(body)
			}
		}
		entries, err := os.ReadDir(directory)
		if errors.Is(err, fs.ErrNotExist) && relative != "" {
			// The directory vanished after its parent listed it. The build
			// compares inventories again after analysis, so a directory that
			// comes back cannot be published unnoticed.
			return nil
		}
		if err != nil {
			return fmt.Errorf("enumerate %s: %w", relative, err)
		}
		for _, entry := range entries {
			if err := ctx.Err(); err != nil {
				return err
			}
			rel := filepath.ToSlash(filepath.Join(relative, entry.Name()))
			path := filepath.Join(directory, entry.Name())
			report.Visited++
			// A workspace contract walk starts above the Unity projects. Check
			// the immediate parent before entering a potentially huge cache.
			generated := entry.IsDir() && unityGeneratedDirectory(entry.Name()) &&
				((relative == "" && unity) || (relative != "" && include != nil && unityProjectRoot(directory)))
			if filepath.Clean(path) == output || generatedScratchName(entry.Name()) || generated {
				report.Skipped["generated_output"]++
				if entry.IsDir() {
					report.SkippedDirectories++
				}
				continue
			}
			if volatileFile(entry.Name(), relative, entry.IsDir(), unity) {
				report.Skipped["volatile"]++
				continue
			}
			if shouldSkipPath(rel, entry.IsDir(), cfg, gitignore.Matcher{}) {
				report.Skipped["excluded"]++
				if entry.IsDir() {
					report.SkippedDirectories++
				}
				continue
			}
			if matcher.Ignored(rel, entry.IsDir()) {
				report.Skipped["gitignore"]++
				if entry.IsDir() {
					report.SkippedDirectories++
				}
				continue
			}
			if entry.Type()&os.ModeSymlink != 0 {
				if !cfg.FollowSymlinks {
					report.Skipped["symlink"]++
					continue
				}
				if include != nil && !include(entry.Name()) {
					continue
				}
				// Following directory links was never part of WalkDir traversal.
				target, err := filepath.EvalSymlinks(path)
				if err != nil {
					return fmt.Errorf("resolve %s: %w", rel, err)
				}
				relTarget, err := filepath.Rel(resolved, target)
				if err != nil || relTarget == ".." || strings.HasPrefix(relTarget, ".."+string(filepath.Separator)) {
					return fmt.Errorf("symlink %s escapes project root", rel)
				}
				info, err := os.Stat(target)
				if err != nil {
					return fmt.Errorf("stat %s: %w", rel, err)
				}
				if !info.Mode().IsRegular() {
					report.Skipped["symlink"]++
					continue
				}
				if info.Size() > projectAssetFileSizeLimit(rel, cfg, unity) {
					report.Skipped["size_limit"]++
					continue
				}
				if err := visit(WalkedFile{Path: rel, Size: info.Size(), Info: info}); err != nil {
					return err
				}
				continue
			}
			if entry.IsDir() {
				if err := walk(path, rel, matcher); err != nil {
					return err
				}
				continue
			}
			if include != nil && !include(entry.Name()) {
				continue
			}
			info, err := entry.Info()
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			if err != nil {
				return fmt.Errorf("stat %s: %w", rel, err)
			}
			if !info.Mode().IsRegular() {
				report.Skipped["non_regular"]++
				continue
			}
			if info.Size() > projectAssetFileSizeLimit(rel, cfg, unity) {
				report.Skipped["size_limit"]++
				continue
			}
			if err := visit(WalkedFile{Path: rel, Size: info.Size(), Info: info}); err != nil {
				return err
			}
		}
		return nil
	}
	err = walk(resolved, "", initial)
	report.IgnoreDigest = hex.EncodeToString(digest.Sum(nil))
	return report, err
}

// volatileRulesVersion identifies the built-in volatile file rules in the
// ignore digest.
const volatileRulesVersion = 1

// volatileFile reports editor scratch files and, in Unity projects, test
// scenes that the editor creates and deletes while it runs. They are rules of
// the walk rather than Exclude patterns because Exclude has no globs and the
// Unity names must not apply to other projects.
func volatileFile(name, relative string, isDir, unity bool) bool {
	if isDir {
		return false
	}
	switch {
	case strings.HasSuffix(name, ".swp"), strings.HasSuffix(name, ".swo"), strings.HasSuffix(name, "~"),
		strings.HasPrefix(name, ".#"), len(name) > 1 && strings.HasPrefix(name, "#") && strings.HasSuffix(name, "#"),
		name == ".DS_Store":
		return true
	}
	return unity && relative == "Assets" && strings.HasPrefix(name, "InitTestScene") &&
		(strings.HasSuffix(name, ".unity") || strings.HasSuffix(name, ".unity.meta"))
}

func unityProjectRoot(root string) bool {
	return workspaceRegularFileExists(filepath.Join(root, "ProjectSettings", "ProjectVersion.txt")) &&
		workspaceRegularFileExists(filepath.Join(root, "Packages", "manifest.json"))
}

func unityGeneratedDirectory(name string) bool {
	switch strings.ToLower(name) {
	case "library", "temp", "obj", "logs", "usersettings":
		return true
	default:
		return false
	}
}

func generatedScratchName(name string) bool {
	return strings.HasPrefix(name, ".goregraph-stage-") || strings.HasPrefix(name, ".goregraph-backup-") || strings.HasPrefix(name, ".goregraph-journal-") || strings.HasPrefix(name, ".goregraph-lock-") || strings.HasPrefix(name, ".goregraph-writer-")
}

// SnapshotProjectFiles returns the same content inventory used by incremental updates.
func SnapshotProjectFiles(ctx context.Context, root string, cfg config.Config) ([]FileRecord, FileWalkReport, error) {
	return snapshotProjectFilesCached(ctx, root, cfg, nil)
}

func snapshotProjectFilesCached(ctx context.Context, root string, cfg config.Config, cache *SnapshotCache) ([]FileRecord, FileWalkReport, error) {
	absolute, err := filepath.Abs(root)
	if err != nil {
		return nil, FileWalkReport{Skipped: map[string]int{}}, err
	}
	var previous, next map[string]fileEntry
	if cache != nil {
		previous, next = cache.files.load(absolute), map[string]fileEntry{}
	}
	var records []FileRecord
	report, err := WalkProjectFiles(ctx, root, cfg, func(file WalkedFile) error {
		key := filepath.Join(absolute, filepath.FromSlash(file.Path))
		entry, hit := previous[key]
		if !hit || !entry.matches(file.Info) {
			observed := time.Now()
			record, kept, err := projectFileRecord(ctx, root, file)
			if errors.Is(err, fs.ErrNotExist) {
				// A vanished file is absent from the inventory and not cached.
				return nil
			}
			if err != nil {
				return err
			}
			entry = fileEntry{fileIdentity: fileIdentity{info: file.Info, observed: observed}, record: record, kept: kept}
		}
		if next != nil && file.Info != nil {
			next[key] = entry
		}
		if entry.kept {
			records = append(records, entry.record)
		}
		return nil
	})
	if cache != nil {
		cache.files.store(absolute, next, err == nil)
	}
	return records, report, err
}

// projectFileRecord reports false for binary files that are intentionally omitted.
func projectFileRecord(ctx context.Context, root string, file WalkedFile) (FileRecord, bool, error) {
	if projectBinaryAssetFile(root, file.Path) {
		record, err := binaryAssetRecord(ctx, root, file)
		return record, err == nil, err
	}
	body, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(file.Path)))
	if err != nil {
		return FileRecord{}, false, fmt.Errorf("read %s: %w", file.Path, err)
	}
	if int64(len(body)) != file.Size {
		return FileRecord{}, false, fmt.Errorf("%w during snapshot: %s", ErrSourceChanged, file.Path)
	}
	if isBinary(body) && detectLanguage(file.Path) != "unity" {
		return FileRecord{}, false, nil
	}
	record := fileRecord(file.Path, file.Size, body)
	if isBinary(body) {
		record.Kind = "binary_asset"
	}
	return record, true, nil
}
