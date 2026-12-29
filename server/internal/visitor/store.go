package visitor

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/netip"
	"regexp"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"sarvam-hackathon26/server/internal/settings"
)

// Setting keys owned by this package.
const (
	KeyRetentionDays = "visitor_retention_days"
	KeyAnalyticsData = "analytics_visitor_data"
)

func init() {
	settings.Register(
		settings.Setting{
			Key:     KeyRetentionDays,
			About:   "Privacy: how many days a visitor's address, cookie id and device description are kept. After that the visitor's record is deleted and the address and cookie id are blanked on analytics events and on the spending ledger; the counts stay. The visitor cookie lasts the same number of days.",
			Default: 90, Min: 1, Max: 400, Private: true,
		},
		settings.Setting{
			Key:     KeyAnalyticsData,
			About:   "Privacy: whether analytics events say who sent them (cookie id, address, device type, country). 1: yes, unless the page says the visitor did not agree. 2: only when the page says the visitor agreed (use this once the site asks for consent). 0: never; events are stored with none of it, as before. The spending budget uses the cookie and the address whatever this says.",
			Default: 1, Min: 1, Max: 2, Off: true,
		},
	)
}

// DB is the part of the database pool this package uses.
type DB interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// Service identifies visitors and keeps their record.
type Service struct {
	DB       DB
	Signer   *Signer
	Settings func(context.Context) map[string]int
	// Changed is called after an administrator deletes data, so totals held in memory are read again.
	Changed func()
}

func (s *Service) setting(ctx context.Context, key string, def int) int {
	if s.Settings != nil {
		if v, ok := s.Settings(ctx)[key]; ok {
			return v
		}
	}
	return def
}

// MayDescribe reports whether the browser allows itself to be described. A browser that sends
// "Do Not Track" or "Global Privacy Control" is counted for the budget and nothing more.
func MayDescribe(r *http.Request) bool {
	return r.Header.Get("Sec-GPC") != "1" && r.Header.Get("DNT") != "1"
}

// Identify returns the visitor id in the request's cookie. Without a cookie we signed, and with
// issue set, it makes a new id and sets the cookie; otherwise it returns "".
// The cookie is HttpOnly (page scripts cannot read it), SameSite=Lax, limited to the site's own
// path, and Secure whenever the visitor's connection is https.
func (s *Service) Identify(w http.ResponseWriter, r *http.Request, issue bool) string {
	if c, err := r.Cookie(CookieName); err == nil {
		if id, ok := s.Signer.Verify(c.Value); ok {
			return id
		}
	}
	if !issue {
		return ""
	}
	id, value, err := s.Signer.New()
	if err != nil {
		return ""
	}
	client := ClientOf(r)
	path := client.Prefix
	if path == "" {
		path = "/"
	}
	http.SetCookie(w, &http.Cookie{
		Name: CookieName, Value: value, Path: path,
		MaxAge:   s.setting(r.Context(), KeyRetentionDays, 90) * 24 * 3600,
		HttpOnly: true, Secure: client.Secure, SameSite: http.SameSiteLaxMode,
	})
	return id
}

// Hints are the few facts about the device that only the browser knows. The website's tracker
// sends them with its events (see docs/DEPLOY.md, "What the tracker sends"). Anything out of
// range is dropped.
type Hints struct {
	ScreenW   int     `json:"screen_w"`   // screen.width, CSS pixels
	ScreenH   int     `json:"screen_h"`   // screen.height
	ViewportW int     `json:"viewport_w"` // innerWidth
	ViewportH int     `json:"viewport_h"` // innerHeight
	MemoryGB  float64 `json:"memory_gb"`  // navigator.deviceMemory: 0.25, 0.5, 1, 2, 4 or 8
	TZ        string  `json:"tz"`         // Intl.DateTimeFormat().resolvedOptions().timeZone, e.g. "Asia/Kolkata"
}

