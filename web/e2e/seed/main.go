// Command seed builds the offline SQLite fixture for the browser suite.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/achxn28/github-repo-timelapse/internal/model"
	"github.com/achxn28/github-repo-timelapse/internal/storage"
)

func main() {
	ctx := context.Background()
	store, err := storage.Open(ctx, os.Args[1])
	if err != nil {
		log.Fatal(err)
	}
	defer store.Close()
	records := make([]model.Commit, 0, 12)
	parent := ""
	for index := 1; index <= 12; index++ {
		commit := model.Commit{
			Hash: fmt.Sprintf("%040x", index), ParentHash: parent, Author: "Fixture author",
			AuthoredAt: time.Unix(int64(index)*86400, 0).UTC(),
			Message:    fmt.Sprintf("Fixture commit %d", index),
			Changes: []model.Change{{Kind: model.Modified, File: model.File{
				Path: "src/main.go", Mode: "100644", ObjectID: fmt.Sprintf("%040x", 100+index),
				Language: "Go", Size: int64(index) * 100,
			}}},
		}
		if index == 1 {
			commit.Changes[0].Kind = model.Added
			commit.Changes = append(commit.Changes, model.Change{Kind: model.Added, File: model.File{
				Path: "docs/usage.md", Mode: "100644", ObjectID: fmt.Sprintf("%040x", 250),
				Language: "Markdown", Size: 40,
			}})
		}
		records = append(records, commit)
		parent = commit.Hash
	}
	record := storage.Record{Branch: "main", Tip: parent, CheckedAt: time.Unix(1100000, 0).UTC()}
	if err := store.Save(ctx, "example/timelapse-fixture", record, records); err != nil {
		log.Fatal(err)
	}
}
