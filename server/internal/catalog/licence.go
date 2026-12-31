package catalog

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"
)

// Licence is one thing a product needs before it can be exported, beyond the IEC
// (data/seed/licences.yaml).
type Licence struct {
	ID string `json:"id" yaml:"id"`
	// Need says how binding it is:
	//   law      the goods cannot be exported without it
	//   benefits needed only to claim scheme benefits
	//   buyer    asked for by the importing country or the buyer, not by Indian export law
	//   policy   no licence: the export rule for these goods changes often and must be read first
	Need     string   `json:"need" yaml:"need"`
	Name     string   `json:"name" yaml:"name"`
	Body     string   `json:"body" yaml:"body"`                       // who issues it
	Text     string   `json:"text" yaml:"text"`                       // one or two plain sentences
	Products []string `json:"products" yaml:"products"`               // tariff codes it is for: 2, 4, 6 or 8 digits
	Watch    []string `json:"watch,omitempty" yaml:"watch,omitempty"` // policy rows: words in a notice title that mean these goods
	Link     Outside  `json:"link" yaml:"link"`                       // the issuing body's own page on getting it
	Check    *Outside `json:"check,omitempty" yaml:"check,omitempty"` // an official public page where one can be looked up
	// Relay names a lookup this site can run from its own page (server/internal/lookup). Empty: the check link is opened instead.
	Relay string `json:"relay,omitempty" yaml:"relay,omitempty"`
	// Status is for policy rows only: the export policy of the goods as the row describes it
	// (free | free_with_conditions | restricted | prohibited | mixed). It is what the row brings to
	// the reconciled position of a product (catalog.export_position).
	Status string `json:"status,omitempty" yaml:"status,omitempty"`
	// Policy rows only. Look: where in the source the rule is printed. Conditions: what the rule
	// asks the exporter to do, at most three short sentences.
	Look       string   `json:"look,omitempty" yaml:"look,omitempty"`
	Conditions []string `json:"conditions,omitempty" yaml:"conditions,omitempty"`
	// When is set on a row that is not tied to tariff codes: it applies to every product whose
	// reconciled export position has this status ("restricted": the DGFT export authorisation).
	When    string     `json:"when,omitempty" yaml:"when,omitempty"`
	Source  SourceLink `json:"source" yaml:"source"`   // where the rule is written
	Checked string     `json:"checked" yaml:"checked"` // the day the source was read, "31 Dec 2026"
}

// Outside is a link to an official page outside this site.
type Outside struct {
	Label string `json:"label" yaml:"label"`
	URL   string `json:"url" yaml:"url"`
}

// Licences returns every row in the order of the seed file.
func Licences(ctx context.Context, db DB) ([]Licence, error) {
	rows, err := db.Query(ctx, `SELECT content FROM catalog.licence ORDER BY position`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Licence, error) {
		var raw []byte
		var l Licence
		if err := r.Scan(&raw); err != nil {
			return l, err
		}
		return l, json.Unmarshal(raw, &l)
	})
}

// LicenceHit says that a licence is for one of the codes asked about.
type LicenceHit struct {
	ID, Need, Code string
	// Some: the licence is stated only for narrower codes than the one asked about, and they do
	// not cover every line the schedule has under it: it is for some kinds of the product.
	Some bool
}

// LicencesFor returns the licences whose products include each code (six or eight digits),
// in the order of the seed file. A licence stated for a narrower code than the one asked about
// (an eight-digit item under a six-digit product) is included: it is for some kinds of that product.
func LicencesFor(ctx context.Context, db DB, codes []string) ([]LicenceHit, error) {
	rows, err := db.Query(ctx, `
		SELECT l.id, l.need, c.code,
		       bool_and(length(lp.hs_prefix) > length(c.code)) AND EXISTS (
		         SELECT 1 FROM catalog.tariff_line t
		         WHERE length(t.code) = 8 AND left(t.code, length(c.code)) = c.code AND NOT EXISTS (
		           SELECT 1 FROM catalog.licence_product o
		           WHERE o.licence_id = l.id AND left(t.code, length(o.hs_prefix)) = o.hs_prefix))
		FROM unnest($1::text[]) AS c(code)
		JOIN catalog.licence_product lp
		  ON left(c.code, length(lp.hs_prefix)) = lp.hs_prefix OR left(lp.hs_prefix, length(c.code)) = c.code
		JOIN catalog.licence l ON l.id = lp.licence_id
		GROUP BY l.id, l.need, c.code, l.position
		ORDER BY l.position, c.code`, codes)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (LicenceHit, error) {
		var h LicenceHit
		return h, r.Scan(&h.ID, &h.Need, &h.Code, &h.Some)
	})
}

// PolicyNotice is an official notice about the export policy of one of the codes asked about.
type PolicyNotice struct {
	Number string `json:"number"`
	Date   string `json:"date"` // YYYY-MM-DD
	Title  string `json:"title"`
	URL    string `json:"url"`
	Code   string `json:"-"`
	// What the notice decided, read by hand (catalog.notice_note). Empty when nobody has read it yet.
	Status string `json:"-"`
	Says   string `json:"-"`
}

// NoticesFor returns the export-policy notices dated on or after `since` (YYYY-MM-DD) that are
// about each code, newest first. A notice linked at a finer level than the code asked about
// (an eight-digit item under a six-digit product) is included: it may be about that product.
// A notice that a later one replaced (catalog.notice_note.replaced_by) is left out.
func NoticesFor(ctx context.Context, db DB, codes []string, since string) ([]PolicyNotice, error) {
	rows, err := db.Query(ctx, `
		SELECT DISTINCT i.number, to_char(i.item_date, 'YYYY-MM-DD'), i.title, i.url, c.code, i.item_date,
		       coalesce(nn.status, ''), coalesce(nn.says, '')
		FROM unnest($1::text[]) AS c(code)
		JOIN catalog.notice_product np
		  ON left(c.code, length(np.hs_prefix)) = np.hs_prefix OR left(np.hs_prefix, length(c.code)) = c.code
		JOIN catalog.source_item i ON i.id = np.source_item_id
		LEFT JOIN catalog.notice_note nn ON nn.source_item_id = i.id
		WHERE i.item_date >= $2::date AND i.url LIKE 'https://%'
		  AND coalesce(nn.replaced_by, '') = '' -- a notice a later one replaced says nothing about today
		ORDER BY i.item_date DESC, i.number DESC, i.title, c.code`, codes, since)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (PolicyNotice, error) {
		var n PolicyNotice
		var d any
		return n, r.Scan(&n.Number, &n.Date, &n.Title, &n.URL, &n.Code, &d, &n.Status, &n.Says)
	})
}
