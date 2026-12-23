// Command publish-team selects an existing immutable GoreGraph release on a Unix CI host.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/gorecodecom/goregraph/internal/agent"
)

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: publish-team <store> <release-id>")
		os.Exit(2)
	}
	if err := publish(os.Args[1], os.Args[2], agent.ValidatePublished); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// The store and immutable releases are owned by one trusted publisher.
// Temporary and current links share a filesystem so rename is atomic on Unix.
func publish(store, id string, validate func(string) error) error {
	if runtime.GOOS == "windows" {
		return fmt.Errorf("team publication requires a Unix host")
	}
	if id == "" || id == "." || !filepath.IsLocal(id) || filepath.Base(id) != id {
		return fmt.Errorf("expected a single release directory name")
	}
	root, err := filepath.Abs(store)
	if err != nil {
		return err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return err
	}
	release := filepath.Join(root, "releases", id)
	resolved, err := filepath.EvalSymlinks(release)
	if err != nil {
		return err
	}
	if resolved != release {
		return fmt.Errorf("release directory must not be a symlink")
	}
	if err := validate(release); err != nil {
		return fmt.Errorf("release validation: %w", err)
	}
	current := filepath.Join(root, "current")
	if info, err := os.Lstat(current); err == nil {
		if info.Mode()&os.ModeSymlink == 0 {
			return fmt.Errorf("refusing to replace non-link current")
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	temp, err := os.MkdirTemp(root, ".publish-")
	if err != nil {
		return err
	}
	defer os.Remove(temp)
	link := filepath.Join(temp, "current")
	if err := os.Symlink(release, link); err != nil {
		return err
	}
	defer os.Remove(link)
	return os.Rename(link, current)
}
