// Package analysis reconstructs Git repository states from first-parent deltas.
package analysis

import (
	"context"
	"fmt"
	"slices"
	"sort"

	"github.com/achxn28/github-repo-timelapse/internal/gitstore"
	"github.com/achxn28/github-repo-timelapse/internal/model"
)

// History owns the ordered commit metadata and deltas for a repository.
type History struct {
	commits   []model.Commit
	snapshots []snapshot
}

func FromRepository(ctx context.Context, repo *gitstore.Repository) (*History, error) {
	commits, err := repo.History(ctx)
	if err != nil {
		return nil, err
	}
	return &History{commits: commits}, nil
}

// FromSavedHistory takes ownership of a decoded first-parent commit sequence.
func FromSavedHistory(commits []model.Commit) (*History, error) {
	if len(commits) == 0 || len(commits) > gitstore.MaxCommits {
		return nil, fmt.Errorf("invalid saved commit count %d", len(commits))
	}
	parent := ""
	for i := range commits {
		commit := &commits[i]
		if commit.Hash == "" || commit.ParentHash != parent {
			return nil, fmt.Errorf("invalid saved ancestry at commit %q", commit.Hash)
		}
		parent = commit.Hash
		if commit.Changes == nil {
			commit.Changes = []model.Change{}
		}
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

// StateAt copies the nearest preceding snapshot and applies the remaining
// deltas. A history without snapshots replays from the root.
func (h *History) StateAt(ctx context.Context, index int) (*State, error) {
	if err := h.checkIndex(index); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	start := 0
	var state *State
	next := sort.Search(len(h.snapshots), func(i int) bool { return h.snapshots[i].index > index })
	if next == 0 {
		state = NewState()
	} else {
		nearest := h.snapshots[next-1]
		state = nearest.state.clone()
		start = nearest.index + 1
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	for _, commit := range h.commits[start : index+1] {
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
