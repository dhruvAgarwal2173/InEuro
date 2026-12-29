package visitor

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// These run against the real tables (usage.visitor, usage.ledger, analytics.event) with
// made-up visitors on documentation addresses, and remove what they wrote.
// They are skipped when no database is configured (run them with: make mocktest).

const testAddr, testAddr2 = "203.0.113.201", "203.0.113.202"

func visitorDB(t *testing.T) *pgxpool.Pool {
	url := os.Getenv("API_DATABASE_URL")
	if url == "" {
		t.Skip("no database configured; run with: make mocktest")
	}
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Skip("database not reachable: ", err)
	}
	clean := func() error {
		for _, sql := range []string{
			`DELETE FROM usage.visitor WHERE addr IN ($1::inet, $2::inet)`,
			`DELETE FROM analytics.event WHERE sid = 'mocktest-visitor'`,
			`DELETE FROM usage.ledger WHERE route = 'mocktest'`,
		} {
			args := []any{}
			if strings.Contains(sql, "$1") {
				args = []any{testAddr, testAddr2}
			}
			if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
				return err
			}
		}
		return nil
	}
	if err := clean(); err != nil {
		pool.Close()
		t.Skip("the visitor tables are not there; run: make migrate (", err, ")")
	}
	t.Cleanup(func() { clean(); pool.Close() })
	return pool
}

func from(addr string, headers map[string]string) *http.Request {
	r := httptest.NewRequest(http.MethodPost, "/e", nil)
	r.RemoteAddr = addr + ":5000"
	r.Header.Set("User-Agent", "Mozilla/5.0 (Linux; Android 14; SM-A156E) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Mobile Safari/537.36")
	r.Header.Set("Accept-Language", "hi-IN,hi;q=0.9,en;q=0.8")
	for k, v := range headers {
		r.Header.Set(k, v)
	}
	return r
}

