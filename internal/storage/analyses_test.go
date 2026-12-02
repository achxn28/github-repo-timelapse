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

func TestRecentOrdersAndFiltersSavedAnalyses(t *testing.T) {
	ctx := t.Context()
	store, err := Open(ctx, filepath.Join(t.TempDir(), "analysis.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	empty, err := store.Recent(ctx, 2)
	if err != nil || empty == nil || len(empty) != 0 {
		t.Fatalf("empty list = %+v, err = %v", empty, err)
	}
	older, newer := time.Unix(100, 0).UTC(), time.Unix(200, 0).UTC()
	for _, item := range []struct {
		repository string
		checkedAt  time.Time
	}{
		{"owner/old", older}, {"owner/z", newer}, {"owner/a", newer}, {"owner/incompatible", newer},
	} {
		record := Record{Branch: "main", Tip: item.repository, CheckedAt: item.checkedAt}
		if err := store.Save(ctx, item.repository, record, []model.Commit{{Hash: record.Tip}}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := store.db.ExecContext(ctx, "UPDATE analyses SET schema_version = ? WHERE repository = ?",
		schemaVersion+1, "owner/incompatible"); err != nil {
		t.Fatal(err)
	}
	want := []Summary{
		{Repository: "owner/a", Branch: "main", Tip: "owner/a", CheckedAt: newer},
		{Repository: "owner/z", Branch: "main", Tip: "owner/z", CheckedAt: newer},
	}
	got, err := store.Recent(ctx, 2)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("recent analyses = %+v, want %+v, err = %v", got, want, err)
	}
}
