package ingest

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"gopkg.in/yaml.v3"

	"sarvam-hackathon26/server/internal/catalog"
)

type seedSource struct {
	ID       string `yaml:"id"`
	Name     string `yaml:"name"`
	URL      string `yaml:"url"`
	Adapter  string `yaml:"adapter"`
	Interval int    `yaml:"interval_minutes"`
	Robots   string `yaml:"robots"`
}

type seedScheme struct {
	Slug             string               `yaml:"slug"`
	Name             string               `yaml:"name"`
	Body             string               `yaml:"body"`
	Category         string               `yaml:"category"`
	Status           string               `yaml:"status"`
	ValidTo          *string              `yaml:"valid_to"`
	Summary          string               `yaml:"summary"`
	Benefit          string               `yaml:"benefit"`
	EligibilityText  string               `yaml:"eligibility_text"`
	EligibilityRules any                  `yaml:"eligibility_rules"`
	HowToApply       string               `yaml:"how_to_apply"`
	PortalURL        string               `yaml:"portal_url"`
	Lookup           string               `yaml:"lookup"`
	Guide            *catalog.Guide       `yaml:"guide"`
	Glance           *catalog.Glance      `yaml:"glance"`
	NotPublished     []string             `yaml:"not_published"`
	Contact          *catalog.Contact     `yaml:"contact"`
	TeamQuestions    []string             `yaml:"team_questions"`
	Sources          []catalog.SourceLink `yaml:"sources"`
	Verification     string               `yaml:"verification"`
	WatchKeywords    []string             `yaml:"watch_keywords"`
}

type seedAlias struct {
	Term     string   `yaml:"term"`
	Also     []string `yaml:"also"`    // other spellings and names for the same goods
	Targets  []string `yaml:"targets"` // 4, 6 or 8-digit code prefixes, most likely first
	Note     string   `yaml:"note"`
	Reviewed bool     `yaml:"reviewed"` // set to true once a person has checked the mapping
}

var reAliasTarget = regexp.MustCompile(`^(\d{4}|\d{6}|\d{8})$`)

