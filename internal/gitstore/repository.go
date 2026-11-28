package gitstore

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	// DefaultMaxBytes is the maximum on-disk size of a temporary clone by default.
	DefaultMaxBytes = 128 << 20
	cloneTimeout    = 2 * time.Minute
	storageInterval = 100 * time.Millisecond
)

// ErrRepositoryTooLarge means the temporary clone exceeded its storage budget.
var ErrRepositoryTooLarge = errors.New("repository exceeds the clone storage limit")

// CloneOptions controls the resource limits for acquisition.
type CloneOptions struct {
	MaxBytes int64 // Zero uses DefaultMaxBytes.
}

// Repository represents a bare repository with a captured default-branch tip.
type Repository struct {
	path          string
	defaultBranch string
	defaultTip    string
	cleanupDir    string
}

// Clone acquires a public GitHub repository without creating a working tree.
// The caller must close the returned repository to remove the temporary clone.
func Clone(ctx context.Context, id Identifier, options CloneOptions) (_ *Repository, err error) {
	if id.owner == "" || id.name == "" {
		return nil, errors.New("missing GitHub repository identifier")
	}
	if options.MaxBytes < 0 {
		return nil, errors.New("clone storage limit must be positive")
	}
	if options.MaxBytes == 0 {
		options.MaxBytes = DefaultMaxBytes
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	tempRoot, err := filepath.Abs(os.TempDir())
	if err != nil {
		return nil, fmt.Errorf("resolve temporary directory: %w", err)
	}
	workDir, err := os.MkdirTemp(tempRoot, "timelapse-")
	if err != nil {
		return nil, fmt.Errorf("create temporary clone directory: %w", err)
	}
	defer func() {
		if err != nil {
			if cleanupErr := os.RemoveAll(workDir); cleanupErr != nil {
				err = errors.Join(err, fmt.Errorf("remove temporary clone: %w", cleanupErr))
			}
		}
	}()

	ctx, cancel := context.WithTimeout(ctx, cloneTimeout)
	defer cancel()
	const cloneName = "repository.git"
	if err := cloneMonitored(ctx, workDir, options.MaxBytes, id.cloneURL(), cloneName); err != nil {
		return nil, fmt.Errorf("clone %s: %w", id, err)
	}
	repo, err := Open(ctx, filepath.Join(workDir, cloneName))
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", id, err)
	}
	repo.cleanupDir = workDir
	return repo, nil
}

// Open reads an existing trusted bare repository. It is used by local fixtures
// and never receives unchecked user input from the command-line interface.
func Open(ctx context.Context, path string) (*Repository, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("resolve repository path: %w", err)
	}
	repo := &Repository{path: path}
	bare, err := repo.Run(ctx, "rev-parse", "--is-bare-repository")
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(string(bare)) != "true" {
		return nil, errors.New("expected a bare repository")
	}
	head, err := repo.Run(ctx, "symbolic-ref", "--quiet", "--no-recurse", "HEAD")
	if err != nil {
		return nil, fmt.Errorf("identify default branch: %w", err)
	}
	ref := strings.TrimRight(string(head), "\r\n")
	if branch, ok := strings.CutPrefix(ref, "refs/heads/"); ok && branch != "" {
		repo.defaultBranch = branch
	} else {
		return nil, fmt.Errorf("HEAD does not point to a branch: %q", ref)
	}
	tip, err := repo.Run(ctx, "rev-parse", "--verify", "--end-of-options", ref+"^{commit}")
	if err != nil {
		return nil, fmt.Errorf("resolve default branch %q to a commit: %w", repo.defaultBranch, err)
	}
	repo.defaultTip = strings.TrimSpace(string(tip))
	if !isObjectID(repo.defaultTip) {
		return nil, fmt.Errorf("invalid default branch commit ID %q", repo.defaultTip)
	}
	return repo, nil
}

// DefaultBranch returns the branch pointed to by HEAD when the repository opened.
func (r *Repository) DefaultBranch() string { return r.defaultBranch }

// DefaultTip returns the captured commit ID of the default branch.
func (r *Repository) DefaultTip() string { return r.defaultTip }

func isObjectID(value string) bool {
	if len(value) != 40 && len(value) != 64 {
		return false
	}
	for _, c := range value {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// Close removes the controlled temporary clone, if the repository owns one.
func (r *Repository) Close() error {
	if r.cleanupDir == "" {
		return nil
	}
	if err := os.RemoveAll(r.cleanupDir); err != nil {
		return fmt.Errorf("remove temporary clone: %w", err)
	}
	return nil
}

func cloneMonitored(ctx context.Context, workDir string, maxBytes int64, source, destination string) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd, stderr := gitCommand(ctx, workDir, "clone", "--bare", "--single-branch", "--no-tags",
		"--no-recurse-submodules", "--template=", "--", source, destination)
	if err := cmd.Start(); err != nil {
		return gitError("clone", stderr, contextError(ctx, err))
	}

	// Only the clone wait runs concurrently so storage can be polled mid-download.
	finished := make(chan error, 1)
	go func() { finished <- cmd.Wait() }()
	ticker := time.NewTicker(storageInterval)
	defer ticker.Stop()
	for {
		select {
		case err := <-finished:
			if diskErr := checkStorage(ctx, workDir, maxBytes); diskErr != nil {
				return diskErr
			}
			if err != nil {
				return gitError("clone", stderr, err)
			}
			return nil
		case <-ticker.C:
			if err := checkStorage(ctx, workDir, maxBytes); err != nil {
				cancel()
				<-finished
				return err
			}
		case <-ctx.Done():
			<-finished
			return ctx.Err()
		}
	}
}

func checkStorage(ctx context.Context, directory string, maxBytes int64) error {
	var size int64
	return filepath.WalkDir(directory, func(path string, entry fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		// Git can replace or rename files while the clone is being measured.
		if errors.Is(err, fs.ErrNotExist) && path != directory {
			return nil
		}
		if err != nil {
			return fmt.Errorf("inspect clone storage: %w", err)
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		info, err := entry.Info()
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("measure clone storage: %w", err)
		}
		if info.Size() > maxBytes-size {
			return fmt.Errorf("%w (%d bytes)", ErrRepositoryTooLarge, maxBytes)
		}
		size += info.Size()
		return nil
	})
}
