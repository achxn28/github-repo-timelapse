package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"net/http"
	"strconv"
	"time"

	"github.com/achxn28/github-repo-timelapse/internal/gitstore"
	"github.com/achxn28/github-repo-timelapse/internal/model"
	"github.com/achxn28/github-repo-timelapse/internal/storage"
)

type Server struct {
	http.Handler
	service *service
}

type Options struct {
	SnapshotInterval int
	HideRecent       bool
}

func New(ctx context.Context, store *storage.Store, options Options) *Server {
	repositories := repositoryLoader{
		store: store, snapshotInterval: options.SnapshotInterval,
		remoteHead: gitstore.RemoteHead, clone: cloneHistory,
	}
	handler := newHandler(ctx, repositories.load, store)
	handler.service.hideRecent = options.HideRecent
	return handler
}

// Wait waits for analyses to clean up after the HTTP server has stopped.
func (s *Server) Wait() {
	s.service.workers.Wait()
}

func newHandler(ctx context.Context, load loader, store *storage.Store) *Server {
	service := &service{
		ctx: ctx, load: load, store: store, jobs: make(map[string]job),
		budget:     newJobBudget(3, 5*time.Second),
		stateSlots: make(chan struct{}, 4),
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /repositories/analyze", service.analyze)
	mux.HandleFunc("GET /repositories/recent", service.recent)
	mux.HandleFunc("GET /jobs/{job_id}", service.status)
	mux.HandleFunc("GET /repositories/{analysis_id}", service.metadata)
	mux.HandleFunc("GET /repositories/{analysis_id}/commits", service.commits)
	mux.HandleFunc("GET /repositories/{analysis_id}/state/{commit_index}", service.state)
	mux.HandleFunc("GET /repositories/{analysis_id}/commits/{commit_index}/changes", service.changes)
	mux.HandleFunc("GET /repositories/{analysis_id}/statistics", service.statistics)
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		mux.ServeHTTP(w, r)
	})
	return &Server{Handler: handler, service: service}
}