// seedAliases replaces the trade-name list with what aliases.yaml holds. The file is optional.
// A target that matches no product is reported, not loaded: it would never find anything.
func seedAliases(ctx context.Context, tx pgx.Tx, dir string) error {
	var file struct {
		Aliases []seedAlias `yaml:"aliases"`
	}
	path := filepath.Join(dir, "aliases.yaml")
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err := readYAML(path, &file); err != nil {
		return err
	}
	var products int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM catalog.product`).Scan(&products); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM catalog.product_alias`); err != nil {
		return err
	}
	loaded, skipped := 0, 0
	for _, a := range file.Aliases {
		for _, term := range append([]string{a.Term}, a.Also...) {
			term = strings.Join(strings.Fields(strings.ToLower(term)), " ")
			if term == "" {
				continue
			}
			for _, target := range a.Targets {
				if !reAliasTarget.MatchString(target) {
					return fmt.Errorf("aliases.yaml: %q has target %q; write 4, 6 or 8 digits in quotes", a.Term, target)
				}
				if products > 0 { // on a first set-up the product table is still empty; nothing to check against yet
					var ok bool
					if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM catalog.product WHERE hs_code LIKE $1 || '%')`, target).Scan(&ok); err != nil {
						return err
					}
					if !ok {
						skipped++
						slog.Warn("trade name points at a code that is not in the tariff; left out", "term", term, "target", target)
						continue
					}
				}
				if _, err := tx.Exec(ctx, `INSERT INTO catalog.product_alias (term, target, note, reviewed) VALUES ($1,$2,$3,$4)
ON CONFLICT (term, target) DO NOTHING`, term, target, a.Note, a.Reviewed); err != nil {
					return fmt.Errorf("aliases.yaml: %q: %w", a.Term, err)
				}
				loaded++
			}
		}
	}
	slog.Info("trade names loaded", "entries", len(file.Aliases), "rows", loaded, "left_out", skipped)
	return nil
}

// Seed loads sources.yaml and schemes.yaml from dir. It is safe to run repeatedly:
// a scheme gets a new version only when its curated content actually changed.
func Seed(ctx context.Context, pool *pgxpool.Pool, dir string) (schemes, newVersions int, err error) {
	var src struct {
		Sources []seedSource `yaml:"sources"`
		Lookups []seedLookup `yaml:"lookups"`
	}
	var sch struct {
		Schemes []seedScheme `yaml:"schemes"`
	}
	if err = readYAML(filepath.Join(dir, "sources.yaml"), &src); err != nil {
		return
	}
	if err = readYAML(filepath.Join(dir, "schemes.yaml"), &sch); err != nil {
		return
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return
	}
	defer tx.Rollback(ctx)

	for _, s := range src.Sources {
		_, err = tx.Exec(ctx, `
			INSERT INTO catalog.source (id, name, url, adapter, interval_minutes, robots_note)
			VALUES ($1,$2,$3,$4,$5,$6)
			ON CONFLICT (id) DO UPDATE SET name=$2, url=$3, adapter=$4, interval_minutes=$5, robots_note=$6`,
			s.ID, s.Name, s.URL, s.Adapter, s.Interval, s.Robots)
		if err != nil {
			return 0, 0, fmt.Errorf("source %s: %w", s.ID, err)
		}
	}

	if err = seedAliases(ctx, tx, dir); err != nil {
		return
	}
	if err = seedDeals(ctx, tx, dir); err != nil {
		return
	}

	for _, s := range sch.Schemes {
		c := catalog.Content{
			Summary: s.Summary, Benefit: s.Benefit, EligibilityText: s.EligibilityText,
			HowToApply: s.HowToApply, PortalURL: s.PortalURL, Sources: s.Sources, Lookup: s.Lookup, Guide: s.Guide, Glance: s.Glance, NotPublished: s.NotPublished, Contact: s.Contact, TeamQuestions: s.TeamQuestions,
		}
		if s.EligibilityRules != nil {
			if c.EligibilityRules, err = json.Marshal(s.EligibilityRules); err != nil {
				return 0, 0, fmt.Errorf("scheme %s rules: %w", s.Slug, err)
			}
		}
		if c.Sources == nil {
			c.Sources = []catalog.SourceLink{}
		}
		content, _ := json.Marshal(c)
		if s.WatchKeywords == nil {
			s.WatchKeywords = []string{}
		}

		var curVersion int
		var curContent []byte
		var curVerification string
		err = tx.QueryRow(ctx, `
			SELECT s.current_version, v.content, v.verification
			FROM catalog.scheme s JOIN catalog.scheme_version v ON v.scheme_slug=s.slug AND v.version=s.current_version
			WHERE s.slug=$1`, s.Slug).Scan(&curVersion, &curContent, &curVerification)
		switch {
		case err == pgx.ErrNoRows:
			if _, err = tx.Exec(ctx, `
				INSERT INTO catalog.scheme (slug, name, body, category, status, valid_to, watch_keywords, current_version)
				VALUES ($1,$2,$3,$4,$5,$6::date,$7,1)`,
				s.Slug, s.Name, s.Body, s.Category, s.Status, s.ValidTo, s.WatchKeywords); err != nil {
				return 0, 0, fmt.Errorf("scheme %s: %w", s.Slug, err)
			}
			curVersion = 0
		case err != nil:
			return 0, 0, fmt.Errorf("scheme %s: %w", s.Slug, err)
		default:
			if _, err = tx.Exec(ctx, `
				UPDATE catalog.scheme SET name=$2, body=$3, category=$4, status=$5, valid_to=$6::date, watch_keywords=$7, updated_at=now()
				WHERE slug=$1`,
				s.Slug, s.Name, s.Body, s.Category, s.Status, s.ValidTo, s.WatchKeywords); err != nil {
				return 0, 0, fmt.Errorf("scheme %s: %w", s.Slug, err)
			}
			if sameJSON(curContent, content) && curVerification == s.Verification {
				schemes++
				continue
			}
		}
		next := curVersion + 1
		if _, err = tx.Exec(ctx, `
			INSERT INTO catalog.scheme_version (scheme_slug, version, content, verification, created_by)
			VALUES ($1,$2,$3,$4,'seed')`, s.Slug, next, content, s.Verification); err != nil {
			return 0, 0, fmt.Errorf("scheme %s version: %w", s.Slug, err)
		}
		if _, err = tx.Exec(ctx, `UPDATE catalog.scheme SET current_version=$2 WHERE slug=$1`, s.Slug, next); err != nil {
			return 0, 0, err
		}
		schemes++
		newVersions++
	}
	// A scheme dropped from the seed file (merged or split into others) is removed, provided
	// every version of it came from the seed: anything edited by a reviewer is left alone.
	slugs := make([]string, 0, len(sch.Schemes))
	for _, s := range sch.Schemes {
		slugs = append(slugs, s.Slug)
	}
	const gone = `slug <> ALL($1) AND NOT EXISTS (SELECT 1 FROM catalog.scheme_version v WHERE v.scheme_slug = slug AND v.created_by <> 'seed')`
	if _, err = tx.Exec(ctx, `DELETE FROM catalog.scheme_version WHERE scheme_slug IN (SELECT slug FROM catalog.scheme WHERE `+gone+`)`, slugs); err != nil {
		return 0, 0, err
	}
	if _, err = tx.Exec(ctx, `DELETE FROM catalog.scheme s WHERE NOT EXISTS (SELECT 1 FROM catalog.scheme_version v WHERE v.scheme_slug = s.slug)`); err != nil {
		return 0, 0, err
	}
	if _, err = seedGuides(ctx, tx, dir); err != nil {
		return 0, 0, err
	}
	if err = seedMatching(ctx, tx, dir); err != nil {
		return 0, 0, err
	}
	actions, err := seedActions(ctx, tx, dir)
	if err != nil {
		return 0, 0, err
	}
	slog.Info("plan steps loaded", "actions", actions)
	licences, err := seedLicences(ctx, tx, dir)
	if err != nil {
		return 0, 0, err
	}
	notes, err := seedNoticeNotes(ctx, tx, dir)
	if err != nil {
		return 0, 0, err
	}
	links, err := linkNotices(ctx, tx)
	if err != nil {
		return 0, 0, err
	}
	positions, conflicts, err := reconcilePositions(ctx, tx)
	if err != nil {
		return 0, 0, err
	}
	slog.Info("licences loaded", "licences", licences, "notice_notes", notes, "notice_links", links, "export_positions", positions, "conflicts_filed", conflicts)
	if err := tx.Commit(ctx); err != nil {
		return 0, 0, err
	}
	if _, err := seedHeadings(ctx, pool, dir); err != nil {
		return 0, 0, err
	}
	return schemes, newVersions, nil
}

func readYAML(path string, into any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true) // a typo in a seed file is an error, not a silently dropped field
	if err := dec.Decode(into); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

func sameJSON(a, b []byte) bool {
	var x, y any
	if json.Unmarshal(a, &x) != nil || json.Unmarshal(b, &y) != nil {
		return false
	}
	ax, _ := json.Marshal(x)
	by, _ := json.Marshal(y)
	return bytes.Equal(ax, by)
}

// seedHeadings loads the HS heading names from hs-headings.csv, if the file is there.
func seedHeadings(ctx context.Context, pool *pgxpool.Pool, dir string) (int, error) {
	f, err := os.Open(filepath.Join(dir, "hs-headings.csv"))
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	defer f.Close()
	r := csv.NewReader(f)
	r.Comment = '#'
	recs, err := r.ReadAll()
	if err != nil {
		return 0, fmt.Errorf("hs-headings.csv: %w", err)
	}
	var rows [][]any
	for i, rec := range recs {
		if i == 0 || len(rec) < 2 {
			continue // header
		}
		rows = append(rows, []any{rec[0], rec[1]})
	}
	if len(rows) < 1000 {
		return 0, fmt.Errorf("hs-headings.csv: only %d rows; refusing to replace the list", len(rows))
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `DELETE FROM catalog.hs_heading`); err != nil {
		return 0, err
	}
	if _, err := tx.CopyFrom(ctx, pgx.Identifier{"catalog", "hs_heading"}, []string{"code", "description"}, pgx.CopyFromRows(rows)); err != nil {
		return 0, err
	}
	return len(rows), tx.Commit(ctx)
}

// seedMatching loads matching.yaml: the conditions under which each scheme is suggested.
// Every scheme must have an entry, so a new scheme cannot be added without deciding when it applies.
func seedMatching(ctx context.Context, tx pgx.Tx, dir string) error {
	var cfg struct {
		Matching map[string]catalog.Match `yaml:"matching"`
	}
	if err := readYAML(filepath.Join(dir, "matching.yaml"), &cfg); err != nil {
		return err
	}
	rows, err := tx.Query(ctx, `SELECT slug FROM catalog.scheme ORDER BY slug`)
	if err != nil {
		return err
	}
	slugs, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	known := map[string]bool{}
	for _, slug := range slugs {
		known[slug] = true
		m, ok := cfg.Matching[slug]
		if !ok {
			return fmt.Errorf("matching.yaml: no entry for scheme %q", slug)
		}
		if !m.AgencyOnly && (len(m.Sells) == 0 || (m.Starting == 0 && m.Exporting == 0)) {
			return fmt.Errorf("matching.yaml: %s needs `sells` and at least one of `starting`, `exporting`", slug)
		}
		if m.Product != "" && m.Product != "linked" && m.Product != "linked_if_known" {
			return fmt.Errorf("matching.yaml: %s has unknown product rule %q", slug, m.Product)
		}
		raw, _ := json.Marshal(m)
		if _, err := tx.Exec(ctx, `UPDATE catalog.scheme SET match=$2 WHERE slug=$1`, slug, raw); err != nil {
			return err
		}
	}
	for slug := range cfg.Matching {
		if !known[slug] {
			return fmt.Errorf("matching.yaml: %q is not a scheme in schemes.yaml", slug)
		}
	}
	return nil
}
