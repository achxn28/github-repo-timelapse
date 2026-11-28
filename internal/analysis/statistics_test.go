package analysis

import (
	"testing"
	"time"

	"github.com/achxn28/github-repo-timelapse/internal/model"
)

func TestStatisticsAndFileIdentityAcrossHistory(t *testing.T) {
	now := time.Unix(3600, 0)
	h := History{commits: []model.Commit{
		{Hash: "initial", Author: "A", AuthoredAt: now, Changes: []model.Change{
			{Kind: model.Added, File: model.File{Path: "a.go", Language: "Go", Size: 7}},
			{Kind: model.Added, File: model.File{Path: "binary", Binary: true, Size: 1}},
		}},
		{Hash: "renamed", Author: "B", AuthoredAt: now.Add(-time.Hour), Changes: []model.Change{
			{Kind: model.Renamed, OldPath: "a.go", File: model.File{Path: "dir/a.py", Language: "Python", Size: 9}},
			{Kind: model.Deleted, OldPath: "binary"},
		}},
		{Hash: "modified", Author: "A", AuthoredAt: now, Changes: []model.Change{
			{Kind: model.Modified, File: model.File{Path: "dir/a.py", Language: "Python", Size: 12}},
		}},
	}}
	stats, err := h.Statistics(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if stats.CommitCount != 3 || stats.RecordedAuthors != 2 || stats.HistorySpanSeconds != 3600 ||
		len(stats.Series) != 3 || stats.Series[0].FileCount != 2 || stats.Series[0].Size != 8 ||
		stats.Series[1].FileCount != 1 || stats.Series[2].Size != 12 {
		t.Fatalf("unexpected history statistics: %+v", stats)
	}
	if stats.PeakRootFiles != 2 || len(stats.TreeBranches) != 1 ||
		stats.TreeBranches[0] != (TreeBranch{Path: "dir", PeakFiles: 1}) {
		t.Fatalf("unexpected tree branch statistics: %+v", stats)
	}

	initial, err := h.StateAt(t.Context(), 0)
	if err != nil {
		t.Fatal(err)
	}
	renamed, err := h.StateAt(t.Context(), 1)
	if err != nil {
		t.Fatal(err)
	}
	modified, err := h.StateAt(t.Context(), 2)
	if err != nil {
		t.Fatal(err)
	}
	originalID := initial.Files()["a.go"].ID
	if file := modified.Files()["dir/a.py"]; originalID == "" || renamed.Files()["dir/a.py"].ID != originalID ||
		file.ID != originalID || file.UpdatedIn != "modified" || file.LastChange != model.Modified {
		t.Fatalf("unexpected file identity: %+v", file)
	}
	if stats := renamed.Statistics(); stats.DirectoryCount != 1 || stats.Changes.Renamed != 1 ||
		stats.Changes.Deleted != 1 || stats.LanguageBytes["Python"] != 9 || stats.LanguageBytes["Go"] != 0 {
		t.Fatalf("unexpected selected statistics: %+v", stats)
	}
}

func TestTreeBranchesUseStableHistoryRanking(t *testing.T) {
	first := model.Commit{Hash: "first"}
	for _, folder := range []string{"a", "b", "c", "d", "e", "f", "g", "h", "i"} {
		first.Changes = append(first.Changes, model.Change{
			Kind: model.Added,
			File: model.File{Path: folder + "/one.go"},
		})
	}
	first.Changes = append(first.Changes, model.Change{
		Kind: model.Added,
		File: model.File{Path: "i/nested/two.go"},
	})
	history := History{commits: []model.Commit{first, {
		Hash: "remove",
		Changes: []model.Change{
			{Kind: model.Deleted, OldPath: "i/one.go"},
			{Kind: model.Deleted, OldPath: "i/nested/two.go"},
		},
	}}}
	stats, err := history.Statistics(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if branches := stats.TreeBranches; len(branches) != 8 ||
		branches[0] != (TreeBranch{Path: "i", PeakFiles: 2}) ||
		branches[1].Path != "a" || branches[7].Path != "g" {
		t.Fatalf("unexpected branch ranking: %+v", branches)
	}
}
