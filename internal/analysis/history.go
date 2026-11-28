// Package analysis reconstructs Git repository states from first-parent deltas.
package analysis

import (
	"context"
	"fmt"
	"slices"

	"github.com/achxn28/github-repo-timelapse/internal/gitstore"
	"github.com/achxn28/github-repo-timelapse/internal/model"
)

// History owns the ordered commit metadata and deltas for a repository.
type History struct {
	commits []model.Commit
}

func FromRepository(ctx context.Context, repo *gitstore.Repository) (*History, error) {
	commits, err := repo.History(ctx)
	if err != nil {
		return nil, err
	}
	return &History{commits: commits}, nil
}

func (h *History) Len() int {
	return len(h.commits)
}

// Commits returns detached commit data in parent-to-child order.
func (h *History) Commits() []model.Commit {
	commits := slices.Clone(h.commits)
	for i := range commits {
		commits[i].Changes = slices.Clone(commits[i].Changes)
	}
	return commits
}

func (h *History) Commit(index int) (model.Commit, error) {
	if err := h.checkIndex(index); err != nil {
		return model.Commit{}, err
	}
	commit := h.commits[index]
	commit.Changes = slices.Clone(commit.Changes)
	return commit, nil
}

// CommitMetadata returns a commit without copying its file changes.
func (h *History) CommitMetadata(index int) (model.Commit, error) {
	if err := h.checkIndex(index); err != nil {
		return model.Commit{}, err
	}
	commit := h.commits[index]
	commit.Changes = nil
	return commit, nil
}

// StateAt replays the deltas through the zero-based index into a fresh state.
func (h *History) StateAt(ctx context.Context, index int) (*State, error) {
	if err := h.checkIndex(index); err != nil {
		return nil, err
	}
	state := NewState()
	for _, commit := range h.commits[:index+1] {
		if err := state.Apply(ctx, commit); err != nil {
			return nil, fmt.Errorf("apply commit %s: %w", commit.Hash, err)
		}
	}
	return state, nil
}

func (h *History) checkIndex(index int) error {
	if index < 0 || index >= h.Len() {
		return fmt.Errorf("commit index %d is outside a history of %d commits", index, h.Len())
	}
	return nil
}
