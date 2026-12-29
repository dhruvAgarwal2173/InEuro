package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"sarvam-hackathon26/server/internal/sarvam"
	"sarvam-hackathon26/server/internal/visitor"
)

// The whole API, as main builds it, behind a stand-in for our Cloudflare Worker and with a
// stand-in for Sarvam that only counts how often it is called. No credits are used.
// Skipped when no database is configured (run with: make mocktest).

type standIn struct{ calls atomic.Int64 }

func (s *standIn) Transcribe(context.Context, []byte, string) (sarvam.Transcript, error) {
	s.calls.Add(1)
	return sarvam.Transcript{Text: "hello", LanguageCode: "en-IN"}, nil
}
func (s *standIn) ChatJSON(_ context.Context, _ string, _ []sarvam.Message, _ string, _ json.RawMessage, _ int, out any) error {
	s.calls.Add(1)
	return json.Unmarshal([]byte(`{}`), out)
}
func (s *standIn) Translate(_ context.Context, text, _, _ string) (string, string, error) {
	s.calls.Add(1)
	return text, "en-IN", nil
}
func (s *standIn) Speak(context.Context, string, string) ([]byte, error) {
	s.calls.Add(1)
	return []byte("ID3 not really audio"), nil
}
func (s *standIn) Embed(_ context.Context, in []string) ([][]float32, error) {
	s.calls.Add(1)
	return make([][]float32, len(in)), nil
}

const (
	workerSecret = "0123456789abcdef0123456789abcdef"
	testAdmin    = "mocktest-admin-token"
	testVisitor  = "203.0.113.221" // a documentation address: nobody's
)

