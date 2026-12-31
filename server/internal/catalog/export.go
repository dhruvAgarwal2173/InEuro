package catalog

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"
)

// ExportFact is one thing known about the export of the goods under Prefix: a rule row of our
// own, or a notice DGFT published. See server/internal/ingest/reconcile.go.
type ExportFact struct {
	Kind   string `json:"kind"`            // rule | notice
	Scope  string `json:"scope,omitempty"` // all | some kinds of the product asked about
	Prefix string `json:"prefix"`          // the tariff code it is stated for: 2, 4, 6 or 8 digits
	// When Scope is "some": the narrower codes it is stated for, and what the schedule calls them.
	Codes     []string `json:"codes,omitempty"`
	Goods     []string `json:"goods,omitempty"`
	Status    string   `json:"status,omitempty"`     // free | free_with_conditions | restricted | prohibited | mixed | other; "" when not read
	Says      string   `json:"says,omitempty"`       // what it means, in one or two plain sentences; "" when not read
	Date      string   `json:"date"`                 // YYYY-MM-DD: the notice's date, or the day the rule row was checked
	Number    string   `json:"number,omitempty"`     // a notice's number
	Title     string   `json:"title,omitempty"`      // a notice's title, as published; a rule row's source, named
	URL       string   `json:"url,omitempty"`        // where it is published: the notice, or a rule row's source
	Look      string   `json:"look,omitempty"`       // where in the source the decision is printed, a short phrase
	Do        []string `json:"do,omitempty"`         // what it asks the exporter to do, when it sets conditions
	LicenceID string   `json:"licence_id,omitempty"` // a rule row's id; on a notice, the rule row its title points to
	ItemID    int64    `json:"-"`                    // a notice's catalog.source_item id
	Seen      string   `json:"-"`                    // YYYY-MM-DD: the day we first held a notice
}

// ExportPosition is the reconciled position of one tariff code.
type ExportPosition struct {
	Code string `json:"code"`
	// free | free_with_conditions | restricted | prohibited | varies | "" (nothing read says whether the goods may be exported)
	Status  string       `json:"status"`
	Facts   []ExportFact `json:"facts"`   // reconciled and read, the one that decides first
	Pending []ExportFact `json:"pending"` // notices nobody has read yet, newest first
}

// ExportPositions returns the saved position of each code that has one, in the order asked.
// An eight-digit code that is not a line of the schedule we hold takes the position of its
// six-digit product, returned under the code asked.
// Unread notices dated before `since` (YYYY-MM-DD) are left out: too old to mention.
func ExportPositions(ctx context.Context, db DB, codes []string, since string) ([]ExportPosition, error) {
	rows, err := db.Query(ctx, `
		SELECT c.code, p.status, p.content
		FROM unnest($1::text[]) WITH ORDINALITY AS c(code, n)
		JOIN catalog.export_position p ON p.code = c.code
		  OR (length(c.code) = 8 AND p.code = left(c.code, 6)
		      AND NOT EXISTS (SELECT 1 FROM catalog.tariff_line t WHERE t.code = c.code))
		ORDER BY c.n`, codes)
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (ExportPosition, error) {
		var p ExportPosition
		var content []byte
		if err := r.Scan(&p.Code, &p.Status, &content); err != nil {
			return p, err
		}
		return p, json.Unmarshal(content, &p)
	})
	if err != nil {
		return nil, err
	}
	out := list[:0]
	for _, p := range list {
		recent := []ExportFact{}
		for _, f := range p.Pending {
			if f.Date >= since {
				recent = append(recent, f)
			}
		}
		p.Pending = recent
		if p.Facts == nil {
			p.Facts = []ExportFact{}
		}
		if len(p.Facts)+len(p.Pending) > 0 {
			out = append(out, p)
		}
	}
	return out, nil
}
