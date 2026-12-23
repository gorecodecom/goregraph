package mcp

import (
	"fmt"
	"io"
	"path/filepath"

	"github.com/gorecodecom/goregraph/internal/agent"
)

// ServePublished pins the release symlink once for the lifetime of the connection.
// The operator must supply an immutable tree and enforce access through the OS.
func ServePublished(root string, input io.Reader, output io.Writer) error {
	abs, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	pinned, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return err
	}
	if err := agent.ValidatePublished(pinned); err != nil {
		return fmt.Errorf("published snapshot: %w", err)
	}
	return ServeWithOptions(input, output, Options{publishedRoot: pinned})
}
