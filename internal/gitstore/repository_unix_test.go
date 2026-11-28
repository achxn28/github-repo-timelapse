//go:build unix

package gitstore

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCloneStopsAtStorageLimit(t *testing.T) {
	cloneRoot := prepareFakeGit(t, `
mkdir -p repository.git/objects
dd if=/dev/zero of=repository.git/objects/incoming bs=2048 count=1 2>/dev/null
sleep 10
`)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if _, err := Clone(ctx, Identifier{owner: "owner", name: "repo"}, CloneOptions{MaxBytes: 1024}); !errors.Is(err, ErrRepositoryTooLarge) {
		t.Fatalf("clone error = %v, want storage limit error", err)
	}
	assertEmptyCloneRoot(t, cloneRoot)
}

func TestCloneCancelsActiveGit(t *testing.T) {
	cloneRoot := prepareFakeGit(t, `sleep 10`)
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	if _, err := Clone(ctx, Identifier{owner: "owner", name: "repo"}, CloneOptions{}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("clone error = %v, want deadline exceeded", err)
	}
	assertEmptyCloneRoot(t, cloneRoot)
}

func TestCloneCleansUpGitFailure(t *testing.T) {
	cloneRoot := prepareFakeGit(t, `
mkdir repository.git
printf 'expected clone failure\n' >&2
exit 1
`)
	if _, err := Clone(context.Background(), Identifier{owner: "owner", name: "repo"}, CloneOptions{}); err == nil || !strings.Contains(err.Error(), "expected clone failure") {
		t.Fatalf("clone error = %v, want Git's diagnostic", err)
	}
	assertEmptyCloneRoot(t, cloneRoot)
}

func prepareFakeGit(t *testing.T, script string) string {
	t.Helper()
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte("#!/bin/sh\nset -eu\n"+script+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	cloneRoot := t.TempDir()
	t.Setenv("TMPDIR", cloneRoot)
	return cloneRoot
}

func assertEmptyCloneRoot(t *testing.T, path string) {
	t.Helper()
	entries, err := os.ReadDir(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("temporary clone directory was left behind: %v", entries)
	}
}
