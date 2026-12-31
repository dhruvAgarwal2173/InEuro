package ingest

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"sarvam-hackathon26/server/internal/catalog"
)

// What a product needs before export, beyond the IEC (data/seed/licences.yaml), and the link
// from DGFT's export-policy notices to the products they are about.

var (
	licenceNeeds = []string{"law", "benefits", "buyer", "policy"}
	// Relays are the official lookups the site can run from its own page (server/internal/lookup).
	licenceRelays = []string{"drug-licence"}
	rePrefix      = regexp.MustCompile(`^([0-9]{2}|[0-9]{4}|[0-9]{6}|[0-9]{8})$`)
	reHTTPS       = regexp.MustCompile(`^https://[^\s]+$`)
)

// checkLicences refuses a file that would mislead a reader: see data/seed/licences.yaml for the rules.
func checkLicences(list []catalog.Licence) error {
	seen := map[string]bool{}
	for _, l := range list {
		at := "licences.yaml: " + l.ID
		if !reActionID.MatchString(l.ID) {
			return fmt.Errorf("licences.yaml: id %q: use lower-case letters, digits and dashes", l.ID)
		}
		if seen[l.ID] {
			return fmt.Errorf("licences.yaml: id %q is used twice", l.ID)
		}
		seen[l.ID] = true
		if !oneOf(licenceNeeds, l.Need) {
			return fmt.Errorf("%s has need %q; write law, benefits, buyer or policy", at, l.Need)
		}
		if strings.TrimSpace(l.Name) == "" || strings.TrimSpace(l.Text) == "" {
			return fmt.Errorf("%s needs `name` and `text`", at)
		}
		if l.When != "" && (l.When != "restricted" || l.Need != "law" || len(l.Products) > 0) {
			return fmt.Errorf("%s: `when` can only be restricted, on a row with need law and no products", at)
		}
		if len(l.Products) == 0 && l.When == "" {
			return fmt.Errorf("%s needs `products`: the tariff codes it is for", at)
		}
		if (l.Look != "" || len(l.Conditions) > 0) && l.Need != "policy" {
			return fmt.Errorf("%s: `look` and `conditions` are for policy rows", at)
		}
		if err := checkPointer(at, l.Look, l.Conditions); err != nil {
			return err
		}
		for _, p := range l.Products {
			if !rePrefix.MatchString(p) {
				return fmt.Errorf("%s: product %q must be 2, 4, 6 or 8 digits, in quotes", at, p)
			}
		}
		if l.Link.Label == "" || !reHTTPS.MatchString(l.Link.URL) {
			return fmt.Errorf("%s needs a `link` with `label` and an https `url`", at)
		}
		if l.Check != nil && (l.Check.Label == "" || !reHTTPS.MatchString(l.Check.URL)) {
			return fmt.Errorf("%s: `check` needs `label` and an https `url`", at)
		}
		if l.Relay != "" && (!oneOf(licenceRelays, l.Relay) || l.Check == nil) {
			return fmt.Errorf("%s: relay %q is not one this site can run, or `check` is missing", at, l.Relay)
		}
		if l.Source.Title == "" || !reHTTPS.MatchString(l.Source.URL) || l.Checked == "" {
			return fmt.Errorf("%s needs `source` (title and https url) and `checked`: where the rule is written and the day it was read", at)
		}
		if (l.Need == "policy") != (l.Status != "") {
			return fmt.Errorf("%s: `status` is for policy rows, and every policy row needs one", at)
		}
		if l.Status != "" && !oneOf([]string{"free", "free_with_conditions", "restricted", "prohibited", "mixed"}, l.Status) {
			return fmt.Errorf("%s: status %q is not free, free_with_conditions, restricted, prohibited or mixed", at, l.Status)
		}
		if l.Need == "policy" {
			if l.Body != "" {
				return fmt.Errorf("%s is a policy row: it has no issuing `body`", at)
			}
		} else {
			if strings.TrimSpace(l.Body) == "" {
				return fmt.Errorf("%s needs `body`: who issues it", at)
			}
			if len(l.Watch) > 0 {
				return fmt.Errorf("%s: `watch` is only for policy rows", at)
			}
		}
		for _, w := range l.Watch {
			if len(strings.TrimSpace(w)) < 3 {
				return fmt.Errorf("%s: watch word %q is too short to match safely", at, w)
			}
		}
	}
	return nil
}

