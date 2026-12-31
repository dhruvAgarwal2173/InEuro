package ingest

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"sarvam-hackathon26/server/internal/catalog"
)

// Export writes the published catalogue as static JSON for the website build and the CDN.
// Only English exists until translation is wired in.
func Export(ctx context.Context, pool *pgxpool.Pool, dir string) (int, error) {
	schemes, err := catalog.List(ctx, pool)
	if err != nil {
		return 0, err
	}
	out := struct {
		GeneratedAt time.Time        `json:"generated_at"`
		Lang        string           `json:"lang"`
		Schemes     []catalog.Scheme `json:"schemes"`
	}{time.Now().UTC().Truncate(time.Second), "en", schemes}
	b, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return 0, err
	}
	target := filepath.Join(dir, "en", "schemes.json")
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return 0, err
	}
	tmp := target + ".tmp" // write then rename, so a reader never sees a half-written file
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return 0, err
	}
	if err := os.Rename(tmp, target); err != nil {
		return 0, err
	}
	if err := exportGuides(ctx, pool, dir); err != nil {
		return 0, err
	}
	if err := exportDeals(ctx, pool, dir); err != nil {
		return 0, err
	}
	if err := exportActions(ctx, pool, dir); err != nil {
		return 0, err
	}
	if err := exportLicences(ctx, pool, dir); err != nil {
		return 0, err
	}
	if _, err := exportLookups(ctx, pool, dir); err != nil {
		return 0, err
	}
	if err := exportDealTariffs(ctx, pool, dir); err != nil {
		return 0, err
	}
	return len(schemes), nil
}