func TestMockPaidRoutesStopAtTheBudgetAndFreeRoutesNeverDo(t *testing.T) {
	url := os.Getenv("API_DATABASE_URL")
	if url == "" {
		t.Skip("no database configured; run with: make mocktest")
	}
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Skip("database not reachable: ", err)
	}
	ctx := context.Background()
	clean := func() error {
		if _, err := pool.Exec(ctx, `DELETE FROM usage.ledger WHERE addr = $1::inet`, testVisitor); err != nil {
			return err
		}
		pool.Exec(ctx, `DELETE FROM analytics.event WHERE addr = $1::inet`, testVisitor)
		_, err := pool.Exec(ctx, `DELETE FROM usage.visitor WHERE addr = $1::inet`, testVisitor)
		return err
	}
	if err := clean(); err != nil {
		pool.Close()
		t.Skip("the visitor tables are not there; run: make migrate (", err, ")")
	}
	defer pool.Close()
	defer clean()

	signer, _, _ := visitor.NewSigner(workerSecret)
	lang := &standIn{}
	api, _ := routes(pool, config{adminToken: testAdmin, proxy: visitor.Proxy{Mode: "cloudflare", Secret: workerSecret}, signer: signer, lang: lang})

	var cookie *http.Cookie
	// worker sends a request the way deploy/worker does: with the secret, the visitor's address and the site's path
	worker := func(method, path, body string, headers map[string]string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.RemoteAddr = "172.16.0.1:4000" // Cloudflare's side of the tunnel
		req.Header.Set(visitor.SecretHeader, workerSecret)
		req.Header.Set(visitor.AddrHeader, testVisitor)
		req.Header.Set(visitor.PrefixHeader, "/sarvam/ineuro")
		req.Header.Set("X-Geo-Country", "IN")
		req.Header.Set("User-Agent", "Mozilla/5.0 (Linux; Android 14) AppleWebKit/537.36 Chrome/131.0 Mobile Safari/537.36")
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		if cookie != nil {
			req.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		api.ServeHTTP(w, req)
		for _, c := range w.Result().Cookies() {
			if c.Name == visitor.CookieName {
				cookie = c
			}
		}
		return w
	}

	// the caps as they are set in this database
	var settings map[string]int
	json.Unmarshal(worker(http.MethodGet, "/v1/settings", "", nil).Body.Bytes(), &settings)
	budget := settings["budget_visitor_credits"]
	if budget < 3 || budget > 20 {
		t.Skipf("budget_visitor_credits is %d in this database; this test needs 3 to 20", budget)
	}
	for key := range settings {
		if strings.HasPrefix(key, "price_") || key == "budget_site_daily_credits" || key == "budget_address_daily_credits" || key == "visitor_retention_days" {
			t.Errorf("GET /v1/settings shows a private setting to every browser: %s", key)
		}
	}

	// read-aloud of 900 characters costs 2.7 credits: it is allowed until the next one would pass the budget
	speak := `{"language":"hi-IN","text":"` + strings.Repeat("क", 900) + `"}`
	allowed := 0
	var refusal *httptest.ResponseRecorder
	for i := 0; i < 12; i++ {
		w := worker(http.MethodPost, "/v1/intake/speak", speak, nil)
		if w.Code != http.StatusOK {
			refusal = w
			break
		}
		allowed++
	}
	want := int(float64(budget) / 2.7)
	if refusal == nil || allowed != want || int(lang.calls.Load()) != want {
		t.Fatalf("with a budget of %d credits, %d read-alouds were allowed and Sarvam was called %d times; want %d", budget, allowed, lang.calls.Load(), want)
	}
	var body struct {
		Error struct {
			Code, Scope, Message string
			RetryAt              *string `json:"retry_at"`
		}
	}
	json.Unmarshal(refusal.Body.Bytes(), &body)
	if refusal.Code != http.StatusPaymentRequired || body.Error.Code != "budget_exhausted" || body.Error.Scope != "visitor" || body.Error.RetryAt != nil ||
		!strings.Contains(body.Error.Message, "Typing a product name still works") {
		t.Fatalf("the refusal: %d %s", refusal.Code, refusal.Body)
	}
	if cookie == nil || !cookie.HttpOnly || !cookie.Secure || cookie.Path != "/sarvam/ineuro" || cookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("the visitor cookie: %+v", cookie)
	}

	// Use up exactly what is left: read-aloud is 3,000 micro-credits a character, translation 2,000.
	left := budget*1000 - want*2700 // in thousandths of a credit
	translate := map[int]int{0: 0, 2: 1, 1: 2}[left%3]
	chars := (left - 2*translate) / 3
	if w := worker(http.MethodPost, "/v1/intake/speak", `{"language":"hi-IN","text":"`+strings.Repeat("क", chars)+`"}`, nil); w.Code != http.StatusOK {
		t.Fatalf("a shorter read-aloud that fits what is left: %d %s", w.Code, w.Body)
	}
	paidRequests := want + 1
	if translate > 0 {
		paidRequests++
		if w := worker(http.MethodPost, "/v1/intake/translate", `{"language":"hi-IN","understood":"`+strings.Repeat("a", translate)+`"}`, nil); w.Code != http.StatusOK {
			t.Fatalf("a translation that fits what is left: %d %s", w.Code, w.Body)
		}
	}
	// Nothing is left. Every paid route is now refused before it starts, and Sarvam is not called.
	calls := lang.calls.Load()
	for path, body := range map[string]string{
		"/v1/intake":           `{"text":"we make brass lamps in Moradabad"}`,
		"/v1/intake/translate": `{"language":"hi-IN","understood":"Your business makes brass lamps."}`,
		"/v1/intake/speak":     `{"language":"hi-IN","text":"नमस्ते"}`,
	} {
		if w := worker(http.MethodPost, path, body, nil); w.Code != http.StatusPaymentRequired || !strings.Contains(w.Body.String(), `"budget_exhausted"`) {
			t.Errorf("POST %s with nothing left: %d %s", path, w.Code, strings.TrimSpace(w.Body.String()))
		}
	}
	if w := worker(http.MethodPost, "/v1/intake/voice", strings.Repeat("x", 5000), map[string]string{"Content-Type": "audio/webm"}); w.Code != http.StatusPaymentRequired {
		t.Errorf("POST /v1/intake/voice with nothing left: %d", w.Code)
	}

	// everything that costs nothing still answers for the same visitor
	for path, method := range map[string]string{
		"/healthz": "GET", "/v1/schemes": "GET", "/v1/settings": "GET", "/v1/privacy/me": "GET",
		"/v1/deals/eu/lookup?q=cotton+t-shirts&words=1": "GET", "/v1/deals/eu/lookup?q=xyzzy+qwfp": "GET",
	} {
		if w := worker(method, path, "", nil); w.Code != http.StatusOK {
			t.Errorf("%s %s: %d %s; a free route must never be blocked", method, path, w.Code, strings.TrimSpace(w.Body.String()))
		}
	}
	if w := worker(http.MethodPost, "/v1/plan", `{"stage":"not_exporting","codes":["610910"],"state":"TN"}`, nil); w.Code != http.StatusOK {
		t.Errorf("POST /v1/plan: %d %s", w.Code, strings.TrimSpace(w.Body.String()))
	}
	if w := worker(http.MethodPost, "/e", `{"sid":"mocktest-api","device":"mobile","events":[{"name":"page_view","screen":"/en/","ts":1}]}`, nil); w.Code != http.StatusNoContent {
		t.Errorf("POST /e: %d", w.Code)
	}
	if lang.calls.Load() != calls {
		// "xyzzy qwfp" matches no word, so the lookup wanted its paid meaning-search; the budget skipped it
		t.Errorf("the language service was reached %d times after the budget was used up", lang.calls.Load()-calls)
	}

	// what the visitor is shown about themselves
	var me struct {
		Visitor string
		Budget  struct{ Credits, Used float64 }
		Stored  map[string]any
	}
	json.Unmarshal(worker(http.MethodGet, "/v1/privacy/me", "", nil).Body.Bytes(), &me)
	if !visitor.ValidID(me.Visitor) || me.Budget.Credits != float64(budget) || me.Budget.Used != float64(budget) || me.Stored["addr"] != testVisitor || me.Stored["device_class"] != "phone" || me.Stored["country"] != "IN" {
		t.Errorf("GET /v1/privacy/me: %+v", me)
	}

	// what was written down: the route, the address, the device type and the credits. No words.
	var rows int
	var micro int64
	var route, device string
	pool.QueryRow(ctx, `SELECT count(*), sum(microcredits)::bigint, max(route), min(device_class) FROM usage.ledger WHERE addr = $1::inet AND visitor = $2`, testVisitor, me.Visitor).Scan(&rows, &micro, &route, &device)
	if rows != paidRequests || micro != int64(budget)*1_000_000 || (route != "speak" && route != "translate") || device != "phone" {
		t.Errorf("ledger: %d rows, %d micro-credits, route %q, device %q", rows, micro, route, device)
	}
	var columns string
	pool.QueryRow(ctx, `SELECT string_agg(column_name, ' ' ORDER BY ordinal_position) FROM information_schema.columns WHERE table_schema = 'usage' AND table_name = 'ledger'`).Scan(&columns)
	if columns != "id at day visitor addr addr_key route device_class microcredits" {
		t.Errorf("the ledger's columns are now: %s. A new column means checking docs/PRIVACY-DRAFT.md", columns)
	}

	// a request that did not come through the Worker is refused, whatever address it claims
	direct := httptest.NewRequest(http.MethodPost, "/v1/intake/speak", strings.NewReader(speak))
	direct.Header.Set(visitor.AddrHeader, "198.51.100.77")
	w := httptest.NewRecorder()
	api.ServeHTTP(w, direct)
	if w.Code != http.StatusForbidden {
		t.Errorf("without the Worker's secret: %d, want 403", w.Code)
	}
	// the admin pages: never through the Worker or the tunnel, and by token when called directly
	if w := worker(http.MethodGet, "/admin/budget", "", map[string]string{"Authorization": "Bearer " + testAdmin}); w.Code != http.StatusNotFound {
		t.Errorf("/admin through the proxy: %d, want 404", w.Code)
	}
	admin := func(token string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/admin/budget", nil)
		req.RemoteAddr = "127.0.0.1:4000"
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		api.ServeHTTP(w, req)
		return w
	}
	if w := admin("wrong"); w.Code != http.StatusUnauthorized {
		t.Errorf("/admin with a wrong token: %d", w.Code)
	}
	w = admin(testAdmin)
	var totals struct {
		Caps  map[string]int `json:"caps_in_credits"`
		Spent struct {
			Credits  float64 `json:"credits_used"`
			Requests int     `json:"paid_requests"`
			AtCap    int     `json:"visitors_at_their_cap"`
		}
	}
	json.Unmarshal(w.Body.Bytes(), &totals)
	if w.Code != 200 || totals.Caps["budget_visitor_credits"] != budget || totals.Spent.Credits < float64(budget) || totals.Spent.Requests < paidRequests || totals.Spent.AtCap < 1 {
		t.Errorf("GET /admin/budget: %d %s", w.Code, w.Body)
	}
	if strings.Contains(w.Body.String(), testVisitor) || strings.Contains(w.Body.String(), me.Visitor) {
		t.Errorf("the totals name a visitor: %s", w.Body)
	}
}

