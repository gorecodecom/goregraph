//go:build !windows

package pathutil

import "path/filepath"

// Resolve resolves an existing file or directory to its absolute physical path.
func Resolve(path string) (string, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(absolute)
}
