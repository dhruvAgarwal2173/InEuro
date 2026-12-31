package ingest

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"sarvam-hackathon26/server/internal/catalog"
)

// reconcilePositions rebuilds catalog.export_position: for every six- and eight-digit code of the
// tariff schedule that a rule row or a linked notice is about, the facts reconciled into one
// position (Reconcile). Disagreements it could not settle are filed in catalog.review_item.
// Called after the links are rebuilt: by each seed, and whenever the watcher stores a new notice.
func reconcilePositions(ctx context.Context, tx pgx.Tx) (positions, conflicts int, err error) {
	facts, err := exportFacts(ctx, tx)
	if err != nil {
		return 0, 0, err
	}
	rows, err := tx.Query(ctx, `SELECT code, description FROM catalog.tariff_line WHERE length(code) = 8 ORDER BY code`)
	if err != nil {
		return 0, 0, err
	}
	var lines []string
	called := map[string]string{} // an eight-digit line -> what the schedule calls it
	for rows.Next() {
		var code, description string
		if err := rows.Scan(&code, &description); err != nil {
			return 0, 0, err
		}
		lines = append(lines, code)
		called[code] = itemName(description)
	}
	if err := rows.Err(); err != nil {
		return 0, 0, err
	}
	items := map[string][]string{} // six digits -> its eight-digit lines
	var targets []string
	for _, c := range lines {
		if _, ok := items[c[:6]]; !ok {
			targets = append(targets, c[:6])
		}
		items[c[:6]] = append(items[c[:6]], c)
		targets = append(targets, c)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM catalog.export_position`); err != nil {
		return 0, 0, err
	}
	filed := map[string]bool{}
	titles := []string{}
	for _, code := range targets {
		var about []Fact
		for _, f := range facts {
			if strings.HasPrefix(code, f.Prefix) || strings.HasPrefix(f.Prefix, code) {
				about = append(about, f)
			}
		}
		if len(about) == 0 {
			continue
		}
		pos, found := Reconcile(code, about, "", items[code])
		for i, f := range pos.Facts {
			for _, c := range f.Codes {
				if name := called[c]; name != "" && len(pos.Facts[i].Goods) < 4 {
					pos.Facts[i].Goods = append(pos.Facts[i].Goods, name)
				}
			}
		}
		if len(pos.Facts)+len(pos.Pending) > 0 {
			content, _ := json.Marshal(struct {
				Facts   []Fact `json:"facts"`
				Pending []Fact `json:"pending"`
			}{pos.Facts, pos.Pending})
			if _, err := tx.Exec(ctx, `INSERT INTO catalog.export_position (code, status, content) VALUES ($1,$2,$3)`, code, pos.Status, content); err != nil {
				return 0, 0, fmt.Errorf("export position of %s: %w", code, err)
			}
			positions++
		}
		for _, c := range found {
			if filed[c.Why+c.Detail] { // one disagreement shows under many codes: file it once
				continue
			}
			filed[c.Why+c.Detail] = true
			detail, _ := json.Marshal(map[string]any{"why": c.Why, "first_code": c.Code})
			var item *int64
			if c.ItemID != 0 {
				item = &c.ItemID
			}
			titles = append(titles, c.Detail)
			// A disagreement already filed keeps its row, open or settled: the same one is not asked twice.
			tag, err := tx.Exec(ctx, `
				INSERT INTO catalog.review_item (kind, source_item_id, title, detail)
				SELECT 'rule_conflict', $1, $2::text, $3
				WHERE NOT EXISTS (SELECT 1 FROM catalog.review_item WHERE kind = 'rule_conflict' AND title = $2::text)`, item, c.Detail, detail)
			if err != nil {
				return 0, 0, err
			}
			conflicts += int(tag.RowsAffected())
		}
	}
	// an open disagreement the facts no longer show is over
	if _, err := tx.Exec(ctx, `DELETE FROM catalog.review_item WHERE kind = 'rule_conflict' AND status = 'open' AND NOT (title = ANY($1::text[]))`, titles); err != nil {
		return 0, 0, err
	}
	return positions, conflicts, nil
}

// itemName is the last part of a tariff line's description ("Whole plant, stem and wood: Agarwood" -> "Agarwood"),
// which is the part that tells it from its neighbours. At most 80 characters.
func itemName(description string) string {
	name := strings.TrimSpace(description)
	if i := strings.LastIndex(name, ":"); i >= 0 && i < len(name)-1 {
		name = strings.TrimSpace(name[i+1:])
	}
	name = strings.TrimLeft(name, "- ")
	if r := []rune(name); len(r) > 80 {
		name = strings.TrimSpace(string(r[:80])) + "…"
	}
	return name
}

// exportFacts reads every fact there is to reconcile: the rule rows with each of their codes, and
// the linked notices with each of theirs. A notice a later one replaced is left out (rule 1).
func exportFacts(ctx context.Context, tx pgx.Tx) ([]Fact, error) {
	var facts []Fact
	rows, err := tx.Query(ctx, `
		SELECT lp.hs_prefix, l.content FROM catalog.licence l
		JOIN catalog.licence_product lp ON lp.licence_id = l.id
		WHERE l.need = 'policy' ORDER BY l.position, lp.hs_prefix`)
	if err != nil {
		return nil, err
	}
	type ruleRow struct {
		Prefix  string
		Content []byte
	}
	rules, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (ruleRow, error) {
		var x ruleRow
		return x, r.Scan(&x.Prefix, &x.Content)
	})
	if err != nil {
		return nil, err
	}
	for _, r := range rules {
		var l catalog.Licence
		if err := json.Unmarshal(r.Content, &l); err != nil {
			return nil, err
		}
		day, err := time.Parse("2 Jan 2006", l.Checked)
		if err != nil {
			return nil, fmt.Errorf("licences.yaml: %s: checked %q is not a day like \"31 Dec 2026\"", l.ID, l.Checked)
		}
		facts = append(facts, Fact{Kind: "rule", Prefix: r.Prefix, Status: l.Status, Says: l.Text, Date: day.Format("2006-01-02"), LicenceID: l.ID, Look: l.Look, Do: l.Conditions, Title: l.Source.Title, URL: l.Source.URL})
	}
	rows, err = tx.Query(ctx, `
		SELECT np.hs_prefix, coalesce(np.licence_id, ''), i.id, i.number, to_char(i.item_date, 'YYYY-MM-DD'), i.title, i.url,
		       coalesce(nn.status, ''), coalesce(nn.says, ''), to_char(i.first_seen_at, 'YYYY-MM-DD'),
		       coalesce(nn.look, ''), coalesce(nn.conditions, '{}')
		FROM catalog.notice_product np
		JOIN catalog.source_item i ON i.id = np.source_item_id
		LEFT JOIN catalog.notice_note nn ON nn.source_item_id = i.id
		WHERE i.item_date IS NOT NULL AND i.url LIKE 'https://%' AND coalesce(nn.replaced_by, '') = ''
		ORDER BY i.item_date DESC, i.id, np.hs_prefix`)
	if err != nil {
		return nil, err
	}
	notices, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Fact, error) {
		f := Fact{Kind: "notice"}
		return f, r.Scan(&f.Prefix, &f.LicenceID, &f.ItemID, &f.Number, &f.Date, &f.Title, &f.URL, &f.Status, &f.Says, &f.Seen, &f.Look, &f.Do)
	})
	if err != nil {
		return nil, err
	}
	facts = append(facts, notices...)
	sort.SliceStable(facts, func(i, j int) bool { return facts[i].Prefix < facts[j].Prefix })
	return facts, nil
}