var reTZ = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_+-]{0,20}(/[A-Za-z0-9_+-]{1,24}){0,2}$`)
var conns = map[string]bool{"slow-2g": true, "2g": true, "3g": true, "4g": true}

func pixels(n int) any {
	if n < 1 || n > 20000 {
		return nil
	}
	return n
}

// Seen records that a visitor made a request: first and last time, address, and the latest
// description of the device. hints and conn come from the website's tracker and may be empty.
// A failure is logged without any of the data and never stops the request.
func (s *Service) Seen(ctx context.Context, id string, r *http.Request, hints *Hints, conn string) {
	if id == "" || s.DB == nil {
		return
	}
	c := ClientOf(r)
	var addr any
	if c.Addr.IsValid() {
		addr = c.Addr
	}
	describe := MayDescribe(r)
	args := []any{id, addr, !describe, "", "", "", "", "", "", "", "", nil, "", nil, nil, nil, nil, nil, "", ""}
	if describe {
		d := ParseUA(r.UserAgent())
		args[3], args[4], args[5], args[6] = clip(strings.ToValidUTF8(r.UserAgent(), ""), 300), d.Class, d.OS, d.Browser
		args[7] = clip(strings.ToValidUTF8(r.Header.Get("Accept-Language"), ""), 100)
		args[8], args[9], args[10], args[12] = c.Geo.Country, c.Geo.Region, c.Geo.City, c.Geo.Network
		if c.Geo.ASN > 0 {
			args[11] = c.Geo.ASN
		}
		if hints != nil {
			args[13], args[14], args[15], args[16] = pixels(hints.ScreenW), pixels(hints.ScreenH), pixels(hints.ViewportW), pixels(hints.ViewportH)
			if hints.MemoryGB >= 0.25 && hints.MemoryGB <= 64 {
				args[17] = hints.MemoryGB
			}
			if reTZ.MatchString(hints.TZ) {
				args[19] = hints.TZ
			}
		}
		if conns[conn] {
			args[18] = conn
		}
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	// What only the tracker knows (screen, memory, connection, time zone) is kept from the last
	// time it was sent; everything else is replaced by what this request says. A browser that
	// now asks not to be tracked has its description emptied.
	_, err := s.DB.Exec(ctx, `
INSERT INTO usage.visitor AS v (id, addr, no_track, user_agent, device_class, os, browser, accept_language,
  country, region, city, asn, network, screen_w, screen_h, viewport_w, viewport_h, device_memory, conn, timezone)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20)
