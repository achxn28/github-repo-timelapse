package storage

import (
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/achxn28/github-repo-timelapse/internal/model"
)

func TestSavePreservesPathBytesAndRejectsOlderWrites(t *testing.T) {
	ctx := t.Context()
	store, err := Open(ctx, filepath.Join(t.TempDir(), "analysis.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	record := Record{Branch: "main", Tip: "new-tip", CheckedAt: time.Unix(100, 0)}
	commits := []model.Commit{{Hash: record.Tip, Changes: []model.Change{
		{Kind: model.Added, File: model.File{Path: "a/\xff\n.go", Size: 1}},
	}}}
	if err := store.Save(ctx, "owner/repo", record, commits); err != nil {
		t.Fatal(err)
	}
	stale := Record{Branch: "main", Tip: "old-tip", CheckedAt: record.CheckedAt.Add(-time.Second)}
	if err := store.Save(ctx, "owner/repo", stale, []model.Commit{{Hash: stale.Tip}}); err == nil {
		t.Fatal("older analysis replaced a newer one")
	}
	saved, found, err := store.Latest(ctx, "owner/repo")
	if err != nil || !found || saved.Tip != record.Tip {
		t.Fatalf("saved result is %+v, found=%t, err=%v", saved, found, err)
	}
	got, err := saved.Commits()
	if err != nil || !reflect.DeepEqual(got, commits) {
		t.Fatalf("round trip returned %+v, err=%v", got, err)
	}
}
