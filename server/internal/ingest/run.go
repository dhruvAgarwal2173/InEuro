// Package ingest keeps the local catalogue in step with official sources.
// It is used only by the ingest service, which has no access to user data.
package ingest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	userAgent   = "catalogue-refresh/0.1 (scheme catalogue updater; honours robots.txt)"
	maxBody     = 16 << 20
	perHostWait = 2 * time.Second
	// how many notice PDFs one refresh run reads; `ingest read` reads more at once
	noticesPerRun = 10
)

type Result struct {
	Checked, Changed, NewItems, ReviewItems int
	NoticesRead                             int // notice PDFs read into catalog.notice_text this run
	Errors                                  []string
}

type source struct {
	id, url, adapter string
}

// Run checks every enabled source that is due (or all of them when force is set).
// A failing source is recorded and skipped; it never stops the others.
func Run(ctx context.Context, pool *pgxpool.Pool, hc *http.Client, emb Embedder, force bool) (Result, error) {
	var res Result
	var runID int64
	if err := pool.QueryRow(ctx, `INSERT INTO catalog.ingest_run DEFAULT VALUES RETURNING id`).Scan(&runID); err != nil {
		return res, err
	}

	rows, err := pool.Query(ctx, `
		SELECT id, url, adapter FROM catalog.source
		WHERE enabled AND ($1 OR last_checked_at IS NULL
		      OR last_checked_at < now() - make_interval(mins => interval_minutes) + interval '5 minutes')
		ORDER BY id`, force)
	if err != nil {
		return res, err
	}
	due, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (source, error) {
		var s source
		return s, r.Scan(&s.id, &s.url, &s.adapter)
	})
	if err != nil {
		return res, err
	}

	keywords, err := loadKeywords(ctx, pool)
	if err != nil {
		return res, err
	}

	lastHit := map[string]time.Time{}
	for _, s := range due {
		host := ""
		if u, err := url.Parse(s.url); err == nil { // be polite: space out requests to the same host
			host = u.Host
			if wait := perHostWait - time.Since(lastHit[host]); wait > 0 {
				time.Sleep(wait)
			}
		}
		res.Checked++
		var changed bool
		var newItems, reviews int
		var err error
		if s.adapter == "dgft_itchs" {
			changed, err = refreshProducts(ctx, pool, hc, emb, s)
		} else {
			changed, newItems, reviews, err = checkSource(ctx, pool, hc, s, keywords)
		}
		lastHit[host] = time.Now()
		if err != nil {
			msg := fmt.Sprintf("%s: %v", s.id, err)
			res.Errors = append(res.Errors, msg)
			slog.Error("source failed", "source", s.id, "err", err)
			pool.Exec(ctx, `UPDATE catalog.source SET last_checked_at=now(), last_status=$2,
				consecutive_failures=consecutive_failures+1 WHERE id=$1`, s.id, "error: "+err.Error())
			continue
		}
		if changed {
			res.Changed++
		}
		res.NewItems += newItems
		res.ReviewItems += reviews
		slog.Info("source checked", "source", s.id, "changed", changed, "new_items", newItems, "review_items", reviews)
	}

	// The notices found so far that nobody has opened yet: read a few of them each run, so a first
	// run over a long list does not sit on DGFT's server. A notice that cannot be read is tried again.
	if read, err := ReadNotices(ctx, pool, hc, noticesPerRun); err != nil {
		res.Errors = append(res.Errors, "reading notices: "+err.Error())
	} else {
		res.NoticesRead = read.Read
		if read.Read+read.Failed > 0 {
			slog.Info("notices read", "read", read.Read, "not_read", read.Failed)
		}
	}

	errs, _ := json.Marshal(append([]string{}, res.Errors...))
	_, err = pool.Exec(ctx, `UPDATE catalog.ingest_run SET finished_at=now(), sources_checked=$2,
		sources_changed=$3, items_new=$4, errors=$5 WHERE id=$1`, runID, res.Checked, res.Changed, res.NewItems, errs)
	return res, err
}

// refreshProducts downloads the tariff schedule and, when it changed, rebuilds the product table.
func refreshProducts(ctx context.Context, pool *pgxpool.Pool, hc *http.Client, emb Embedder, s source) (bool, error) {
	changed, lines, err := RefreshTariff(ctx, pool, hc, s.id, s.url)
	if err != nil || !changed {
		return false, err
	}
	products, embedded, err := LoadProducts(ctx, pool, emb)
	slog.Info("tariff schedule changed", "lines", lines, "products", products, "newly_embedded", embedded)
	return true, err
}

