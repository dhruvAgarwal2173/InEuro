package ingest

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"sarvam-hackathon26/server/internal/catalog"
)

// seedDeal is one trade deal's page (or the how-to page that goes with them).
type seedDeal struct {
	Slug         string          `yaml:"slug" json:"slug"`
	Title        string          `yaml:"title" json:"title"`
	Short        string          `yaml:"short" json:"short"`                 // the countries, in a few words
	OfficialName string          `yaml:"official_name" json:"official_name"` // as governments write it; not translated
	Status       string          `yaml:"status" json:"status"`               // in_force | signed | guide
	Since        string          `yaml:"since" json:"since"`
	Summary      string          `yaml:"summary" json:"summary"`
	Glance       *catalog.Glance `yaml:"glance" json:"glance"`
	Sections     []struct {
		Title  string `yaml:"title" json:"title"`
		Intro  string `yaml:"intro" json:"intro"`
		Points []struct {
			Text string `yaml:"text" json:"text"`
		} `yaml:"points" json:"points"`
	} `yaml:"sections" json:"sections"`
	Steps []struct {
		Title string            `yaml:"title" json:"title"`
		Text  string            `yaml:"text" json:"text"`
		Link  *catalog.StepLink `yaml:"link" json:"link"`
	} `yaml:"steps" json:"steps"`
	Sources      []catalog.SourceLink `yaml:"sources" json:"sources"`
	NotPublished []string             `yaml:"not_published" json:"not_published"`
	Contact      *catalog.Contact     `yaml:"contact" json:"contact"`
	Tariff       *seedTariff          `yaml:"tariff" json:"tariff,omitempty"` // the deal's tariff schedule, when it is loaded (dealtariff.go)
	Checked      string               `yaml:"checked" json:"checked"`         // the day the facts were last read on the official pages
}

var dealStatuses = map[string]bool{"in_force": true, "signed": true, "guide": true}

// seedDeals replaces the deal pages with the contents of deals.yaml. The file is optional.
func seedDeals(ctx context.Context, tx pgx.Tx, dir string) error {
	path := filepath.Join(dir, "deals.yaml")
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return nil
	}
	var f struct {
		Deals []seedDeal `yaml:"deals"`
	}
	if err := readYAML(path, &f); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM catalog.deal`); err != nil {
		return err
	}
	for i, d := range f.Deals {
		if !dealStatuses[d.Status] {
			return fmt.Errorf("deal %s: status %q; write in_force, signed or guide", d.Slug, d.Status)
		}
		if len(d.Sources) == 0 || d.Checked == "" {
			return fmt.Errorf("deal %s: every deal page needs its sources and the date they were checked", d.Slug)
		}
		if d.NotPublished == nil {
			d.NotPublished = []string{}
		}
		content, _ := json.Marshal(d)
		if _, err := tx.Exec(ctx, `INSERT INTO catalog.deal (slug, position, content) VALUES ($1,$2,$3)`, d.Slug, i, content); err != nil {
			return fmt.Errorf("deal %s: %w", d.Slug, err)
		}
	}
	return nil
}

func exportDeals(ctx context.Context, pool *pgxpool.Pool, dir string) error {
	rows, err := pool.Query(ctx, `SELECT content FROM catalog.deal ORDER BY position`)
	if err != nil {
		return err
	}
	deals, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (json.RawMessage, error) {
		var j json.RawMessage
		return j, r.Scan(&j)
	})
	if err != nil {
		return err
	}
	if deals == nil {
		deals = []json.RawMessage{}
	}
	b, err := json.MarshalIndent(map[string]any{"deals": deals}, "", "  ")
	if err != nil {
		return err
	}
	target := filepath.Join(dir, "en", "deals.json")
	if err := os.WriteFile(target+".tmp", b, 0o644); err != nil {
		return err
	}
	return os.Rename(target+".tmp", target)
}