// Without a language-service key nothing can be spent, so nobody is identified and nothing is
// counted: the paid routes answer 503 exactly as before.
func TestMockWithoutAKeyNothingChanges(t *testing.T) {
	url := os.Getenv("API_DATABASE_URL")
	if url == "" {
		t.Skip("no database configured; run with: make mocktest")
	}
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Skip("database not reachable: ", err)
	}
	defer pool.Close()
	signer, _, _ := visitor.NewSigner("")
	api, _ := routes(pool, config{adminToken: testAdmin, signer: signer})
	for _, path := range []string{"/v1/intake", "/v1/intake/voice", "/v1/intake/translate", "/v1/intake/speak"} {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{"text":"we make brass lamps"}`))
		req.RemoteAddr = "203.0.113.222:4000"
		w := httptest.NewRecorder()
		api.ServeHTTP(w, req)
		if w.Code != http.StatusServiceUnavailable || !strings.Contains(w.Body.String(), "language service not configured") || len(w.Result().Cookies()) != 0 {
			t.Errorf("%s: %d %q, %d cookies", path, w.Code, strings.TrimSpace(w.Body.String()), len(w.Result().Cookies()))
		}
	}
	var n int
	pool.QueryRow(context.Background(), `SELECT count(*) FROM usage.visitor WHERE addr = '203.0.113.222'`).Scan(&n)
	if n != 0 {
		t.Errorf("a visitor was recorded although nothing could be spent")
	}
}
