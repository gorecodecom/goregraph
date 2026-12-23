package scipauto

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/gorecodecom/goregraph/internal/config"
)

const maxCacheBytes = 32 << 20

// Hash source and build inputs by content, including additions and deletions.
// Never follow links, consume special files, or include generated index output.
func fingerprint(root string) (string, error) {
	const byteLimit = 256 << 20
	cfg, err := config.Load(root)
	if err != nil {
		return "", err
	}
	output := filepath.Join(root, cfg.OutputDir)
	var total int64
	entries := 0
	digest := sha256.New()
	buf := make([]byte, 64*1024)
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == root {
			return nil
		}
		entries++
		if entries > 100000 {
			return fmt.Errorf("too many SCIP inputs")
		}
		if d.IsDir() {
			if path == output || strings.HasPrefix(d.Name(), ".goregraph-") {
				return filepath.SkipDir
			}
			switch d.Name() {
			case ".git", ".hg", ".svn", "node_modules", "goregraph-out", ".gradle", ".idea", ".next", "target", "dist", "obj", "bin", "build", "out", "vendor", "Library", "Temp", "Logs":
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasPrefix(d.Name(), ".goregraph-") || !sourceInput(d.Name()) {
			return nil
		}
		info, err := d.Info()
		if err != nil || !info.Mode().IsRegular() || info.Size() > byteLimit-total {
			return fmt.Errorf("unsupported or oversized SCIP input")
		}
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		stat, err := f.Stat()
		if err != nil || !os.SameFile(info, stat) {
			return fmt.Errorf("input changed during fingerprint")
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		fmt.Fprintf(digest, "%d:%s:%d:", len(relative), relative, info.Size())
		n, err := io.CopyBuffer(digest, io.LimitReader(f, info.Size()+1), buf)
		if err != nil || n != info.Size() {
			return fmt.Errorf("input changed during fingerprint")
		}
		total += n
		return nil
	})
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(digest.Sum(nil)), nil
}

func sourceInput(name string) bool {
	name = strings.ToLower(name)
	switch filepath.Ext(name) {
	case ".json", ".jsonc", ".xml", ".toml", ".config", ".lock", ".lockfile", ".yaml", ".yml":
		return true
	case ".go", ".mod", ".sum", ".work", ".java", ".kt", ".kts", ".scala", ".gradle", ".properties", ".cs", ".fs", ".vb", ".csproj", ".vbproj", ".fsproj", ".sln", ".slnx", ".props", ".targets", ".ts", ".tsx", ".js", ".jsx", ".cts", ".mts", ".cjs", ".mjs", ".vue", ".svelte", ".proto", ".graphql":
		return true
	}
	switch name {
	case "gradlew", "mvnw":
		return true
	}
	return false
}
