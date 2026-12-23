//go:build !windows

package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestPublishValidatesBeforeSwitching(t *testing.T) {
	store, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"old", "new"} {
		if err := os.MkdirAll(filepath.Join(store, "releases", id), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(store, filepath.Join(store, "releases", "alias")); err != nil {
		t.Fatal(err)
	}
	check := func(want string) {
		t.Helper()
		got, err := os.Readlink(filepath.Join(store, "current"))
		if err != nil || got != filepath.Join(store, "releases", want) {
			t.Fatalf("current=%s: %v", got, err)
		}
	}
	valid := func(string) error { return nil }
	if err := publish(store, "old", valid); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"../new", "alias", "missing", "."} {
		if publish(store, id, valid) == nil {
			t.Fatalf("accepted %q", id)
		}
		check("old")
	}
	broken := errors.New("invalid index")
	if err := publish(store, "new", func(string) error { return broken }); !errors.Is(err, broken) {
		t.Fatalf("validation: %v", err)
	}
	check("old")
	if err := publish(store, "new", valid); err != nil {
		t.Fatal(err)
	}
	check("new")
}
