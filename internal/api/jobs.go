// Package api exposes the analysis engine over HTTP.
package api

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/achxn28/github-repo-timelapse/internal/analysis"
	"github.com/achxn28/github-repo-timelapse/internal/gitstore"
)

const retainedJobs = 4

type jobStatus struct {
	ID         string `json:"jobId"`
	Repository string `json:"repository"`
	Status     string `json:"status"`
	Stage      string `json:"stage"`
	AnalysisID string `json:"analysisId,omitempty"`
	Error      string `json:"error,omitempty"`
}

type result struct {
	branch  string
	history *analysis.History
	stats   analysis.HistoryStatistics
}

type job struct {
	status jobStatus
	result *result
}

type loader func(context.Context, gitstore.Identifier, func(string)) (*result, error)

type service struct {
	ctx     context.Context
	load    loader
	mu      sync.Mutex
	workers sync.WaitGroup
	order   []string
	jobs    map[string]job
}

func loadRepository(ctx context.Context, id gitstore.Identifier, stage func(string), snapshotInterval int) (_ *result, err error) {
	repo, err := gitstore.Clone(ctx, id, gitstore.CloneOptions{})
	if err != nil {
		return nil, fmt.Errorf("clone repository: %w", err)
	}
	defer func() { err = errors.Join(err, repo.Close()) }()

	stage("extracting history and file changes")
	history, err := analysis.FromRepository(ctx, repo)
	if err != nil {
		return nil, fmt.Errorf("extract history: %w", err)
	}
	stage("preparing visualization")
	prepared, stats, err := history.Prepare(ctx, snapshotInterval)
	if err != nil {
		return nil, fmt.Errorf("reconstruct history: %w", err)
	}
	return &result{branch: repo.DefaultBranch(), history: prepared, stats: stats}, nil
}

func (s *service) start(id gitstore.Identifier) (jobStatus, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ctx.Err() != nil {
		return jobStatus{}, false
	}
	for _, entry := range s.jobs {
		if entry.status.Status == "running" {
			return jobStatus{}, false
		}
	}
	if len(s.order) >= retainedJobs {
		delete(s.jobs, s.order[0])
		s.order = s.order[1:]
	}
	status := jobStatus{ID: rand.Text(), Repository: id.String(), Status: "running", Stage: "cloning repository"}
	s.jobs[status.ID] = job{status: status}
	s.order = append(s.order, status.ID)
	s.workers.Go(func() { s.run(id, status.ID) })
	return status, true
}

func (s *service) run(id gitstore.Identifier, key string) {
	ctx, cancel := context.WithTimeout(s.ctx, 5*time.Minute)
	defer cancel()
	data, err := s.load(ctx, id, func(stage string) {
		s.mu.Lock()
		defer s.mu.Unlock()
		entry := s.jobs[key]
		entry.status.Stage = stage
		s.jobs[key] = entry
	})

	s.mu.Lock()
	defer s.mu.Unlock()
	entry := s.jobs[key]
	if err != nil {
		log.Printf("analyze %s: %q", id, err)
		entry.status.Status = "failed"
		entry.status.Error = "Analysis failed while " + entry.status.Stage + ". Check that the repository is public and has a default branch with commits."
		switch {
		case errors.Is(err, gitstore.ErrRepositoryTooLarge):
			entry.status.Error = "The repository exceeds the clone size limit."
		case errors.Is(err, context.DeadlineExceeded):
			entry.status.Error = "The analysis timed out."
		}
	} else {
		entry.status.Status = "complete"
		entry.status.Stage = "ready"
		entry.status.AnalysisID = key
		entry.result = data
	}
	s.jobs[key] = entry
}

func (s *service) get(key string) (job, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, ok := s.jobs[key]
	return entry, ok
}
