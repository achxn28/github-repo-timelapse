package api

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/achxn28/github-repo-timelapse/internal/analysis"
	"github.com/achxn28/github-repo-timelapse/internal/gitstore"
	"github.com/achxn28/github-repo-timelapse/internal/storage"
)

type repositoryLoader struct {
	store            *storage.Store
	snapshotInterval int
	remoteHead       func(context.Context, gitstore.Identifier) (string, string, error)
	clone            func(context.Context, gitstore.Identifier, func(string)) (storage.Record, *analysis.History, error)
}

type loadMode int

const (
	loadOrAnalyze loadMode = iota
	refreshAnalysis
	reopenSaved
)

var errSavedUnavailable = errors.New("saved analysis unavailable")

func (l repositoryLoader) load(ctx context.Context, id gitstore.Identifier, mode loadMode, stage func(string)) (*result, error) {
	saved, found, err := l.store.Latest(ctx, id.String())
	if err != nil {
		return nil, fmt.Errorf("read saved analysis: %w", err)
	}
	if mode == reopenSaved && !found {
		return nil, errSavedUnavailable
	}
	if found && mode != refreshAnalysis {
		stage("loading saved analysis")
		data, err := l.restore(ctx, saved)
		if err == nil || ctx.Err() != nil {
			return data, err
		}
		if mode == reopenSaved {
			return nil, errors.Join(errSavedUnavailable, err)
		}
		// Replace unreadable saved data only after a valid analysis is available.
	}
	if found && mode == refreshAnalysis {
		stage("checking the default branch on GitHub")
		branch, tip, err := l.remoteHead(ctx, id)
		if err != nil {
			return nil, fmt.Errorf("check the default branch: %w", err)
		}
		if branch == saved.Branch && tip == saved.Tip {
			stage("loading saved analysis")
			saved.CheckedAt = time.Now().UTC().Truncate(time.Millisecond)
			if data, err := l.restore(ctx, saved); err == nil {
				if err := l.store.MarkChecked(ctx, id.String(), saved); err != nil {
					return nil, fmt.Errorf("update saved check time: %w", err)
				}
				return data, nil
			} else if ctx.Err() != nil {
				return nil, err
			}
			// Refresh can recover an unreadable payload even if the tip matches.
		}
	}

	stage("cloning repository")
	record, history, err := l.clone(ctx, id, stage)
	if err != nil {
		return nil, err
	}
	stage("preparing visualization")
	data, err := l.prepare(ctx, record, history)
	if err != nil {
		return nil, err
	}
	stage("saving analysis")
	if err := l.store.Save(ctx, id.String(), record, history.Commits()); err != nil {
		return nil, fmt.Errorf("save completed analysis: %w", err)
	}
	return data, nil
}

func (l repositoryLoader) restore(ctx context.Context, saved storage.Record) (*result, error) {
	commits, err := saved.Commits()
	if err != nil {
		return nil, fmt.Errorf("decode saved history: %w", err)
	}
	history, err := analysis.FromSavedHistory(commits)
	if err != nil {
		return nil, err
	}
	return l.prepare(ctx, saved, history)
}

func (l repositoryLoader) prepare(ctx context.Context, record storage.Record, history *analysis.History) (*result, error) {
	prepared, stats, err := history.Prepare(ctx, l.snapshotInterval)
	if err != nil {
		return nil, fmt.Errorf("reconstruct history: %w", err)
	}
	// Retain only database metadata in the live analysis.
	record = storage.Record{Branch: record.Branch, Tip: record.Tip, CheckedAt: record.CheckedAt}
	return &result{record: record, history: prepared, stats: stats}, nil
}

func cloneHistory(ctx context.Context, id gitstore.Identifier, stage func(string)) (_ storage.Record, _ *analysis.History, err error) {
	repo, err := gitstore.Clone(ctx, id, gitstore.CloneOptions{})
	if err != nil {
		return storage.Record{}, nil, fmt.Errorf("clone repository: %w", err)
	}
	defer func() { err = errors.Join(err, repo.Close()) }()

	record := storage.Record{Branch: repo.DefaultBranch(), Tip: repo.DefaultTip(), CheckedAt: time.Now().UTC().Truncate(time.Millisecond)}
	stage("extracting history and file changes")
	history, err := analysis.FromRepository(ctx, repo)
	if err != nil {
		return storage.Record{}, nil, fmt.Errorf("extract history: %w", err)
	}
	return record, history, nil
}
