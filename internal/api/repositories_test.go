package api

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/achxn28/github-repo-timelapse/internal/analysis"
	"github.com/achxn28/github-repo-timelapse/internal/gitstore"
	"github.com/achxn28/github-repo-timelapse/internal/storage"
)

func TestSavedAnalysisSurvivesRestartAndRefresh(t *testing.T) {
	ctx := t.Context()
	id, err := gitstore.ParseIdentifier("owner/repo")
	if err != nil {
		t.Fatal(err)
	}
	updated := fixtureHistory(t)
	commits := updated.Commits()
	original, err := analysis.FromSavedHistory(commits[:1])
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "analysis ? test.sqlite")
	db, err := storage.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	cloneCalls, headCalls := 0, 0
	offline := errors.New("GitHub unavailable")
	current := original
	headTip := commits[0].Hash
	checkedAt := time.Unix(123, 0).UTC()
	loader := repositoryLoader{
		store: db, snapshotInterval: 1,
		remoteHead: func(context.Context, gitstore.Identifier) (string, string, error) {
			headCalls++
			return "trunk", headTip, nil
		},
		clone: func(context.Context, gitstore.Identifier, func(string)) (storage.Record, *analysis.History, error) {
			cloneCalls++
			if current == nil {
				return storage.Record{}, nil, offline
			}
			tip, err := current.CommitMetadata(current.Len() - 1)
			return storage.Record{Branch: "trunk", Tip: tip.Hash, CheckedAt: checkedAt}, current, err
		},
	}
	load := func(mode loadMode) (*result, error) {
		return loader.load(ctx, id, mode, func(string) {})
	}
	first, err := load(loadOrAnalyze)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = storage.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	loader.store = db
	current = nil
	reopened, err := load(reopenSaved)
	if err != nil {
		t.Fatal(err)
	}
	firstState, err := first.history.StateAt(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	reopenedState, err := reopened.history.StateAt(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	if cloneCalls != 1 || headCalls != 0 || !reflect.DeepEqual(reopened.stats, first.stats) ||
		!reflect.DeepEqual(reopenedState.Tree(), firstState.Tree()) ||
		!reopened.record.CheckedAt.Equal(checkedAt) {
		t.Fatalf("unexpected reopened analysis: %+v", reopened.record)
	}

	unchanged, err := load(refreshAnalysis)
	if err != nil {
		t.Fatal(err)
	}
	if cloneCalls != 1 || headCalls != 1 || unchanged.record.Tip != headTip ||
		!unchanged.record.CheckedAt.After(checkedAt) {
		t.Fatalf("unchanged refresh did not reuse the payload: %+v", unchanged.record)
	}
	headTip = commits[1].Hash
	if _, err := load(refreshAnalysis); !errors.Is(err, offline) {
		t.Fatalf("refresh should fail with clone error, got %v", err)
	}
	saved, err := load(loadOrAnalyze)
	if err != nil || saved.record.Tip != commits[0].Hash || saved.history.Len() != 1 {
		t.Fatalf("previous analysis should survive the failed refresh: %+v, %v", saved, err)
	}

	current = updated
	checkedAt = time.Now().UTC()
	result, err := load(refreshAnalysis)
	if err != nil {
		t.Fatal(err)
	}
	if result.record.Tip != headTip || result.history.Len() != 2 || cloneCalls != 3 || headCalls != 3 {
		t.Fatalf("unexpected refreshed analysis: %+v", result.record)
	}
}
