package api

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/achxn28/github-repo-timelapse/internal/gitstore"
)

func TestJobBudgetRefillsWithoutBankingBeyondBurst(t *testing.T) {
	budget := newJobBudget(2, 5*time.Second)
	now := time.Unix(100, 0)
	for _, check := range []struct {
		offset time.Duration
		wait   time.Duration
	}{
		{0, 0}, {0, 0}, {time.Second, 4 * time.Second},
		{5 * time.Second, 0}, {7 * time.Second, 3 * time.Second},
		{time.Minute, 0}, {time.Minute, 0}, {time.Minute, 5 * time.Second},
	} {
		if got := budget.take(now.Add(check.offset)); got != check.wait {
			t.Fatalf("at %s got %s, want %s", check.offset, got, check.wait)
		}
	}
}

func TestAnalysisRateLimitReturnsRetryAfter(t *testing.T) {
	handler := newHandler(t.Context(),
		func(context.Context, gitstore.Identifier, loadMode, func(string)) (*result, error) {
			return &result{}, nil
		}, nil)
	handler.service.budget = newJobBudget(1, time.Hour)
	const route = "/repositories/analyze"
	const payload = `{"repository":"owner/repo"}`
	request(t, handler, "POST", route, payload, "application/json", 202)
	handler.Wait()
	res := request(t, handler, "POST", route, payload, "application/json", 429)
	if retry := res.Header().Get("Retry-After"); retry != "3600" ||
		!strings.Contains(res.Body.String(), "Analysis rate limit reached") {
		t.Fatalf("unexpected rate limit response: %s %s", retry, res.Body)
	}
}