func oneOf(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// seedLicences replaces the licence rows with the contents of licences.yaml. The file is optional.
func seedLicences(ctx context.Context, tx pgx.Tx, dir string) (int, error) {
	path := filepath.Join(dir, "licences.yaml")
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return 0, nil
	}
	var f struct {
		Licences []catalog.Licence `yaml:"licences"`
	}
	if err := readYAML(path, &f); err != nil {
		return 0, err
	}
	if err := checkLicences(f.Licences); err != nil {
		return 0, err
	}
	// The tariff schedule says which codes exist. Before it is first downloaded there is nothing
	// to check against, so the product links wait for the next seed.
	rows, err := tx.Query(ctx, `SELECT code FROM catalog.tariff_line`)
	if err != nil {
		return 0, err
	}
	codes, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return 0, err
	}
	known := map[string]bool{}
	for _, c := range codes {
		known[c] = true
	}
	if len(known) == 0 {
		slog.Warn("licences: the tariff schedule is not loaded yet, so no product is linked. Run `make tariff`, then `make seed` again")
	}
	if _, err := tx.Exec(ctx, `DELETE FROM catalog.licence`); err != nil { // also clears licence_product and the notice links made through a row
		return 0, err
	}
	for i, l := range f.Licences {
		content, _ := json.Marshal(l)
		if _, err := tx.Exec(ctx, `INSERT INTO catalog.licence (id, position, need, content) VALUES ($1,$2,$3,$4)`, l.ID, i, l.Need, content); err != nil {
			return 0, fmt.Errorf("licence %s: %w", l.ID, err)
		}
		for _, p := range l.Products {
			if len(known) == 0 {
				continue
			}
			if !known[p] {
				return 0, fmt.Errorf("licences.yaml: %s names product %q, which is not a code in India's tariff schedule", l.ID, p)
			}
			if _, err := tx.Exec(ctx, `INSERT INTO catalog.licence_product (licence_id, hs_prefix) VALUES ($1,$2) ON CONFLICT DO NOTHING`, l.ID, p); err != nil {
				return 0, fmt.Errorf("licence %s, product %s: %w", l.ID, p, err)
			}
		}
	}
	return len(f.Licences), nil
}

// exportLicences writes the rows in the order of the seed file. The API returns only their ids;
// the website reads the wording from this file.
func exportLicences(ctx context.Context, pool *pgxpool.Pool, dir string) error {
	list, err := catalog.Licences(ctx, pool)
	if err != nil {
		return err
	}
	if list == nil {
		list = []catalog.Licence{}
	}
	b, err := json.MarshalIndent(map[string]any{"licences": list}, "", "  ")
	if err != nil {
		return err
	}
	target := filepath.Join(dir, "en", "licences.json")
	if err := os.WriteFile(target+".tmp", b, 0o644); err != nil {
		return err
	}
	return os.Rename(target+".tmp", target)
}

var (
	// A notice is about export policy when its title says so. Import-policy notices are not ours.
	reExportPolicy = regexp.MustCompile(`(?i)\bexport\s+policy\b`)
	// "HS Code 1101", "HSN 1006", "Exim Code 170114", "(HS 44013100)", and lists: "HS Codes 1101 and 1102".
	// "ITC (HS) 2022" does not match: the bracket closes before the year.
	reTitleCodes = regexp.MustCompile(`(?i)\b(?:HSN|HS|Exim)(?:\s+Codes?)?\s*:?\s+([0-9]{4,8}(?:\s*(?:,|and|&)\s*[0-9]{4,8})*)`)
	reTitleChap  = regexp.MustCompile(`(?i)\bChapter[\s-]*([0-9]{1,2})\b`)
	reDigits     = regexp.MustCompile(`[0-9]+`)
)

// TitleCodes reads the tariff codes an export-policy notice is about out of its title: the codes
// printed in it, or failing those the chapter it names. Nil when the title is not about export
// policy or names neither. Pure.
func TitleCodes(title string) []string {
	if !reExportPolicy.MatchString(title) {
		return nil
	}
	set := map[string]bool{}
	for _, m := range reTitleCodes.FindAllStringSubmatch(title, -1) {
		for _, d := range reDigits.FindAllString(m[1], -1) {
			if len(d) == 4 || len(d) == 6 || len(d) == 8 {
				set[d] = true
			}
		}
	}
	if len(set) == 0 {
		for _, m := range reTitleChap.FindAllStringSubmatch(title, -1) {
			if n := m[1]; n != "0" && n != "00" {
				set[fmt.Sprintf("%02s", n)] = true
			}
		}
	}
	out := make([]string, 0, len(set))
	for c := range set {
		out = append(out, strings.ReplaceAll(c, " ", "0"))
	}
	sort.Strings(out)
	return out
}

