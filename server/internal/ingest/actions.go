package ingest

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"sarvam-hackathon26/server/internal/catalog"
)

// The stages a plan step can be shown at. A plan shows the first three steps of its stage that
// apply, so each stage needs three that always apply.
var actionStages = []string{"not_exporting", "exporting"}

const minPlainActions = 3

var (
	reActionID   = regexp.MustCompile(`^[a-z0-9-]+$`)
	reActionHref = regexp.MustCompile(`^[a-z0-9-]+(/[a-z0-9-]+)*$`)
)

// checkActions refuses a steps file that would break a plan: see data/seed/actions.yaml for the rules.
// pages holds the slugs that exist, by the first part of the address: "guides", "schemes", "deals".
func checkActions(actions []catalog.Action, pages map[string]map[string]bool) error {
	seen := map[string]bool{}
	plain := map[string]int{}
	for _, a := range actions {
		if !reActionID.MatchString(a.ID) {
			return fmt.Errorf("actions.yaml: id %q: use lower-case letters, digits and dashes", a.ID)
		}
		if seen[a.ID] {
			return fmt.Errorf("actions.yaml: id %q is used twice", a.ID)
		}
		seen[a.ID] = true
		if len(a.Stages) == 0 {
			return fmt.Errorf("actions.yaml: %s needs `stages`", a.ID)
		}
		for _, stage := range a.Stages {
			if stage != "not_exporting" && stage != "exporting" {
				return fmt.Errorf("actions.yaml: %s has unknown stage %q; write not_exporting or exporting", a.ID, stage)
			}
			if a.Scheme == "" {
				plain[stage]++
			}
		}
		if strings.TrimSpace(a.Title) == "" || strings.TrimSpace(a.Text) == "" || strings.TrimSpace(a.Link.Label) == "" || a.Link.Href == "" {
			return fmt.Errorf("actions.yaml: %s needs `title`, `text` and a `link` with `label` and `href`", a.ID)
		}
		if !reActionHref.MatchString(a.Link.Href) {
			return fmt.Errorf("actions.yaml: %s links to %q; write a page inside the site, such as guides/dgft-account", a.ID, a.Link.Href)
		}
		if parts := strings.Split(a.Link.Href, "/"); len(parts) > 1 && pages[parts[0]] != nil && !pages[parts[0]][parts[1]] {
			return fmt.Errorf("actions.yaml: %s links to %q, which is not in the seed files", a.ID, a.Link.Href)
		}
		if a.Scheme != "" && !pages["schemes"][a.Scheme] {
			return fmt.Errorf("actions.yaml: %s names scheme %q, which is not in schemes.yaml", a.ID, a.Scheme)
		}
	}
	for _, stage := range actionStages {
		if plain[stage] < minPlainActions {
			return fmt.Errorf("actions.yaml: stage %s has %d steps without `scheme`; it needs at least %d", stage, plain[stage], minPlainActions)
		}
	}
	return nil
}

// seedActions replaces the plan steps with the contents of actions.yaml. The file is optional.
// It runs after schemes, guides and deals are loaded, so links are checked against what was just seeded.
func seedActions(ctx context.Context, tx pgx.Tx, dir string) (int, error) {
	path := filepath.Join(dir, "actions.yaml")
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return 0, nil
	}
	var f struct {
		Actions []catalog.Action `yaml:"actions"`
	}
	if err := readYAML(path, &f); err != nil {
		return 0, err
	}
	pages := map[string]map[string]bool{}
	for kind, sql := range map[string]string{
		"guides":  `SELECT slug FROM catalog.guide`,
		"schemes": `SELECT slug FROM catalog.scheme`,
		"deals":   `SELECT slug FROM catalog.deal`,
	} {
		rows, err := tx.Query(ctx, sql)
		if err != nil {
			return 0, err
		}
		slugs, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return 0, err
		}
		pages[kind] = map[string]bool{}
		for _, slug := range slugs {
			pages[kind][slug] = true
		}
	}
	if err := checkActions(f.Actions, pages); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM catalog.action`); err != nil {
		return 0, err
	}
	for i, a := range f.Actions {
		content, _ := json.Marshal(a)
		if _, err := tx.Exec(ctx, `INSERT INTO catalog.action (id, position, content) VALUES ($1,$2,$3)`, a.ID, i, content); err != nil {
			return 0, fmt.Errorf("action %s: %w", a.ID, err)
		}
	}
	return len(f.Actions), nil
}

// exportActions writes the plan steps in the order of the seed file. The API returns only their ids;
// the website reads the wording from this file, per language.
func exportActions(ctx context.Context, pool *pgxpool.Pool, dir string) error {
	actions, err := catalog.Actions(ctx, pool)
	if err != nil {
		return err
	}
	if actions == nil {
		actions = []catalog.Action{}
	}
	b, err := json.MarshalIndent(map[string]any{"actions": actions}, "", "  ")
	if err != nil {
		return err
	}
	target := filepath.Join(dir, "en", "actions.json")
	if err := os.WriteFile(target+".tmp", b, 0o644); err != nil {
		return err
	}
	return os.Rename(target+".tmp", target)
}