ON CONFLICT (id) DO UPDATE SET
  last_seen = now(), addr = EXCLUDED.addr, no_track = EXCLUDED.no_track,
  user_agent = EXCLUDED.user_agent, device_class = EXCLUDED.device_class, os = EXCLUDED.os, browser = EXCLUDED.browser,
  accept_language = EXCLUDED.accept_language,
  country = EXCLUDED.country, region = EXCLUDED.region, city = EXCLUDED.city, asn = EXCLUDED.asn, network = EXCLUDED.network,
  screen_w      = CASE WHEN EXCLUDED.no_track THEN NULL ELSE coalesce(EXCLUDED.screen_w, v.screen_w) END,
  screen_h      = CASE WHEN EXCLUDED.no_track THEN NULL ELSE coalesce(EXCLUDED.screen_h, v.screen_h) END,
  viewport_w    = CASE WHEN EXCLUDED.no_track THEN NULL ELSE coalesce(EXCLUDED.viewport_w, v.viewport_w) END,
  viewport_h    = CASE WHEN EXCLUDED.no_track THEN NULL ELSE coalesce(EXCLUDED.viewport_h, v.viewport_h) END,
  device_memory = CASE WHEN EXCLUDED.no_track THEN NULL ELSE coalesce(EXCLUDED.device_memory, v.device_memory) END,
  conn          = CASE WHEN EXCLUDED.no_track THEN '' ELSE coalesce(nullif(EXCLUDED.conn, ''), v.conn) END,
  timezone      = CASE WHEN EXCLUDED.no_track THEN '' ELSE coalesce(nullif(EXCLUDED.timezone, ''), v.timezone) END`,
		args...)
	if err != nil {
		slog.Warn("visitor: could not record a visit", "why", Why(err))
	}
}

// Why describes a database error without any of the values that were being stored
// (PostgreSQL's own message can quote them).
func Why(err error) string {
	var pg *pgconn.PgError
	switch {
	case err == nil:
		return ""
	case errors.As(err, &pg):
		return "database error " + pg.Code
	case errors.Is(err, context.DeadlineExceeded):
		return "timed out"
	case errors.Is(err, context.Canceled):
		return "cancelled"
	}
	return "database unreachable"
}

// Tag is what is written beside an analytics event or a ledger row.
type Tag struct {
	Visitor string
	Addr    netip.Addr
	Device  string // phone, tablet, desktop, bot, unknown; "" when the browser asked not to be described
	Country string
}

// Paid identifies the visitor on a route that spends credits and records the visit. A cookie is
// always issued here: the budget cannot work without one, whatever the browser's tracking signals say.
func (s *Service) Paid(w http.ResponseWriter, r *http.Request) Tag {
	t := s.tag(r)
	t.Visitor = s.Identify(w, r, true)
	s.Seen(r.Context(), t.Visitor, r, nil, "")
	return t
}

// Known describes the request for the ledger without issuing a cookie or recording a visit:
// for routes that are free except in a rare case (the product lookup).
func (s *Service) Known(r *http.Request) Tag {
	t := s.tag(r)
	t.Visitor = s.Identify(nil, r, false)
	return t
}

// Analytics identifies the visitor for a batch of analytics events and records the visit.
// consent is what the page says the visitor chose: nil when it does not say.
//
// It returns an empty Tag, sets no cookie and stores nothing about the visitor when the page
// says the visitor did not agree; when the administrator has switched this off
// (analytics_visitor_data = 0); or when the setting asks for agreement (2) and the page did
// not say the visitor agreed. The caller has already dropped the whole batch for a browser
// that sends Do Not Track or Global Privacy Control.
func (s *Service) Analytics(w http.ResponseWriter, r *http.Request, hints *Hints, conn string, consent *bool) Tag {
	mode := s.setting(r.Context(), KeyAnalyticsData, 1)
	agreed, refused := consent != nil && *consent, consent != nil && !*consent
	if mode == 0 || refused || (mode == 2 && !agreed) || !MayDescribe(r) {
		return Tag{}
	}
	t := s.tag(r)
	t.Visitor = s.Identify(w, r, true)
	s.Seen(r.Context(), t.Visitor, r, hints, conn)
	return t
}

func (s *Service) tag(r *http.Request) Tag {
	c := ClientOf(r)
	t := Tag{Addr: c.Addr}
	if MayDescribe(r) {
		t.Device, t.Country = ParseUA(r.UserAgent()).Class, c.Geo.Country
	}
	return t
}

// Purged counts what one retention run removed.
type Purged struct {
	Visitors int64 `json:"visitors_deleted"`
	Events   int64 `json:"events_blanked"`
	Ledger   int64 `json:"ledger_rows_blanked"`
	Days     int   `json:"retention_days"`
}

// Purge applies the retention period: a visitor not seen for that many days is deleted, and
// the cookie id and address are blanked on analytics events and ledger rows that old. What is
// left (event names, screens, device type, country, credits per day and route) names nobody.
func (s *Service) Purge(ctx context.Context) (Purged, error) {
	p := Purged{Days: s.setting(ctx, KeyRetentionDays, 90)}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	for _, step := range []struct {
		n   *int64
		sql string
	}{
		{&p.Visitors, `DELETE FROM usage.visitor WHERE last_seen < now() - make_interval(days => $1)`},
		{&p.Events, `UPDATE analytics.event SET visitor = NULL, addr = NULL
			WHERE received_at < now() - make_interval(days => $1) AND (visitor IS NOT NULL OR addr IS NOT NULL)`},
		{&p.Ledger, `UPDATE usage.ledger SET visitor = NULL, addr = NULL, addr_key = NULL
			WHERE at < now() - make_interval(days => $1) AND (visitor IS NOT NULL OR addr IS NOT NULL OR addr_key IS NOT NULL)`},
	} {
		tag, err := s.DB.Exec(ctx, step.sql, p.Days)
		if err != nil {
			return p, err
		}
		*step.n = tag.RowsAffected()
	}
	if s.Changed != nil && p.Ledger > 0 {
		s.Changed()
	}
	return p, nil
}

// RunPurge applies the retention period shortly after start and then every six hours, until ctx ends.
func (s *Service) RunPurge(ctx context.Context) {
	wait := time.NewTimer(time.Minute)
	defer wait.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-wait.C:
		}
		if p, err := s.Purge(ctx); err != nil {
			slog.Warn("retention: could not remove old visitor data; it is tried again in six hours", "why", Why(err))
		} else if p.Visitors+p.Events+p.Ledger > 0 {
			slog.Info("retention: old visitor data removed", "days", p.Days, "visitors_deleted", p.Visitors, "events_blanked", p.Events, "ledger_rows_blanked", p.Ledger)
		}
		wait.Reset(6 * time.Hour)
	}
}

// who is the visitor an administrator asks about: a cookie id, an address, or both.
type who struct {
	id   string
	addr any // netip.Addr or nil
}

func whoFrom(r *http.Request) (who, string) {
	q := r.URL.Query()
	w := who{id: q.Get("visitor")}
	if w.id != "" && !ValidID(w.id) {
		return w, "visitor must be a visitor id (22 letters, digits, - or _)"
	}
	if a := q.Get("addr"); a != "" {
		addr, err := netip.ParseAddr(a)
		if err != nil {
			return w, "addr must be an IPv4 or IPv6 address"
		}
		w.addr = addr.Unmap()
	}
	if w.id == "" && w.addr == nil {
		return w, "give ?visitor=<id> or ?addr=<address>"
	}
	return w, ""
}

// ids lists the visitors an administrator's question covers: the one named, and any whose latest address is the one given.
func (s *Service) ids(ctx context.Context, w who) ([]string, error) {
	out := []string{}
	if w.id != "" {
		out = append(out, w.id)
	}
	if w.addr != nil {
		rows, err := s.DB.Query(ctx, `SELECT id FROM usage.visitor WHERE addr = $1`, w.addr)
		if err != nil {
			return nil, err
		}
		more, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return nil, err
		}
		out = append(out, more...)
	}
	return out, nil
}

func (s *Service) table(ctx context.Context, sql string, args ...any) ([]map[string]any, error) {
	rows, err := s.DB.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, pgx.RowToMap)
	if out == nil {
		out = []map[string]any{}
	}
	return out, err
}

// Export returns everything stored about a visitor, for a person who asks what we hold.
func (s *Service) export(ctx context.Context, w who) (map[string]any, error) {
	ids, err := s.ids(ctx, w)
	if err != nil {
		return nil, err
	}
	visitors, err := s.table(ctx, `SELECT id, first_seen, last_seen, host(addr) AS addr, no_track, user_agent, device_class, os, browser,
		accept_language, country, region, city, asn, network, screen_w, screen_h, viewport_w, viewport_h, device_memory, conn, timezone
		FROM usage.visitor WHERE id = ANY($1) ORDER BY first_seen`, ids)
	if err != nil {
		return nil, err
	}
	events, err := s.table(ctx, `SELECT received_at, visitor, host(addr) AS addr, sid, name, screen, step, lang, app, device, device_class, country, conn, dur_ms, props
		FROM analytics.event WHERE visitor = ANY($1) OR ($2::inet IS NOT NULL AND addr = $2) ORDER BY received_at LIMIT 20000`, ids, w.addr)
	if err != nil {
		return nil, err
	}
	ledger, err := s.table(ctx, `SELECT at, to_char(day, 'YYYY-MM-DD') AS day, visitor, host(addr) AS addr, route, device_class, microcredits
		FROM usage.ledger WHERE visitor = ANY($1) OR ($2::inet IS NOT NULL AND addr = $2) ORDER BY at LIMIT 20000`, ids, w.addr)
	if err != nil {
		return nil, err
	}
	return map[string]any{"visitors": visitors, "analytics_events": events, "spending": ledger}, nil
}

// erase deletes a visitor's record and analytics events, and blanks the cookie id and address
// on their ledger rows (the credits stay, so the day's totals still add up).
func (s *Service) erase(ctx context.Context, w who) (map[string]int64, error) {
	ids, err := s.ids(ctx, w)
	if err != nil {
		return nil, err
	}
	out := map[string]int64{}
	for _, step := range []struct{ name, sql string }{
		{"analytics_events_deleted", `DELETE FROM analytics.event WHERE visitor = ANY($1) OR ($2::inet IS NOT NULL AND addr = $2)`},
		{"ledger_rows_blanked", `UPDATE usage.ledger SET visitor = NULL, addr = NULL, addr_key = NULL WHERE visitor = ANY($1) OR ($2::inet IS NOT NULL AND addr = $2)`},
		{"visitors_deleted", `DELETE FROM usage.visitor WHERE id = ANY($1) OR ($2::inet IS NOT NULL AND addr = $2)`},
	} {
		tag, err := s.DB.Exec(ctx, step.sql, ids, w.addr)
		if err != nil {
			return nil, err
		}
		out[step.name] = tag.RowsAffected()
	}
	if s.Changed != nil {
		s.Changed()
	}
	return out, nil
}

// Mine returns the visitor's own record, for the visitor (GET /v1/privacy/me), or nil when there is none.
func (s *Service) Mine(ctx context.Context, id string) (map[string]any, error) {
	rows, err := s.table(ctx, `SELECT first_seen, last_seen, host(addr) AS addr, no_track, user_agent, device_class, os, browser,
		accept_language, country, region, city, asn, network, screen_w, screen_h, viewport_w, viewport_h, device_memory, conn, timezone
		FROM usage.visitor WHERE id = $1`, id)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return rows[0], nil
}

// AdminRoutes adds the privacy tools to the administrator's routes (already behind the admin token):
//
//	GET    /admin/visitors/export?visitor=<id>   or ?addr=<address>   everything stored about them
//	DELETE /admin/visitors?visitor=<id>          or ?addr=<address>   delete it
//	POST   /admin/visitors/purge                                      apply the retention period now
func (s *Service) AdminRoutes(r chi.Router) {
	fail := func(w http.ResponseWriter, err error) {
		slog.Error("admin: visitor data", "why", Why(err))
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	}
	r.Get("/visitors/export", func(w http.ResponseWriter, req *http.Request) {
		who, bad := whoFrom(req)
		if bad != "" {
			http.Error(w, bad, http.StatusBadRequest)
			return
		}
		out, err := s.export(req.Context(), who)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, out)
	})
	r.Delete("/visitors", func(w http.ResponseWriter, req *http.Request) {
		who, bad := whoFrom(req)
		if bad != "" {
			http.Error(w, bad, http.StatusBadRequest)
			return
		}
		out, err := s.erase(req.Context(), who)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, out)
	})
	r.Post("/visitors/purge", func(w http.ResponseWriter, req *http.Request) {
		out, err := s.Purge(req.Context())
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, out)
	})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}
