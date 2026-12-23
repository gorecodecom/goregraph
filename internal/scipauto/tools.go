package scipauto

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Tool describes a supported indexer and its discovered executable.
// An empty Path indicates that the executable needs to be installed.
type Tool struct {
	Name       string `json:"name"`
	Path       string `json:"path,omitempty"`
	Install    string `json:"install"`
	SearchPath string `json:"search_path,omitempty"`
}

const maximumToolDuration = 10 * time.Minute

// Detect recognizes indexers for root-level build and package manifests.
// The returned executable locations are resolved during setup.
func Detect(root string) []Tool {
	root, err := canonicalDirectory(root)
	if err != nil {
		return nil
	}
	var tools []Tool
	dirs := searchDirectories(root, os.Getenv("PATH"), false)
	add := func(name, install string) {
		tools = append(tools, Tool{
			Name: name, Path: findExecutable(root, name, dirs), Install: install,
			SearchPath: strings.Join(dirs, string(os.PathListSeparator)),
		})
	}
	if hasMarker(root, "go.mod") {
		add("scip-go", "go install github.com/scip-code/scip-go/cmd/scip-go@latest")
	}
	if hasMarker(root, "tsconfig.json", "jsconfig.json", "package.json") {
		add("scip-typescript", "npm install -g @sourcegraph/scip-typescript")
	}
	if javaBuildTool(root) != "" {
		add("scip-java", "https://github.com/scip-code/scip-java/blob/main/docs/getting-started.md#install-scip-java")
	}
	entries, err := os.ReadDir(root)
	if err == nil {
		for _, entry := range entries {
			extension := strings.ToLower(filepath.Ext(entry.Name()))
			if (extension == ".sln" || extension == ".slnx" || extension == ".csproj" || extension == ".vbproj") &&
				hasMarker(root, entry.Name()) {
				add("scip-dotnet", "dotnet tool install --global scip-dotnet")
				break
			}
		}
	}
	return tools
}

// Run invokes a previously selected indexer with fixed arguments. The
// caller supplies a fresh absolute output filename in its private directory.
func Run(ctx context.Context, root string, tool Tool, output string) error {
	root, err := canonicalDirectory(root)
	if err != nil {
		return err
	}
	if err := validateExecutable(root, tool.Path); err != nil {
		return err
	}
	if !filepath.IsAbs(output) || filepath.Clean(output) != output {
		return errors.New("SCIP output must be an absolute, clean path")
	}
	outputDir, err := canonicalDirectory(filepath.Dir(output))
	if err != nil || within(root, outputDir) {
		return errors.New("SCIP output must be in a separate, existing directory")
	}
	output = filepath.Join(outputDir, filepath.Base(output))
	if _, err := os.Lstat(output); !errors.Is(err, os.ErrNotExist) {
		return errors.New("SCIP output must be a fresh filename")
	}
	args, err := toolArguments(root, tool.Name, output)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, maximumToolDuration)
	defer cancel()
	cmd := exec.CommandContext(ctx, tool.Path, args...)
	cmd.Dir = root
	cmd.Env = toolEnvironment(root, tool)
	cmd.WaitDelay = 5 * time.Second
	configureProcess(cmd)
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("%s interrupted: %w", tool.Name, ctx.Err())
		}
		// Avoid relaying output or parameters that might contain credentials or source.
		var exitError *exec.ExitError
		if errors.As(err, &exitError) {
			return fmt.Errorf("%s exited with status %d", tool.Name, exitError.ExitCode())
		}
		return fmt.Errorf("could not run %s", tool.Name)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	info, err := os.Lstat(output)
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return fmt.Errorf("%s did not generate a regular, nonempty SCIP index", tool.Name)
	}
	return nil
}

