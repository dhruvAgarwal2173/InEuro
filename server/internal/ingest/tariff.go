package ingest

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// TariffLine is one entry of India's tariff schedule: a chapter, heading, subheading or 8-digit item.
type TariffLine struct {
	Code, Description string
}

const (
	tariffWait     = 3 * time.Second // between requests to DGFT
	tariffMaxBody  = 24 << 20
	minTariffItems = 11000 // the schedule has about 12,500 eight-digit items; far fewer means a broken download
)

// DownloadTariff reads the whole schedule from DGFT's public tariff-code lookup.
// The lookup returns every code that contains the digits asked for, so asking for each
// digit 0 to 9 in turn covers every code. Ten requests, spaced out.
func DownloadTariff(ctx context.Context, hc *http.Client, lookupURL string) ([]TariffLine, error) {
	byCode := map[string]string{}
	for d := 0; d <= 9; d++ {
		if d > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(tariffWait):
			}
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, fmt.Sprintf("%s&itc-code=%d", lookupURL, d), nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", userAgent)
		resp, err := hc.Do(req)
		if err != nil {
			return nil, err
		}
		body, err := io.ReadAll(io.LimitReader(resp.Body, tariffMaxBody))
		resp.Body.Close()
		if err != nil {
			return nil, err
		}
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
		}
		var rows []struct {
			Code string `json:"itcCode"`
			Desc string `json:"itcDescription"`
		}
		if err := json.Unmarshal(body, &rows); err != nil {
			return nil, fmt.Errorf("tariff lookup did not return a list: %w", err)
		}
		for _, r := range rows {
			code := strings.TrimSpace(r.Code)
			if !isTariffCode(code) {
				continue
			}
			byCode[code] = TidyTariffText(r.Desc)
		}
	}
	lines := make([]TariffLine, 0, len(byCode))
	items := 0
	for c, d := range byCode {
		lines = append(lines, TariffLine{c, d})
		if len(c) == 8 {
			items++
		}
	}
	if items < minTariffItems {
		return nil, fmt.Errorf("only %d eight-digit items downloaded; refusing to replace the schedule", items)
	}
	sort.Slice(lines, func(i, j int) bool { return lines[i].Code < lines[j].Code })
	return lines, nil
}

func isTariffCode(c string) bool {
	if n := len(c); n != 2 && n != 4 && n != 6 && n != 8 {
		return false
	}
	for _, r := range c {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// TidyTariffText turns the schedule's layout into one line:
// "Coconuts :\n-- Desiccated   " becomes "Coconuts: Desiccated".
func TidyTariffText(s string) string {
	s = strings.ReplaceAll(html.UnescapeString(s), "\u00a0", " ")
	s = dashRuns.ReplaceAllString(s, "\n") // "Other :---- Of staple length" marks a new level, like a line break
	var parts []string
	for _, line := range strings.Split(s, "\n") {
		line = strings.Join(strings.Fields(line), " ")
		line = strings.TrimSpace(strings.TrimLeft(line, "-– "))
		line = strings.TrimSpace(strings.TrimRight(line, ":. "))
		if line != "" {
			parts = append(parts, line)
		}
	}
	return strings.Join(parts, ": ")
}

var dashRuns = regexp.MustCompile(`\s*-{2,}\s*`)

// RefreshTariff downloads the schedule and, if it differs from the last copy, replaces
// catalog.tariff_line. It reports whether anything changed.
func RefreshTariff(ctx context.Context, pool *pgxpool.Pool, hc *http.Client, sourceID, lookupURL string) (changed bool, lines int, err error) {
	got, err := DownloadTariff(ctx, hc, lookupURL)
	if err != nil {
		return false, 0, err
	}
	var b strings.Builder
	for _, l := range got {
		b.WriteString(l.Code)
		b.WriteByte('\t')
		b.WriteString(l.Description)
		b.WriteByte('\n')
	}
	sum := sha256.Sum256([]byte(b.String()))
	fp := hex.EncodeToString(sum[:])

	tx, err := pool.Begin(ctx)
	if err != nil {
		return false, 0, err
	}
	defer tx.Rollback(ctx)
	var last string
	err = tx.QueryRow(ctx, `SELECT sha256 FROM catalog.source_snapshot WHERE source_id=$1 ORDER BY fetched_at DESC LIMIT 1`, sourceID).Scan(&last)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return false, 0, err
	}
	var stored int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM catalog.tariff_line`).Scan(&stored); err != nil {
		return false, 0, err
	}
	if last == fp && stored > 0 {
		_, err = tx.Exec(ctx, `UPDATE catalog.source SET last_checked_at=now(), last_status='unchanged', consecutive_failures=0 WHERE id=$1`, sourceID)
		if err != nil {
			return false, 0, err
		}
		return false, len(got), tx.Commit(ctx)
	}
	if _, err = tx.Exec(ctx, `INSERT INTO catalog.source_snapshot (source_id, sha256, body) VALUES ($1,$2,$3)`, sourceID, fp, []byte(b.String())); err != nil {
		return false, 0, err
	}
	if _, err = tx.Exec(ctx, `DELETE FROM catalog.tariff_line`); err != nil {
		return false, 0, err
	}
	_, err = tx.CopyFrom(ctx, pgx.Identifier{"catalog", "tariff_line"}, []string{"code", "description", "level"},
		pgx.CopyFromSlice(len(got), func(i int) ([]any, error) { return []any{got[i].Code, got[i].Description, len(got[i].Code)}, nil }))
	if err != nil {
		return false, 0, err
	}
	if _, err = tx.Exec(ctx, `UPDATE catalog.source SET last_checked_at=now(), last_changed_at=now(), last_status='changed', consecutive_failures=0 WHERE id=$1`, sourceID); err != nil {
		return false, 0, err
	}
	return true, len(got), tx.Commit(ctx)
}