func checkSource(ctx context.Context, pool *pgxpool.Pool, hc *http.Client, s source, keywords map[string][]string) (changed bool, newItems, reviews int, err error) {
	body, err := fetch(ctx, hc, s.url)
	if err != nil {
		return false, 0, 0, err
	}
	var items []Item
	switch s.adapter {
	case "dgft_list":
		items, err = ParseDGFTList(bytes.NewReader(body))
	default:
		err = fmt.Errorf("unknown adapter %q", s.adapter)
	}
	if err != nil {
		return false, 0, 0, err
	}
	fp := Fingerprint(items)

	tx, err := pool.Begin(ctx)
	if err != nil {
		return false, 0, 0, err
	}
	defer tx.Rollback(ctx)

	var last string
	err = tx.QueryRow(ctx, `SELECT sha256 FROM catalog.source_snapshot WHERE source_id=$1 ORDER BY fetched_at DESC LIMIT 1`, s.id).Scan(&last)
	firstRun := errors.Is(err, pgx.ErrNoRows)
	if err != nil && !firstRun {
		return false, 0, 0, err
	}
	if last == fp {
		_, err = tx.Exec(ctx, `UPDATE catalog.source SET last_checked_at=now(), last_status='unchanged', consecutive_failures=0 WHERE id=$1`, s.id)
		if err != nil {
			return false, 0, 0, err
		}
		return false, 0, 0, tx.Commit(ctx)
	}

	if _, err = tx.Exec(ctx, `INSERT INTO catalog.source_snapshot (source_id, sha256, body) VALUES ($1,$2,$3)`, s.id, fp, body); err != nil {
		return false, 0, 0, err
	}
	for _, it := range items {
		var id int64
		err = tx.QueryRow(ctx, `
			INSERT INTO catalog.source_item (source_id, external_key, number, item_date, title, url)
			VALUES ($1,$2,$3,$4,$5,$6) ON CONFLICT (source_id, external_key) DO NOTHING RETURNING id`,
			s.id, it.Key, it.Number, it.Date, it.Title, it.URL).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			continue // already known
		}
		if err != nil {
			return false, 0, 0, err
		}
		newItems++
		if firstRun {
			continue // the first fetch is the baseline: hundreds of old notices are not "news"
		}
		matched := matchSchemes(it.Title, keywords)
		detail, _ := json.Marshal(map[string]any{"number": it.Number, "date": it.Date, "url": it.URL, "source": s.id})
		if _, err = tx.Exec(ctx, `
			INSERT INTO catalog.review_item (kind, source_item_id, scheme_slugs, title, detail)
			VALUES ('new_notice',$1,$2,$3,$4)`, id, matched, it.Title, detail); err != nil {
			return false, 0, 0, err
		}
		reviews++
	}
	if newItems > 0 {
		// a new notice may be about the export policy of goods a plan covers
		if _, err = linkNotices(ctx, tx); err != nil {
			return false, 0, 0, err
		}
		// and so may change what the plan says about them: the facts are put in order again
		if _, _, err = reconcilePositions(ctx, tx); err != nil {
			return false, 0, 0, err
		}
	}
	status := "changed"
	if firstRun {
		status = "baseline"
	}
	if _, err = tx.Exec(ctx, `UPDATE catalog.source SET last_checked_at=now(), last_changed_at=now(), last_status=$2, consecutive_failures=0 WHERE id=$1`, s.id, status); err != nil {
		return false, 0, 0, err
	}
	return true, newItems, reviews, tx.Commit(ctx)
}

func fetch(ctx context.Context, hc *http.Client, u string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxBody {
		return nil, errors.New("response larger than 8 MB")
	}
	return b, nil
}

func loadKeywords(ctx context.Context, pool *pgxpool.Pool) (map[string][]string, error) {
	rows, err := pool.Query(ctx, `SELECT slug, watch_keywords FROM catalog.scheme`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]string{}
	for rows.Next() {
		var slug string
		var kw []string
		if err := rows.Scan(&slug, &kw); err != nil {
			return nil, err
		}
		out[slug] = kw
	}
	return out, rows.Err()
}

// matchSchemes returns the schemes whose watch keywords appear in a notice title.
// It is a cheap first pass so the reviewer sees which schemes a notice may affect.
func matchSchemes(title string, keywords map[string][]string) []string {
	matched := []string{}
	lower := strings.ToLower(title)
	for slug, kws := range keywords {
		for _, kw := range kws {
			if kw != "" && strings.Contains(lower, strings.ToLower(kw)) {
				matched = append(matched, slug)
				break
			}
		}
	}
	return matched
}