func TestMockAVisitorIsRecordedExportedAndDeleted(t *testing.T) {
	pool := visitorDB(t)
	ctx := context.Background()
	signer, _, _ := NewSigner(secret)
	forgot := 0
	s := &Service{DB: pool, Signer: signer, Changed: func() { forgot++ }}

	// first seen through the tracker, which sends what only the browser knows
	rec := httptest.NewRecorder()
	tag := s.Analytics(rec, from(testAddr, nil), &Hints{ScreenW: 412, ScreenH: 915, ViewportW: 412, ViewportH: 780, MemoryGB: 4, TZ: "Asia/Kolkata"}, "4g", nil)
	if tag.Visitor == "" {
		t.Fatal("no visitor id")
	}
	row, err := s.Mine(ctx, tag.Visitor)
	if err != nil || row == nil {
		t.Fatal(err, row)
	}
	if row["addr"] != testAddr || row["device_class"] != "phone" || row["os"] != "Android" || row["browser"] != "Chrome" || row["accept_language"] != "hi-IN,hi;q=0.9,en;q=0.8" ||
		row["screen_w"] != int32(412) || row["viewport_h"] != int32(780) || row["device_memory"] != float32(4) || row["conn"] != "4g" || row["timezone"] != "Asia/Kolkata" || row["no_track"] != false {
		t.Errorf("stored: %v", row)
	}
	if ua, _ := row["user_agent"].(string); !strings.Contains(ua, "SM-A156E") {
		t.Errorf("user agent: %q", ua)
	}
	// seen again on a paid route from another address: the latest address replaces the old one, the screen is kept
	req := from(testAddr2, nil)
	req.AddCookie(rec.Result().Cookies()[0])
	if again := s.Paid(httptest.NewRecorder(), req); again.Visitor != tag.Visitor {
		t.Fatalf("the cookie was not recognised")
	}
	row, _ = s.Mine(ctx, tag.Visitor)
	if row["addr"] != testAddr2 || row["screen_w"] != int32(412) || row["timezone"] != "Asia/Kolkata" {
		t.Errorf("after a second visit: %v", row)
	}
	// the browser now asks not to be tracked: the description is emptied, the id and address stay for the budget
	req = from(testAddr2, map[string]string{"Sec-GPC": "1"})
	req.AddCookie(rec.Result().Cookies()[0])
	s.Paid(httptest.NewRecorder(), req)
	row, _ = s.Mine(ctx, tag.Visitor)
	if row["addr"] != testAddr2 || row["no_track"] != true || row["user_agent"] != "" || row["device_class"] != "" || row["accept_language"] != "" || row["screen_w"] != nil || row["timezone"] != "" {
		t.Errorf("after Global Privacy Control: %v", row)
	}

	// an event and a ledger row for the same visitor, then the administrator's export and delete
	if _, err := pool.Exec(ctx, `INSERT INTO analytics.event (sid, name, ts, visitor, addr, device_class) VALUES ('mocktest-visitor', 'page_view', now(), $1, $2::inet, 'phone')`, tag.Visitor, testAddr2); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO usage.ledger (day, visitor, addr, addr_key, route, microcredits) VALUES (current_date, $1, $2::inet, host($2::inet), 'mocktest', 1234)`, tag.Visitor, testAddr2); err != nil {
		t.Fatal(err)
	}
	admin := chi.NewRouter()
	s.AdminRoutes(admin)
	call := func(method, path string) (int, map[string]any) {
		w := httptest.NewRecorder()
		admin.ServeHTTP(w, httptest.NewRequest(method, path, nil))
		var out map[string]any
		json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}
	for _, by := range []string{"visitor=" + tag.Visitor, "addr=" + testAddr2} {
		code, out := call(http.MethodGet, "/visitors/export?"+by)
		v, _ := out["visitors"].([]any)
		e, _ := out["analytics_events"].([]any)
		l, _ := out["spending"].([]any)
		if code != 200 || len(v) != 1 || len(e) != 1 || len(l) != 1 {
			t.Errorf("export by %s: %d, %d visitors, %d events, %d ledger rows", by, code, len(v), len(e), len(l))
		}
	}
	if code, _ := call(http.MethodGet, "/visitors/export"); code != 400 {
		t.Errorf("an export must say whose: %d", code)
	}
	if code, _ := call(http.MethodDelete, "/visitors?visitor=not-an-id"); code != 400 {
		t.Errorf("a malformed id: %d", code)
	}
	code, out := call(http.MethodDelete, "/visitors?addr="+testAddr2)
	if code != 200 || out["visitors_deleted"] != 1.0 || out["analytics_events_deleted"] != 1.0 || out["ledger_rows_blanked"] != 1.0 || forgot != 1 {
		t.Errorf("delete: %d %v (budget told %d times)", code, out, forgot)
	}
	if row, _ := s.Mine(ctx, tag.Visitor); row != nil {
		t.Errorf("the visitor is still there: %v", row)
	}
	var micro int64
	var named bool
	pool.QueryRow(ctx, `SELECT microcredits, visitor IS NOT NULL OR addr IS NOT NULL OR addr_key IS NOT NULL FROM usage.ledger WHERE route = 'mocktest'`).Scan(&micro, &named)
	if micro != 1234 || named {
		t.Errorf("the ledger row should keep its credits and lose its name: %d, named=%v", micro, named)
	}
}

func TestMockOldVisitorDataIsRemovedAfterTheRetentionPeriod(t *testing.T) {
	pool := visitorDB(t)
	ctx := context.Background()
	signer, _, _ := NewSigner(secret)
	s := &Service{DB: pool, Signer: signer} // retention: the default, 90 days

	old := s.Paid(httptest.NewRecorder(), from(testAddr, nil)).Visitor
	recent := s.Paid(httptest.NewRecorder(), from(testAddr2, nil)).Visitor
	must := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	must(`UPDATE usage.visitor SET last_seen = now() - interval '91 days' WHERE id = $1`, old)
	must(`UPDATE usage.visitor SET last_seen = now() - interval '89 days' WHERE id = $1`, recent)
	for _, v := range []struct {
		id, addr, age string
	}{{old, testAddr, "91 days"}, {recent, testAddr2, "89 days"}} {
		must(`INSERT INTO analytics.event (sid, name, screen, ts, received_at, visitor, addr, device_class, country) VALUES ('mocktest-visitor', 'page_view', '/en/', now(), now() - $3::interval, $1, $2::inet, 'phone', 'IN')`, v.id, v.addr, v.age)
		must(`INSERT INTO usage.ledger (at, day, visitor, addr, addr_key, route, device_class, microcredits) VALUES (now() - $3::interval, (now() - $3::interval)::date, $1, $2::inet, host($2::inet), 'mocktest', 'phone', 500)`, v.id, v.addr, v.age)
	}
	p, err := s.Purge(ctx)
	if err != nil || p.Days != 90 || p.Visitors < 1 || p.Events < 1 || p.Ledger < 1 {
		t.Fatalf("purge: %+v %v", p, err)
	}
	if row, _ := s.Mine(ctx, old); row != nil {
		t.Errorf("a visitor not seen for 91 days is still stored")
	}
	if row, _ := s.Mine(ctx, recent); row == nil {
		t.Errorf("a visitor seen 89 days ago was removed")
	}
	// the old event and ledger row stay as counts, with nobody's name on them
	var events, named, device int
	pool.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE visitor IS NOT NULL OR addr IS NOT NULL), count(*) FILTER (WHERE device_class = 'phone' AND country = 'IN')
		FROM analytics.event WHERE sid = 'mocktest-visitor'`).Scan(&events, &named, &device)
	if events != 2 || named != 1 || device != 2 {
		t.Errorf("events: %d kept, %d still named, %d with their device type; want 2, 1, 2", events, named, device)
	}
	var rows, stillNamed int
	var micro int64
	pool.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE visitor IS NOT NULL OR addr IS NOT NULL OR addr_key IS NOT NULL), sum(microcredits)::bigint FROM usage.ledger WHERE route = 'mocktest'`).Scan(&rows, &stillNamed, &micro)
	if rows != 2 || stillNamed != 1 || micro != 1000 {
		t.Errorf("ledger: %d rows, %d still named, %d micro-credits; want 2, 1, 1000", rows, stillNamed, micro)
	}
}
