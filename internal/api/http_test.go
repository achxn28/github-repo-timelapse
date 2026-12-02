package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/achxn28/github-repo-timelapse/internal/analysis"
	"github.com/achxn28/github-repo-timelapse/internal/gitstore"
	"github.com/achxn28/github-repo-timelapse/internal/model"
	"github.com/achxn28/github-repo-timelapse/internal/storage"
)

func request(t *testing.T, handler http.Handler, method, path, body, contentType string, want int) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != want {
		t.Fatalf("%s %s returned %d, want %d: %s", method, path, rec.Code, want, rec.Body)
	}
	return rec
}

func decode[T any](t *testing.T, recorder *httptest.ResponseRecorder) T {
	t.Helper()
	var result T
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	return result
}

func TestAnalysisEndpoints(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	unblock := make(chan struct{})
	history := fixtureHistory(t)
	history, stats, err := history.Prepare(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	handler := newHandler(ctx, func(ctx context.Context, id gitstore.Identifier, mode loadMode, stage func(string)) (*result, error) {
		stage("extracting history and file changes")
		select {
		case <-unblock:
			return &result{record: storage.Record{Branch: "trunk"}, history: history, stats: stats}, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}, nil)
	defer func() { cancel(); handler.Wait() }()
	request(t, handler, "GET", "/healthz", "", "", 204)

	const route = "/repositories/analyze"
	const body = `{"repository":"https://github.com/Owner/Repo.git"}`
	request(t, handler, "POST", route, body, "text/plain", 415)
	request(t, handler, "POST", route, `{"repository":"file:///tmp/repo"}`, "application/json", 400)
	request(t, handler, "POST", route, body+body, "application/json", 400)
	request(t, handler, "POST", route, body+strings.Repeat(" ", 4096), "application/json", 413)
	request(t, handler, "POST", route, `{"repository":"owner/repo","savedOnly":true,"refresh":true}`, "application/json", 400)
	rec := request(t, handler, "POST", route, body, "application/json", 202)
	job := decode[jobStatus](t, rec)
	if job.ID == "" || job.Repository != "owner/repo" || job.Status != "running" || rec.Header().Get("Location") != "/jobs/"+job.ID {
		t.Fatalf("unexpected submission: %+v", job)
	}
	request(t, handler, "POST", route, body, "application/json", 429)
	base := "/repositories/" + job.ID
	request(t, handler, "GET", base, "", "", 404)
	close(unblock)
	handler.Wait()
	job = decode[jobStatus](t, request(t, handler, "GET", "/jobs/"+job.ID, "", "", 200))
	if job.AnalysisID != job.ID || job.Status != "complete" {
		t.Fatalf("unexpected completion: %+v", job)
	}
	meta := decode[struct {
		Branch      string
		CommitCount int
	}](t, request(t, handler, "GET", base, "", "", 200))
	if meta.Branch != "trunk" || meta.CommitCount != 2 {
		t.Fatalf("unexpected metadata: %+v", meta)
	}
	page := decode[struct {
		Commits []commitSummary
		Total   int
	}](t, request(t, handler, "GET", base+"/commits?offset=1&limit=1", "", "", 200))
	if page.Total != 2 || len(page.Commits) != 1 || page.Commits[0].Index != 1 {
		t.Fatalf("unexpected page: %+v", page)
	}
	state := decode[struct {
		FileCount  int
		Tree       model.Directory
		Statistics analysis.StateStatistics
	}](t, request(t, handler, "GET", base+"/state/0", "", "", 200))
	if state.FileCount != 1 || state.Tree.Size != 4 || state.Tree.Files[0].Path != "README.md" {
		t.Fatalf("unexpected state: %+v", state)
	}
	if state.Statistics.Changes.Added != 1 || state.Statistics.LanguageBytes["Markdown"] != 4 {
		t.Fatalf("unexpected state statistics: %+v", state.Statistics)
	}
	repositoryStats := decode[analysis.HistoryStatistics](t,
		request(t, handler, "GET", base+"/statistics", "", "", 200))
	if repositoryStats.CommitCount != 2 || repositoryStats.RecordedAuthors != 1 ||
		len(repositoryStats.Series) != 2 || repositoryStats.Series[1].Size != 8 {
		t.Fatalf("unexpected repository statistics: %+v", repositoryStats)
	}
	changes := decode[struct{ Changes []model.Change }](t, request(t, handler, "GET", base+"/commits/1/changes", "", "", 200))
	if len(changes.Changes) != 1 || changes.Changes[0].Kind != model.Modified || changes.Changes[0].File.Size != 8 {
		t.Fatalf("unexpected changes: %+v", changes)
	}
	request(t, handler, "GET", base+"/commits?limit=101", "", "", 400)
	request(t, handler, "GET", base+"/state/-1", "", "", 400)
	request(t, handler, "GET", base+"/state/2", "", "", 404)
	for range cap(handler.service.stateSlots) {
		handler.service.stateSlots <- struct{}{}
	}
	busy := request(t, handler, "GET", base+"/state/0", "", "", 503)
	if busy.Header().Get("Retry-After") != "1" {
		t.Fatal("busy state response is missing Retry-After")
	}
	<-handler.service.stateSlots
	request(t, handler, "GET", base+"/state/0", "", "", 200)
}

func TestRecentRepositoriesReopenSavedOnly(t *testing.T) {
	ctx := t.Context()
	store, err := storage.Open(ctx, filepath.Join(t.TempDir(), "analyses.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	history := fixtureHistory(t)
	tip, err := history.CommitMetadata(history.Len() - 1)
	if err != nil {
		t.Fatal(err)
	}
	checked := time.Unix(200, 0).UTC()
	record := storage.Record{Branch: "trunk", Tip: tip.Hash, CheckedAt: checked}
	if err := store.Save(ctx, "owner/repo", record, history.Commits()); err != nil {
		t.Fatal(err)
	}
	// Neither clone nor remote lookup is supplied. This endpoint only uses SQLite.
	loader := repositoryLoader{store: store, snapshotInterval: 1}
	handler := newHandler(ctx, loader.load, store)
	list := decode[[]storage.Summary](t, request(t, handler, "GET", "/repositories/recent", "", "", 200))
	if len(list) != 1 || list[0].Repository != "owner/repo" || list[0].Branch != "trunk" ||
		list[0].Tip != record.Tip || !list[0].CheckedAt.Equal(checked) {
		t.Fatalf("unexpected recent list: %+v", list)
	}
	shared := New(ctx, store, Options{HideRecent: true})
	hidden := decode[[]storage.Summary](t, request(t, shared, "GET", "/repositories/recent", "", "", 200))
	if hidden == nil || len(hidden) != 0 {
		t.Fatalf("shared instance exposed recent analyses: %+v", hidden)
	}

	open := func(repository string) jobStatus {
		t.Helper()
		response := request(t, handler, "POST", "/repositories/analyze",
			`{"repository":"`+repository+`","savedOnly":true}`, "application/json", 202)
		job := decode[jobStatus](t, response)
		handler.Wait()
		return decode[jobStatus](t, request(t, handler, "GET", "/jobs/"+job.ID, "", "", 200))
	}
	restored := open("owner/repo")
	if restored.Status != "complete" {
		t.Fatalf("saved-only reopen failed: %+v", restored)
	}
	path := "/repositories/" + restored.AnalysisID
	request(t, handler, "GET", path+"/state/1", "", "", 200)
	request(t, handler, "GET", path+"/statistics", "", "", 200)
	missing := open("owner/missing")
	if missing.Status != "failed" || !strings.Contains(missing.Error, "saved analysis is unavailable") {
		t.Fatalf("missing saved analysis response: %+v", missing)
	}
}

func fixtureHistory(t *testing.T) *analysis.History {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("Git CLI is required")
	}
	root := t.TempDir()
	work := filepath.Join(root, "working")
	bare := filepath.Join(root, "fixture.git")
	git := func(args ...string) {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), "git", args...)
		cmd.Dir = root
		cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %q: %v: %s", args, err, out)
		}
	}
	git("init", "--quiet", "--template=", "-b", "trunk", work)
	for _, content := range []string{"one\n", "one\ntwo\n"} {
		if err := os.WriteFile(filepath.Join(work, "README.md"), []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
		git("-C", work, "add", "README.md")
		git("-C", work, "-c", "user.name=Fixture", "-c", "user.email=fixture@example.test", "commit", "--quiet", "-m", "Update")
	}
	git("clone", "--quiet", "--bare", "--template=", work, bare)
	repo, err := gitstore.Open(t.Context(), bare)
	if err != nil {
		t.Fatal(err)
	}
	history, err := analysis.FromRepository(t.Context(), repo)
	if err != nil {
		t.Fatal(err)
	}
	return history
}
