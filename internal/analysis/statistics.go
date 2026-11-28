package analysis

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
)

type ChangeCounts struct {
	Added    int `json:"added"`
	Modified int `json:"modified"`
	Deleted  int `json:"deleted"`
	Renamed  int `json:"renamed"`
}

type StateStatistics struct {
	DirectoryCount int              `json:"directoryCount"`
	LanguageBytes  map[string]int64 `json:"languageBytes"`
	Changes        ChangeCounts     `json:"changes"`
}

// Statistics describes the selected state, excluding the root from the directory count.
func (s *State) Statistics() StateStatistics {
	languages := make(map[string]int64)
	for _, file := range s.files {
		language := file.Language
		if language == "" {
			language = "Unclassified"
		}
		languages[language] += file.Size
	}
	return StateStatistics{
		DirectoryCount: len(s.dirs) - 1,
		LanguageBytes:  languages,
		Changes:        s.changes,
	}
}

type HistoryPoint struct {
	FileCount int   `json:"fileCount"`
	Size      int64 `json:"size"`
}

type HistoryStatistics struct {
	CommitCount        int            `json:"commitCount"`
	RecordedAuthors    int            `json:"recordedAuthors"`
	HistorySpanSeconds int64          `json:"historySpanSeconds"`
	Series             []HistoryPoint `json:"series"`
	TreeBranches       []TreeBranch   `json:"treeBranches"`
	PeakRootFiles      int            `json:"peakRootFiles"`
}

type TreeBranch struct {
	Path      string `json:"path"`
	PeakFiles int    `json:"peakFiles"`
}

const treeBranchLimit = 8

// Statistics validates the deltas in one sequential pass and records one point
// per commit. The span uses the earliest and latest recorded author dates.
func (h *History) Statistics(ctx context.Context) (HistoryStatistics, error) {
	_, stats, err := h.Prepare(ctx, 0)
	return stats, err
}

// Prepare builds immutable snapshots and history statistics in one pass.
// interval is the number of commits between snapshots. Zero disables them.
func (h *History) Prepare(ctx context.Context, interval int) (*History, HistoryStatistics, error) {
	if interval < 0 {
		return nil, HistoryStatistics{}, fmt.Errorf("snapshot interval must be nonnegative")
	}
	if err := ctx.Err(); err != nil {
		return nil, HistoryStatistics{}, err
	}
	stats := HistoryStatistics{CommitCount: h.Len(), Series: make([]HistoryPoint, 0, h.Len())}
	authors := make(map[string]struct{})
	branchPeaks := make(map[string]int)
	state := NewState()
	snapshots := snapshotBuilder{interval: interval, limit: maxSnapshotEntries}
	var first, last time.Time
	for index, commit := range h.commits {
		if err := state.Apply(ctx, commit); err != nil {
			return nil, HistoryStatistics{}, fmt.Errorf("apply commit %s: %w", commit.Hash, err)
		}
		snapshots.record(index, state)
		stats.Series = append(stats.Series, HistoryPoint{FileCount: state.FileCount(), Size: state.dirs[""].size})
		stats.PeakRootFiles = max(stats.PeakRootFiles, len(state.dirs[""].files))
		for _, change := range commit.Changes {
			if folder, _, nested := strings.Cut(change.File.Path, "/"); nested {
				branchPeaks[folder] = max(branchPeaks[folder], state.dirs[folder].fileCount)
			}
		}
		authors[commit.Author] = struct{}{}
		if index == 0 || commit.AuthoredAt.Before(first) {
			first = commit.AuthoredAt
		}
		if index == 0 || commit.AuthoredAt.After(last) {
			last = commit.AuthoredAt
		}
	}
	stats.RecordedAuthors = len(authors)
	stats.HistorySpanSeconds = last.Unix() - first.Unix()
	branches := make([]TreeBranch, 0, len(branchPeaks))
	for path, count := range branchPeaks {
		branches = append(branches, TreeBranch{Path: path, PeakFiles: count})
	}
	slices.SortFunc(branches, func(a, b TreeBranch) int {
		if a.PeakFiles != b.PeakFiles {
			return b.PeakFiles - a.PeakFiles
		}
		return strings.Compare(a.Path, b.Path)
	})
	stats.TreeBranches = slices.Clone(branches[:min(len(branches), treeBranchLimit)])
	if err := ctx.Err(); err != nil {
		return nil, HistoryStatistics{}, err
	}
	return &History{commits: h.commits, snapshots: snapshots.items}, stats, nil
}