// TitleWatches reports whether an export-policy notice's title has one of the watch words as a
// whole word. Pure.
func TitleWatches(title string, words []string) bool {
	if !reExportPolicy.MatchString(title) {
		return false
	}
	low := strings.ToLower(title)
	for _, w := range words {
		w = strings.ToLower(strings.TrimSpace(w))
		if w == "" {
			continue
		}
		for from := 0; ; {
			i := strings.Index(low[from:], w)
			if i < 0 {
				break
			}
			start, end := from+i, from+i+len(w)
			if (start == 0 || !isWord(low[start-1])) && (end == len(low) || !isWord(low[end])) {
				return true
			}
			from = end
		}
	}
	return false
}

func isWord(b byte) bool { return b >= 'a' && b <= 'z' || b >= '0' && b <= '9' }

// linkNotices rebuilds catalog.notice_product from the titles of every notice held and the
// policy rows of catalog.licence. Cheap (a few hundred titles), so it is redone whole after a
// seed and whenever the watcher finds a new notice.
func linkNotices(ctx context.Context, tx pgx.Tx) (int, error) {
	type item struct {
		ID    int64
		Title string
	}
	// A notice that has been read by hand is about the codes it prints, not the ones its title suggests.
	read, err := joinNoticeNotes(ctx, tx)
	if err != nil {
		return 0, err
	}
	// Every notice whose title says it is about export policy, and every notice that has been read by hand.
	// When DGFT lists one number and date twice, the note is on one of the two; the other is left out
	// altogether, so it cannot bring back a replaced notice or show the same notice without its sentence.
	rows, err := tx.Query(ctx, `SELECT id, title FROM catalog.source_item i
		WHERE (title ~* 'export\s+policy'
		   OR EXISTS (SELECT 1 FROM catalog.notice_note nn WHERE nn.number = i.number AND nn.item_date = i.item_date AND i.source_id = 'dgft-notifications'))
		  AND NOT EXISTS (SELECT 1 FROM catalog.notice_note nn WHERE i.source_id = 'dgft-notifications' AND nn.number = i.number
		                  AND nn.item_date = i.item_date AND nn.source_item_id IS DISTINCT FROM i.id)`)
	if err != nil {
		return 0, err
	}
	items, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (item, error) {
		var it item
		return it, r.Scan(&it.ID, &it.Title)
	})
	if err != nil {
		return 0, err
	}
	rows, err = tx.Query(ctx, `SELECT content FROM catalog.licence WHERE need = 'policy' ORDER BY position`)
	if err != nil {
		return 0, err
	}
	raws, err := pgx.CollectRows(rows, pgx.RowTo[[]byte])
	if err != nil {
		return 0, err
	}
	var policies []catalog.Licence
	for _, raw := range raws {
		var l catalog.Licence
		if err := json.Unmarshal(raw, &l); err != nil {
			return 0, err
		}
		policies = append(policies, l)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM catalog.notice_product`); err != nil {
		return 0, err
	}
	n := 0
	for _, it := range items {
		if codes, ok := read[it.ID]; ok {
			// keep the policy row the title points to, so the notice still shows with that rule
			var row *string
			for _, l := range policies {
				if TitleWatches(it.Title, l.Watch) {
					id := l.ID
					row = &id
					break
				}
			}
			for _, code := range codes {
				tag, err := tx.Exec(ctx, `INSERT INTO catalog.notice_product (source_item_id, hs_prefix, licence_id) VALUES ($1,$2,$3) ON CONFLICT DO NOTHING`, it.ID, code, row)
				if err != nil {
					return 0, err
				}
				n += int(tag.RowsAffected())
			}
			continue
		}
		for _, code := range TitleCodes(it.Title) {
			tag, err := tx.Exec(ctx, `INSERT INTO catalog.notice_product (source_item_id, hs_prefix) VALUES ($1,$2) ON CONFLICT DO NOTHING`, it.ID, code)
			if err != nil {
				return 0, err
			}
			n += int(tag.RowsAffected())
		}
		for _, l := range policies {
			if !TitleWatches(it.Title, l.Watch) {
				continue
			}
			for _, code := range l.Products {
				tag, err := tx.Exec(ctx, `INSERT INTO catalog.notice_product (source_item_id, hs_prefix, licence_id) VALUES ($1,$2,$3) ON CONFLICT DO NOTHING`, it.ID, code, l.ID)
				if err != nil {
					return 0, err
				}
				n += int(tag.RowsAffected())
			}
		}
	}
	return n, nil
}
