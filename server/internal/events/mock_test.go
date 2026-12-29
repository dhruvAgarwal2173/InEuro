package events

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"sarvam-hackathon26/server/internal/visitor"
)

// The analytics route against the real table, with made-up visitors on a documentation
// address. Skipped when no database is configured (run with: make mocktest).
func TestMockEventsSayWhichVisitorSentThemUnlessToldNotTo(t *testing.T) {
	url := os.Getenv("API_DATABASE_URL")
	if url == "" {
		t.Skip("no database configured; run with: make mocktest")
	}
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Skip("database not reachable: ", err)
	}
	ctx := context.Background()
	const addr = "203.0.113.211"
	clean := func() error {
		if _, err := pool.Exec(ctx, `DELETE FROM analytics.event WHERE sid LIKE 'mocktest-ev-%'`); err != nil {
			return err
		}
		_, err := pool.Exec(ctx, `DELETE FROM usage.visitor WHERE addr = $1::inet`, addr)
		return err
	}
	if err := clean(); err != nil {
		pool.Close()
		t.Skip("the visitor tables are not there; run: make migrate (", err, ")")
	}
	defer pool.Close()
	defer clean()

	signer, _, _ := visitor.NewSigner("0123456789abcdef0123456789abcdef")
	visitors := &visitor.Service{DB: pool, Signer: signer}
	h := Handler(pool, func(w http.ResponseWriter, r *http.Request, b Batch) visitor.Tag {
		return visitors.Analytics(w, r, b.Client, b.Conn, b.Consent)
	})
	send := func(sid, extra string, headers map[string]string) *httptest.ResponseRecorder {
		body := `{"sid":"` + sid + `","lang":"hi","app":"0.1.0","device":"mobile","conn":"4g",` + extra +
			`"events":[{"name":"page_view","screen":"/hi/","ts":` + strconv.FormatInt(time.Now().UnixMilli(), 10) + `,"props":{}}]}`
		r := httptest.NewRequest(http.MethodPost, "/e", strings.NewReader(body))
		r.RemoteAddr = addr + ":5000"
		r.Header.Set("User-Agent", "Mozilla/5.0 (Linux; Android 14) AppleWebKit/537.36 Chrome/131.0 Mobile Safari/537.36")
		for k, v := range headers {
			r.Header.Set(k, v)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	stored := func(sid string) (n int, visitorID, address, device string) {
		pool.QueryRow(ctx, `SELECT count(*), coalesce(max(visitor), ''), coalesce(max(host(addr)), ''), coalesce(max(device_class), '') FROM analytics.event WHERE sid = $1`, sid).Scan(&n, &visitorID, &address, &device)
		return
	}

	// an ordinary browser: the event carries the visitor, address and device type, and the cookie is set
	w := send("mocktest-ev-1", `"client":{"screen_w":412,"screen_h":915,"viewport_w":412,"viewport_h":780,"memory_gb":4,"tz":"Asia/Kolkata"},`, nil)
	n, id, address, device := stored("mocktest-ev-1")
	if w.Code != 204 || n != 1 || !visitor.ValidID(id) || address != addr || device != "phone" || len(w.Result().Cookies()) != 1 {
		t.Errorf("ordinary browser: status %d, %d events, visitor %q, addr %q, device %q, %d cookies", w.Code, n, id, address, device, len(w.Result().Cookies()))
	}
	if row, _ := visitors.Mine(ctx, id); row == nil || row["screen_w"] != int32(412) || row["timezone"] != "Asia/Kolkata" {
		t.Errorf("what the tracker sent about the device was not kept: %v", row)
	}
	// the page says the visitor did not agree: the event is counted with nobody's name on it
	w = send("mocktest-ev-2", `"consent":false,`, nil)
	if n, id, address, device = stored("mocktest-ev-2"); w.Code != 204 || n != 1 || id != "" || address != "" || device != "" || len(w.Result().Cookies()) != 0 {
		t.Errorf("no consent: status %d, %d events, visitor %q, addr %q, device %q", w.Code, n, id, address, device)
	}
	// Do Not Track / Global Privacy Control: nothing is stored at all
	for i, hdr := range []map[string]string{{"DNT": "1"}, {"Sec-GPC": "1"}} {
		sid := "mocktest-ev-dnt" + string(rune('a'+i))
		w = send(sid, "", hdr)
		if n, _, _, _ = stored(sid); w.Code != 204 || n != 0 || len(w.Result().Cookies()) != 0 {
			t.Errorf("%v: status %d, %d events stored, %d cookies; want nothing", hdr, w.Code, n, len(w.Result().Cookies()))
		}
	}
}
