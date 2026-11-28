package analysis

import (
	"context"
	"fmt"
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
}

// Statistics validates the deltas in one sequential pass and records one point
// per commit. The span uses the earliest and latest recorded author dates.
func (h *History) Statistics(ctx context.Context) (HistoryStatistics, error) {
	stats := HistoryStatistics{CommitCount: h.Len(), Series: make([]HistoryPoint, 0, h.Len())}
	authors := make(map[string]struct{})
	state := NewState()
	var first, last time.Time
	for index, commit := range h.commits {
		if err := state.Apply(ctx, commit); err != nil {
			return HistoryStatistics{}, fmt.Errorf("apply commit %s: %w", commit.Hash, err)
		}
		stats.Series = append(stats.Series, HistoryPoint{FileCount: state.FileCount(), Size: state.dirs[""].size})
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
	return stats, nil
}
