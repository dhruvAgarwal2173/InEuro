package ingest

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"sarvam-hackathon26/server/internal/catalog"
)

// Embedder turns texts into vectors. The api and ingest services use the same one.
type Embedder interface {
	Embed(ctx context.Context, inputs []string) ([][]float32, error)
}

// HSNames maps a 4 or 6-digit HS code to its description.
type HSNames map[string]string

// LoadHSNames reads the HS heading and subheading names loaded by the seed step.
func LoadHSNames(ctx context.Context, pool *pgxpool.Pool) (HSNames, error) {
	rows, err := pool.Query(ctx, `SELECT code, description FROM catalog.hs_heading`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names := HSNames{}
	for rows.Next() {
		var code, desc string
		if err := rows.Scan(&code, &desc); err != nil {
			return nil, err
		}
		names[code] = desc
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// India's own heading and subheading wording, where the tariff schedule has been downloaded, wins.
	own, err := pool.Query(ctx, `SELECT code, description FROM catalog.tariff_line WHERE level IN (4, 6) AND description <> ''`)
	if err != nil {
		return nil, err
	}
	defer own.Close()
	for own.Next() {
		var code, desc string
		if err := own.Scan(&code, &desc); err != nil {
			return nil, err
		}
		names[code] = desc
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("no heading names loaded: run the seed step first")
	}
	return names, own.Err()
}

// Group returns what an 8-digit line sits under: its 4-digit heading, then its 6-digit
// subheading where that adds something, e.g. "Wood charcoal (including shell or nut charcoal) > Of shell or nut".
func (n HSNames) Group(code string) string {
	var parts []string
	for _, size := range []int{4, 6} {
		if len(code) > size {
			if s := shorten(n[code[:size]]); s != "" && !strings.EqualFold(s, "other") && (len(parts) == 0 || !strings.EqualFold(parts[0], s)) {
				parts = append(parts, s)
			}
		}
	}
	return strings.Join(parts, " > ")
}

// shorten keeps the opening of a long heading. Headings can run to hundreds of words of
// exclusions and legal qualifiers, which would drown out the product's own few words.
func shorten(s string) string {
	const max = 110
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	cut := string(r[:max])
	if i := strings.LastIndexAny(cut, ",;("); i > 40 {
		cut = cut[:i]
	} else if i := strings.LastIndex(cut, " "); i > 0 {
		cut = cut[:i]
	}
	return strings.TrimSpace(cut)
}

// SearchText is the text embedded for a product. A schedule line such as "Of coconut shell"
// means nothing alone, so the group it sits under comes first. extra is a second official
// wording of the same line (a rate list often says more than the tariff does).
func SearchText(group, description, extra string) string {
	t := strings.Join(strings.Fields(description), " ")
	if group != "" && !strings.EqualFold(group, t) {
		t = group + ": " + t
	}
	if extra = shorten(strings.Join(strings.Fields(extra), " ")); extra != "" && !strings.Contains(strings.ToLower(t), strings.ToLower(extra)) {
		t += " (" + extra + ")"
	}
	return t
}

// Chapters RoSCTL covers (apparel, garments and made-ups). The RoDTEP schedule leaves them out.
var rosctlChapters = []string{"61", "62", "63"}

// LoadProducts rebuilds catalog.product from India's tariff schedule and the scheme rate lists,
// links products to schemes, and embeds any product whose text is new or changed.
func LoadProducts(ctx context.Context, pool *pgxpool.Pool, emb Embedder) (products, embedded int, err error) {
	names, err := LoadHSNames(ctx, pool)
	if err != nil {
		return 0, 0, err
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, 0, err
	}
	defer tx.Rollback(ctx)

	upsert := `INSERT INTO catalog.product (hs_code, description, chapter, heading, group_title, search_text, source)
VALUES ($1,$2,$3,$4,$5,$6,$7)
ON CONFLICT (hs_code) DO UPDATE SET description=EXCLUDED.description, group_title=EXCLUDED.group_title,
  search_text=EXCLUDED.search_text, source=EXCLUDED.source
WHERE (product.description, product.group_title, product.search_text, product.source)
  IS DISTINCT FROM (EXCLUDED.description, EXCLUDED.group_title, EXCLUDED.search_text, EXCLUDED.source)` // an unchanged row is not rewritten: every rewrite left a dead copy of the row and its vector behind

	// the RoDTEP rate list: its rates, and its wording as a second description
	rows, err := tx.Query(ctx, `SELECT lookup_id, hs_code, description, rate_text, rate_pct, cap, uqc FROM catalog.rodtep_rate ORDER BY entry`)
	if err != nil {
		return 0, 0, err
	}
	type rate struct {
		lookup, code, desc, text, uqc string
		pct, cap                      *float64
	}
	rates, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (rate, error) {
		var x rate
		return x, r.Scan(&x.lookup, &x.code, &x.desc, &x.text, &x.pct, &x.cap, &x.uqc)
	})
	if err != nil {
		return 0, 0, err
	}
	rodtepWording := make(map[string]string, len(rates))
	for _, r := range rates {
		rodtepWording[r.code] = r.desc
	}

	// 1. every 8-digit item of the tariff schedule is a product
	trows, err := tx.Query(ctx, `SELECT code, description FROM catalog.tariff_line WHERE level = 8 ORDER BY code`)
	if err != nil {
		return 0, 0, err
	}
	tariff, err := pgx.CollectRows(trows, func(r pgx.CollectableRow) (TariffLine, error) {
		var x TariffLine
		return x, r.Scan(&x.Code, &x.Description)
	})
	if err != nil {
		return 0, 0, err
	}
	batch := &pgx.Batch{}
	keep := make([]string, 0, len(tariff)+len(rates))
	inTariff := make(map[string]bool, len(tariff))
	for _, t := range tariff {
		g := names.Group(t.Code)
		batch.Queue(upsert, t.Code, t.Description, t.Code[:2], t.Code[:4], g, SearchText(g, t.Description, rodtepWording[t.Code]), "dgft-itchs")
		inTariff[t.Code] = true
		keep = append(keep, t.Code)
	}
	// 2. rate-list lines whose code is not in the tariff we hold (the list predates later code changes)
	for _, r := range rates {
		if inTariff[r.code] {
			continue
		}
		g := names.Group(r.code)
		batch.Queue(upsert, r.code, r.desc, r.code[:2], r.code[:4], g, SearchText(g, r.desc, ""), "rodtep-4r")
		keep = append(keep, r.code)
	}
	batch.Queue(`DELETE FROM catalog.product WHERE NOT (hs_code = ANY($1))`, keep) // also clears their links
	var garments []string
	for _, code := range keep {
		for _, ch := range rosctlChapters {
			if strings.HasPrefix(code, ch) {
				garments = append(garments, code)
			}
		}
	}
	// 3. links to schemes, rebuilt each time from the sources
	has := func(slug string) bool {
		var ok bool
		tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM catalog.scheme WHERE slug=$1)`, slug).Scan(&ok)
		return ok
	}
	rodtep, rosctl := has("rodtep"), has("rosctl")
	batch.Queue(`DELETE FROM catalog.scheme_product`)
	if rodtep {
		for _, r := range rates {
			batch.Queue(`INSERT INTO catalog.scheme_product (scheme_slug, hs_code, basis, rate_text, rate_pct, cap, uqc, lookup_id)
VALUES ('rodtep',$1,'rate-schedule',$2,$3,$4,$5,$6)`, r.code, r.text, r.pct, r.cap, r.uqc, r.lookup)
		}
	}
	if rosctl {
		for _, code := range garments {
			batch.Queue(`INSERT INTO catalog.scheme_product (scheme_slug, hs_code, basis) VALUES ('rosctl',$1,'chapter')`, code)
		}
	}
	if err := tx.SendBatch(ctx, batch).Close(); err != nil {
		return 0, 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, 0, err
	}
	products = len(keep)

	// 4. embed what is new or changed
	if emb == nil {
		slog.Warn("no language-service key: products loaded but not embedded, so search by meaning will not work")
		return products, 0, nil
	}
	todo, err := pool.Query(ctx, `SELECT hs_code, search_text FROM catalog.product WHERE embedding IS NULL OR embedded_of <> search_text ORDER BY hs_code`)
	if err != nil {
		return products, 0, err
	}
	type item struct{ code, text string }
	items, err := pgx.CollectRows(todo, func(r pgx.CollectableRow) (item, error) {
		var x item
		return x, r.Scan(&x.code, &x.text)
	})
	if err != nil {
		return products, 0, err
	}
	const size, workers = 64, 4
	var (
		wg    sync.WaitGroup
		mu    sync.Mutex
		first error
		sem   = make(chan struct{}, workers)
	)
	for start := 0; start < len(items); start += size {
		part := items[start:min(start+size, len(items))]
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			inputs := make([]string, len(part))
			for i, it := range part {
				inputs[i] = catalog.DocPrefix + it.text
			}
			vecs, err := emb.Embed(ctx, inputs)
			if err == nil {
				b := &pgx.Batch{}
				for i, it := range part {
					b.Queue(`UPDATE catalog.product SET embedding=$2::vector, embedded_of=$3 WHERE hs_code=$1`, it.code, catalog.VectorText(vecs[i]), it.text)
				}
				err = pool.SendBatch(ctx, b).Close()
			}
			mu.Lock()
			defer mu.Unlock()
			if err != nil && first == nil {
				first = fmt.Errorf("embedding products: %w", err)
			}
			if err == nil {
				embedded += len(part)
			}
		}()
	}
	wg.Wait()
	return products, embedded, first
}
