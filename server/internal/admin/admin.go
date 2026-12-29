// Package admin is the reviewer's view: notices awaiting review and a usage summary.
// Access is by a single shared token for now; it moves to real accounts with the rest of sign-in.
package admin

import (
	"crypto/subtle"
	"encoding/json"
	"net/http"
	"sarvam-hackathon26/server/internal/settings"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Routes serves the administrator's endpoints. more adds routes owned by other packages (the
// spending budget, visitor data) behind the same token.
func Routes(pool *pgxpool.Pool, token string, st *settings.Store, more ...func(chi.Router)) http.Handler {
	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			got := strings.TrimPrefix(req.Header.Get("Authorization"), "Bearer ")
			if len(token) < 12 || subtle.ConstantTimeCompare([]byte(got), []byte(token)) != 1 {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			next.ServeHTTP(w, req)
		})
	})

	r.Get("/review", func(w http.ResponseWriter, req *http.Request) {
		status := req.URL.Query().Get("status")
		if status == "" {
			status = "open"
		}
		rows, err := pool.Query(req.Context(), `
			SELECT id, kind, scheme_slugs, title, detail, status, created_at
			FROM catalog.review_item WHERE status=$1 ORDER BY created_at DESC LIMIT 200`, status)
		if err != nil {
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		type item struct {
			ID        int64           `json:"id"`
			Kind      string          `json:"kind"`
			Schemes   []string        `json:"scheme_slugs"`
			Title     string          `json:"title"`
			Detail    json.RawMessage `json:"detail"`
			Status    string          `json:"status"`
			CreatedAt time.Time       `json:"created_at"`
		}
		items, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (item, error) {
			var i item
			return i, r.Scan(&i.ID, &i.Kind, &i.Schemes, &i.Title, &i.Detail, &i.Status, &i.CreatedAt)
		})
		if err != nil {
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		if items == nil {
			items = []item{}
		}
		writeJSON(w, map[string]any{"items": items})
	})

	r.Post("/review/{id}/resolve", func(w http.ResponseWriter, req *http.Request) {
		id, err := strconv.ParseInt(chi.URLParam(req, "id"), 10, 64)
		var body struct {
			Status string `json:"status"`
		}
		if err != nil || json.NewDecoder(http.MaxBytesReader(w, req.Body, 1<<10)).Decode(&body) != nil ||
			(body.Status != "approved" && body.Status != "dismissed") {
			http.Error(w, "status must be approved or dismissed", http.StatusBadRequest)
			return
		}
		tag, err := pool.Exec(req.Context(), `
			UPDATE catalog.review_item SET status=$2, resolved_at=now(), resolved_by='admin'
			WHERE id=$1 AND status='open'`, id, body.Status)
		if err != nil {
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		if tag.RowsAffected() == 0 {
			http.Error(w, "not found or already resolved", http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	// Settings: GET lists each one with what it does, its limits and its current value.
	r.Get("/settings", func(w http.ResponseWriter, req *http.Request) {
		vals := st.Values(req.Context())
		type row struct {
			settings.Setting
			Value int `json:"value"`
		}
		out := make([]row, 0, len(settings.All))
		for _, d := range settings.All {
			out = append(out, row{d, vals[d.Key]})
		}
		writeJSON(w, map[string]any{"settings": out})
	})
	// PUT /admin/settings/{key} with {"value": 2500} changes one. It takes effect within seconds.
	r.Put("/settings/{key}", func(w http.ResponseWriter, req *http.Request) {
		var body struct {
			Value *int `json:"value"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, req.Body, 1<<10)).Decode(&body) != nil || body.Value == nil {
			http.Error(w, `send {"value": <whole number>}`, http.StatusBadRequest)
			return
		}
		key := chi.URLParam(req, "key")
		if err := settings.Check(key, *body.Value); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if err := st.Set(req.Context(), key, *body.Value); err != nil {
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		writeJSON(w, map[string]any{"key": key, "value": *body.Value})
	})

	r.Get("/analytics/summary", func(w http.ResponseWriter, req *http.Request) {
		rows, err := pool.Query(req.Context(), `
			SELECT to_char(received_at::date, 'YYYY-MM-DD'), name, count(*), count(DISTINCT sid)
			FROM analytics.event WHERE received_at > now() - interval '14 days'
			GROUP BY 1, 2 ORDER BY 1 DESC, 3 DESC`)
		if err != nil {
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		type row struct {
			Day      string `json:"day"`
			Name     string `json:"name"`
			Events   int    `json:"events"`
			Sessions int    `json:"sessions"`
		}
		out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (row, error) {
			var x row
			return x, r.Scan(&x.Day, &x.Name, &x.Events, &x.Sessions)
		})
		if err != nil {
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		if out == nil {
			out = []row{}
		}
		writeJSON(w, map[string]any{"rows": out})
	})
	for _, add := range more {
		add(r)
	}
	return r
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}
