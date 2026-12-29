package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"sarvam-hackathon26/server/internal/catalog"
)

// With words=1 the paid meaning-search is never reached, even for a phrase no word matches.
// Without the switch it is the last resort. (Skipped without a database; run with: make mocktest.)
func TestMockLookupWithWordsOnlyNeverEmbeds(t *testing.T) {
	url := os.Getenv("API_DATABASE_URL")
	if url == "" {
		t.Skip("no database configured; run with: make mocktest")
	}
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Skip("database not reachable: ", err)
	}
	defer pool.Close()
	var loaded int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM catalog.deal_tariff WHERE deal='eu'`).Scan(&loaded); err != nil || loaded == 0 {
		t.Skip("the EU tariff schedule is not loaded: make deal-tariff")
	}
	calls := 0
	embed := func(context.Context, string) ([]float32, error) {
		calls++
		return nil, nil // the stand-in finds nothing; what matters is whether it was asked
	}
	r := chi.NewRouter()
	r.Get("/v1/deals/{deal}/lookup", dealLookup(pool, func(context.Context) []catalog.Alias { return nil }, embed))
	ask := func(path string) catalog.DealLookupResult {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		var res catalog.DealLookupResult
		if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &res) != nil {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body)
		}
		return res
	}
	if res := ask("/v1/deals/eu/lookup?q=xyzzy+qwfp&words=1"); calls != 0 || res.By != "none" || len(res.Products) != 0 {
		t.Errorf("words=1: the meaning-search was called %d times; answer %+v", calls, res)
	}
	if res := ask("/v1/deals/eu/lookup?q=cotton+t-shirts&words=1"); calls != 0 || res.By == "meaning" || len(res.Products) == 0 || res.Products[0].HS6 != "610910" {
		t.Errorf("words=1 still finds products by their words: %d calls, %+v", calls, res.By)
	}
	if ask("/v1/deals/eu/lookup?q=xyzzy+qwfp"); calls != 1 {
		t.Errorf("without the switch the meaning-search is the last resort: called %d times", calls)
	}
}

func TestRateLimitRefusesTheRequestAfterTheLastAllowed(t *testing.T) {
	h := rateLimit(60, time.Minute)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	hit := func(addr string) int {
		req := httptest.NewRequest(http.MethodPost, "/v1/plan", nil)
		req.RemoteAddr = addr
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		return w.Code
	}
	for i := 1; i <= 60; i++ {
		if code := hit("203.0.113.7:4000"); code != http.StatusNoContent {
			t.Fatalf("request %d: %d", i, code)
		}
	}
	if code := hit("203.0.113.7:4001"); code != http.StatusTooManyRequests {
		t.Errorf("request 61: %d, want 429", code)
	}
	if code := hit("203.0.113.8:4000"); code != http.StatusNoContent {
		t.Errorf("another address is not affected: %d", code)
	}
}