func toolArguments(root, name, output string) ([]string, error) {
	switch name {
	case "scip-go":
		return []string{"--output", output, "./..."}, nil
	case "scip-typescript":
		return []string{"index", "--output", output, "--infer-tsconfig", "--no-progress-bar"}, nil
	case "scip-dotnet":
		return []string{"index", "--output", output}, nil
	case "scip-java":
		buildTool := javaBuildTool(root)
		if _, err := os.Lstat(output + ".shards"); !errors.Is(err, os.ErrNotExist) {
			return nil, errors.New("SCIP Java requires a fresh shard directory")
		}
		args := []string{"index", "--output", output, "--targetroot", output + ".shards", "--build-tool", buildTool, "--"}
		// Supplying an explicit non-clean build command preserves existing
		// build artifacts and avoids the indexer's default clean task.
		switch buildTool {
		case "Gradle":
			return append(args, "--rerun-tasks", "scipPrintDependencies", "scipCompileAll"), nil
		case "Maven":
			return append(args, "--batch-mode", "-DskipTests", "test-compile"), nil
		default:
			return nil, errors.New("SCIP Java requires Gradle or Maven")
		}
	default:
		return nil, errors.New("unsupported SCIP indexer")
	}
}

func javaBuildTool(root string) string {
	if hasMarker(root, "build.gradle", "build.gradle.kts", "settings.gradle", "settings.gradle.kts") {
		return "Gradle"
	}
	if hasMarker(root, "pom.xml") {
		return "Maven"
	}
	return ""
}

func hasMarker(root string, names ...string) bool {
	for _, name := range names {
		info, err := os.Lstat(filepath.Join(root, name))
		if err == nil && info.Mode().IsRegular() {
			return true
		}
	}
	return false
}

func canonicalDirectory(path string) (string, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(absolute)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(resolved)
	if err != nil || !info.IsDir() {
		return "", errors.New("expected a directory")
	}
	return resolved, nil
}

func within(root, path string) bool {
	relative, err := filepath.Rel(root, path)
	if err == nil && filepath.IsLocal(relative) {
		return true
	}
	// Match physical directory identity as well, including alternate casing on
	// case-insensitive filesystems. Callers pass resolved absolute locations.
	rootInfo, err := os.Stat(root)
	if err != nil {
		return false
	}
	for {
		if info, err := os.Stat(path); err == nil && os.SameFile(rootInfo, info) {
			return true
		}
		parent := filepath.Dir(path)
		if parent == path {
			return false
		}
		path = parent
	}
}

func searchDirectories(root, pathList string, pinned bool) []string {
	boundary := projectBoundary(root)
	var dirs []string
	seen := map[string]bool{}
	for _, directory := range filepath.SplitList(pathList) {
		if !filepath.IsAbs(directory) {
			continue
		}
		resolved, err := canonicalDirectory(directory)
		if err != nil || (pinned && resolved != directory) || within(boundary, resolved) || seen[resolved] || !trustedToolDirectory(resolved) {
			continue
		}
		seen[resolved] = true
		dirs = append(dirs, resolved)
	}
	return dirs
}

func findExecutable(root, name string, dirs []string) string {
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	for _, directory := range dirs {
		candidate, err := filepath.EvalSymlinks(filepath.Join(directory, name))
		if err == nil && validateExecutable(root, candidate) == nil {
			return candidate
		}
	}
	return ""
}

