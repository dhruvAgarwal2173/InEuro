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

type seedGuide struct {
	Slug         string               `yaml:"slug" json:"slug"`
	Title        string               `yaml:"title" json:"title"`
	Summary      string               `yaml:"summary" json:"summary"`
	Verification string               `yaml:"verification" json:"verification"`
	Sources      []catalog.SourceLink `yaml:"sources" json:"sources"`
	Guide        catalog.Guide        `yaml:"guide" json:"guide"`
	NotPublished []string             `yaml:"not_published" json:"not_published"`
	Contact      *catalog.Contact     `yaml:"contact" json:"contact"`
	// Internal: things to find out. Kept for the worksheet, removed from the published file.
	TeamQuestions []string `yaml:"team_questions" json:"team_questions,omitempty"`
}

type seedJourney struct {
	ID    string `yaml:"id" json:"id"`
	Title string `yaml:"title" json:"title"`
	Short string `yaml:"short" json:"short"`
	Intro string `yaml:"intro" json:"intro"`
	Steps []struct {
		Title string            `yaml:"title" json:"title"`
		Text  string            `yaml:"text" json:"text"`
		Link  *catalog.StepLink `yaml:"link" json:"link,omitempty"`
	} `yaml:"steps" json:"steps"`
}

// seedGuides replaces the guides and journeys with the contents of guides.yaml.
func seedGuides(ctx context.Context, tx pgx.Tx, dir string) (int, error) {
	path := filepath.Join(dir, "guides.yaml")
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return 0, nil
	}
	var f struct {
		Guides   []seedGuide   `yaml:"guides"`
		Journeys []seedJourney `yaml:"journeys"`
	}
	if err := readYAML(path, &f); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM catalog.guide`); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM catalog.journey`); err != nil {
		return 0, err
	}
	for i, g := range f.Guides {
		if g.Sources == nil {
			g.Sources = []catalog.SourceLink{}
		}
		if g.NotPublished == nil {
			g.NotPublished = []string{}
		}
		content, _ := json.Marshal(g)
		if _, err := tx.Exec(ctx, `INSERT INTO catalog.guide (slug, position, content) VALUES ($1,$2,$3)`, g.Slug, i, content); err != nil {
			return 0, fmt.Errorf("guide %s: %w", g.Slug, err)
		}
	}
	for i, j := range f.Journeys {
		content, _ := json.Marshal(j)
		if _, err := tx.Exec(ctx, `INSERT INTO catalog.journey (id, position, content) VALUES ($1,$2,$3)`, j.ID, i, content); err != nil {
			return 0, fmt.Errorf("journey %s: %w", j.ID, err)
		}
	}
	return len(f.Guides), nil
}

func exportGuides(ctx context.Context, pool *pgxpool.Pool, dir string) error {
	rows, err := pool.Query(ctx, `SELECT content FROM catalog.guide ORDER BY position`)
	if err != nil {
		return err
	}
	guides, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (json.RawMessage, error) {
		var raw []byte
		if err := r.Scan(&raw); err != nil {
			return nil, err
		}
		var g seedGuide
		if err := json.Unmarshal(raw, &g); err != nil {
			return nil, err
		}
		g.TeamQuestions = nil
		return json.Marshal(g)
	})
	if err != nil {
		return err
	}
	rows, err = pool.Query(ctx, `SELECT content FROM catalog.journey ORDER BY position`)
	if err != nil {
		return err
	}
	journeys, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (json.RawMessage, error) {
		var j json.RawMessage
		return j, r.Scan(&j)
	})
	if err != nil {
		return err
	}
	if guides == nil {
		guides = []json.RawMessage{}
	}
	if journeys == nil {
		journeys = []json.RawMessage{}
	}
	b, err := json.MarshalIndent(map[string]any{"guides": guides, "journeys": journeys}, "", "  ")
	if err != nil {
		return err
	}
	target := filepath.Join(dir, "en", "guides.json")
	if err := os.WriteFile(target+".tmp", b, 0o644); err != nil {
		return err
	}
	return os.Rename(target+".tmp", target)
}