func (s *service) analyze(w http.ResponseWriter, r *http.Request) {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeError(w, http.StatusUnsupportedMediaType, "Use a Content-Type of application/json.")
		return
	}
	var request struct {
		Repository string `json:"repository"`
		Refresh    bool   `json:"refresh"`
		SavedOnly  bool   `json:"savedOnly"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeError(w, http.StatusRequestEntityTooLarge, "Request body exceeds 4096 bytes.")
			return
		}
		writeError(w, http.StatusBadRequest, "Provide a JSON object with a repository string.")
		return
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeError(w, http.StatusRequestEntityTooLarge, "Request body exceeds 4096 bytes.")
			return
		}
		writeError(w, http.StatusBadRequest, "Provide exactly one JSON object.")
		return
	}
	id, err := gitstore.ParseIdentifier(request.Repository)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if request.Refresh && request.SavedOnly {
		writeError(w, http.StatusBadRequest, "Choose either refresh or savedOnly.")
		return
	}
	mode := loadOrAnalyze
	if request.Refresh {
		mode = refreshAnalysis
	}
	if request.SavedOnly {
		mode = reopenSaved
	}
	status, retry, message := s.start(id, mode)
	if retry > 0 {
		seconds := (retry + time.Second - 1) / time.Second
		w.Header().Set("Retry-After", strconv.FormatInt(int64(seconds), 10))
		writeError(w, http.StatusTooManyRequests, message)
		return
	}
	w.Header().Set("Location", "/jobs/"+status.ID)
	writeJSON(w, http.StatusAccepted, status)
}

func (s *service) recent(w http.ResponseWriter, r *http.Request) {
	if s.hideRecent {
		writeJSON(w, http.StatusOK, []storage.Summary{})
		return
	}
	const limit = 6
	repositories, err := s.store.Recent(r.Context(), limit)
	if err != nil {
		if r.Context().Err() == nil {
			log.Printf("list recent analyses: %v", err)
			writeError(w, http.StatusInternalServerError, "Could not load recent analyses.")
		}
		return
	}
	writeJSON(w, http.StatusOK, repositories)
}

func (s *service) status(w http.ResponseWriter, r *http.Request) {
	entry, ok := s.get(r.PathValue("job_id"))
	if !ok {
		writeError(w, http.StatusNotFound, "Analysis job was not found.")
		return
	}
	writeJSON(w, http.StatusOK, entry.status)
}

func (s *service) completed(w http.ResponseWriter, r *http.Request) (job, bool) {
	entry, ok := s.get(r.PathValue("analysis_id"))
	if !ok || entry.result == nil {
		writeError(w, http.StatusNotFound, "Completed analysis was not found.")
		return job{}, false
	}
	return entry, true
}

func (s *service) metadata(w http.ResponseWriter, r *http.Request) {
	entry, ok := s.completed(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"analysisId": entry.status.AnalysisID, "repository": entry.status.Repository,
		"branch": entry.result.record.Branch, "commitCount": entry.result.history.Len(),
		"tip": entry.result.record.Tip, "checkedAt": entry.result.record.CheckedAt,
	})
}

type commitSummary struct {
	Index      int       `json:"index"`
	Hash       string    `json:"hash"`
	ParentHash string    `json:"parentHash"`
	Author     string    `json:"author"`
	AuthoredAt time.Time `json:"authoredAt"`
	Message    string    `json:"message"`
}

func summary(index int, commit model.Commit) commitSummary {
	return commitSummary{
		Index: index, Hash: commit.Hash, ParentHash: commit.ParentHash,
		Author: commit.Author, AuthoredAt: commit.AuthoredAt, Message: commit.Message,
	}
}

func queryInt(r *http.Request, key string, fallback int) (int, error) {
	values, present := r.URL.Query()[key]
	if !present {
		return fallback, nil
	}
	if len(values) != 1 {
		return 0, errors.New("duplicate query parameter")
	}
	return strconv.Atoi(values[0])
}

func (s *service) commits(w http.ResponseWriter, r *http.Request) {
	entry, ok := s.completed(w, r)
	if !ok {
		return
	}
	offset, offsetErr := queryInt(r, "offset", 0)
	limit, limitErr := queryInt(r, "limit", 25)
	if offsetErr != nil || limitErr != nil || offset < 0 || limit < 1 || limit > 100 {
		writeError(w, http.StatusBadRequest, "Use a nonnegative offset and a limit between 1 and 100.")
		return
	}
	history := entry.result.history
	items := make([]commitSummary, 0, limit)
	for i := offset; i < history.Len() && len(items) < limit; i++ {
		commit, err := history.CommitMetadata(i)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Could not load commit metadata.")
			return
		}
		items = append(items, summary(i, commit))
	}
	writeJSON(w, http.StatusOK, map[string]any{"commits": items, "offset": offset, "total": history.Len()})
}

func commitIndex(w http.ResponseWriter, r *http.Request, length int) (int, bool) {
	index, err := strconv.Atoi(r.PathValue("commit_index"))
	if err != nil || index < 0 {
		writeError(w, http.StatusBadRequest, "Commit index must be a nonnegative integer.")
		return 0, false
	}
	if index >= length {
		writeError(w, http.StatusNotFound, "Commit index is outside this history.")
		return 0, false
	}
	return index, true
}

func (s *service) state(w http.ResponseWriter, r *http.Request) {
	entry, ok := s.completed(w, r)
	if !ok {
		return
	}
	index, ok := commitIndex(w, r, entry.result.history.Len())
	if !ok {
		return
	}
	select {
	case s.stateSlots <- struct{}{}:
		defer func() { <-s.stateSlots }()
	default:
		w.Header().Set("Retry-After", "1")
		writeError(w, http.StatusServiceUnavailable, "All state reconstruction slots are busy. Try again shortly.")
		return
	}
	state, err := entry.result.history.StateAt(r.Context(), index)
	if err != nil {
		if r.Context().Err() == nil {
			writeError(w, http.StatusUnprocessableEntity, "Could not reconstruct this commit within the analysis limits.")
		}
		return
	}
	commit, err := entry.result.history.CommitMetadata(index)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Could not load commit metadata.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"index": index, "fileCount": state.FileCount(), "tree": state.Tree(),
		"commit": summary(index, commit), "statistics": state.Statistics(),
	})
}

func (s *service) statistics(w http.ResponseWriter, r *http.Request) {
	entry, ok := s.completed(w, r)
	if ok {
		writeJSON(w, http.StatusOK, entry.result.stats)
	}
}

func (s *service) changes(w http.ResponseWriter, r *http.Request) {
	entry, ok := s.completed(w, r)
	if !ok {
		return
	}
	index, ok := commitIndex(w, r, entry.result.history.Len())
	if !ok {
		return
	}
	commit, err := entry.result.history.Commit(index)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Could not load commit changes.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"commit": summary(index, commit), "changes": commit.Changes})
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}
