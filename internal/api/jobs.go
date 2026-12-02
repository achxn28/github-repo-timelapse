// Package api exposes the analysis engine over HTTP.
package api

import (
	"context"
	"crypto/rand"
	"errors"
	"log"
	"sync"
	"time"

	"github.com/achxn28/github-repo-timelapse/internal/analysis"
	"github.com/achxn28/github-repo-timelapse/internal/gitstore"
	"github.com/achxn28/github-repo-timelapse/internal/storage"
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
	record  storage.Record
	history *analysis.History
	stats   analysis.HistoryStatistics
}

type job struct {
	status jobStatus
	result *result
}

type loader func(context.Context, gitstore.Identifier, loadMode, func(string)) (*result, error)

type service struct {
	ctx        context.Context
	load       loader
	store      *storage.Store
	mu         sync.Mutex
	workers    sync.WaitGroup
	order      []string
	jobs       map[string]job
	budget     jobBudget
	stateSlots chan struct{}
	hideRecent bool
}

func (s *service) start(id gitstore.Identifier, mode loadMode) (jobStatus, time.Duration, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ctx.Err() != nil {
		return jobStatus{}, 2 * time.Second, "The analysis server is shutting down."
	}
	for _, entry := range s.jobs {
		if entry.status.Status == "running" {
			return jobStatus{}, 2 * time.Second, "An analysis is already running. Try again shortly."
		}
	}
	if wait := s.budget.take(time.Now()); wait > 0 {
		return jobStatus{}, wait, "Analysis rate limit reached. Try again in a few seconds."
	}
	if len(s.order) >= retainedJobs {
		protected := ""
		if mode == refreshAnalysis {
			for _, key := range s.order {
				entry := s.jobs[key]
				if entry.result != nil && entry.status.Repository == id.String() {
					protected = key
				}
			}
		}
		for i, key := range s.order {
			if key != protected {
				delete(s.jobs, key)
				s.order = append(s.order[:i], s.order[i+1:]...)
				break
			}
		}
	}
	status := jobStatus{ID: rand.Text(), Repository: id.String(), Status: "running", Stage: "looking for saved analysis"}
	s.jobs[status.ID] = job{status: status}
	s.order = append(s.order, status.ID)
	s.workers.Go(func() { s.run(id, mode, status.ID) })
	return status, 0, ""
}

func (s *service) run(id gitstore.Identifier, mode loadMode, key string) {
	ctx, cancel := context.WithTimeout(s.ctx, 5*time.Minute)
	defer cancel()
	data, err := s.load(ctx, id, mode, func(stage string) {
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
		entry.status.Error = "Analysis failed while " + entry.status.Stage + "."
		switch {
		case errors.Is(err, gitstore.ErrRepositoryTooLarge):
			entry.status.Error = "The repository exceeds the clone size limit."
		case errors.Is(err, context.DeadlineExceeded):
			entry.status.Error = "The analysis timed out."
		case errors.Is(err, errSavedUnavailable):
			entry.status.Error = "The saved analysis is unavailable. Submit the repository to analyze it again."
		case entry.status.Stage == "cloning repository", entry.status.Stage == "checking the default branch on GitHub":
			entry.status.Error += " Check your connection and that the repository is public."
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