func validateExecutable(root, path string) error {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path || within(projectBoundary(root), path) {
		return errors.New("SCIP indexer must be an absolute executable outside the project and its repository")
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil || resolved != path {
		return errors.New("SCIP indexer path changed or is unavailable; rerun setup")
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || !trustedToolFile(info) {
		return errors.New("SCIP indexer is unavailable or has an unsafe owner or permissions; rerun setup")
	}
	if !trustedToolDirectory(filepath.Dir(path)) {
		return errors.New("SCIP indexer directory has an unsafe owner or permissions")
	}
	if runtime.GOOS == "windows" {
		if !strings.EqualFold(filepath.Ext(path), ".exe") {
			return errors.New("SCIP requires a native executable on Windows")
		}
	} else if info.Mode().Perm()&0111 == 0 {
		return errors.New("SCIP indexer is not executable")
	}
	return nil
}

// projectBoundary returns the outermost enclosing Git repository or GoreGraph
// workspace of root, or root itself. Programs below it belong to the code being
// indexed. A repository that contains the home directory, such as one for
// dotfiles, is not a boundary because installed tools live there.
func projectBoundary(root string) string {
	home, err := os.UserHomeDir()
	if err == nil {
		home, err = canonicalDirectory(home)
	}
	boundary := root
	for directory := root; ; directory = filepath.Dir(directory) {
		if err == nil && within(directory, home) {
			return boundary
		}
		for _, marker := range []string{".git", ".goregraph-workspace", ".goregraph-workspace.yml"} {
			if _, statErr := os.Lstat(filepath.Join(directory, marker)); statErr == nil {
				boundary = directory
			}
		}
		if filepath.Dir(directory) == directory {
			return boundary
		}
	}
}

// trustedToolFile accepts a program that only root or the current user can
// change. Windows access control lists are not evaluated.
func trustedToolFile(info os.FileInfo) bool {
	return runtime.GOOS == "windows" || info.Mode().Perm()&0022 == 0 && trustedOwner(info)
}

// trustedToolDirectory reports whether only root, the current user or the
// directory's own group can replace programs in it. Group write access is
// accepted because Homebrew installs its bin directory that way. Every parent
// needs a trusted owner too, and may be writable by everyone only with the
// sticky bit, which stops others from replacing entries they do not own.
func trustedToolDirectory(directory string) bool {
	if runtime.GOOS == "windows" {
		return true
	}
	for current := directory; ; current = filepath.Dir(current) {
		info, err := os.Stat(current)
		if err != nil || !trustedDirectoryInfo(info, current != directory) || ownershipIgnored(current) {
			return false
		}
		if filepath.Dir(current) == current {
			return true
		}
	}
}

func trustedDirectoryInfo(info os.FileInfo, parent bool) bool {
	return trustedOwner(info) &&
		(info.Mode().Perm()&0002 == 0 || parent && info.Mode()&os.ModeSticky != 0)
}

// SkippedDirectory is a PATH entry that indexers cannot use.
type SkippedDirectory struct {
	Path   string
	Reason string
}

// SkippedDirectories lists existing PATH directories that indexers cannot use.
func SkippedDirectories(root string) []SkippedDirectory {
	root, err := canonicalDirectory(root)
	if err != nil {
		return nil
	}
	boundary := projectBoundary(root)
	var skipped []SkippedDirectory
	seen := map[string]bool{}
	for _, directory := range filepath.SplitList(os.Getenv("PATH")) {
		if !filepath.IsAbs(directory) {
			continue
		}
		resolved, err := canonicalDirectory(directory)
		if err != nil || seen[resolved] {
			continue
		}
		seen[resolved] = true
		if within(boundary, resolved) {
			skipped = append(skipped, SkippedDirectory{resolved, "inside the project or its repository"})
		} else if !trustedToolDirectory(resolved) {
			skipped = append(skipped, SkippedDirectory{resolved, "unsafe owner or permissions on it or a parent"})
		}
	}
	return skipped
}

func toolEnvironment(root string, tool Tool) []string {
	// Child processes may need the compiler and other installed build tools.
	// Keep absolute, resolved search directories outside the project.
	var env []string
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		if name == "PATH" || (runtime.GOOS != "windows" && name == "PWD") || (runtime.GOOS == "windows" &&
			(strings.EqualFold(name, "PATH") || strings.EqualFold(name, "NoDefaultCurrentDirectoryInExePath"))) {
			continue
		}
		env = append(env, entry)
	}
	dirs := searchDirectories(root, tool.SearchPath, true)
	if len(dirs) == 0 {
		// Avoid an empty PATH, which may search the current project directory.
		dirs = []string{filepath.Dir(tool.Path)}
	}
	env = append(env, "PATH="+strings.Join(dirs, string(os.PathListSeparator)))
	if runtime.GOOS == "windows" {
		env = append(env, "NoDefaultCurrentDirectoryInExePath=1")
	} else {
		env = append(env, "PWD="+root)
	}
	return env
}
