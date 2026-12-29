// Package catalog is the scheme catalogue: types and queries shared by the api and ingest services.
package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"
)

// DB is satisfied by a pool, a connection or a transaction.
type DB interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

type SourceLink struct {
	Title string `json:"title" yaml:"title"`
	URL   string `json:"url" yaml:"url"`
}

// Step is one stage of a how-to guide. Fields lists what the official form asks for at this
// stage, in order, so the user can prepare every answer before opening the government site.
type Step struct {
	Title  string      `json:"title" yaml:"title"`
	Text   string      `json:"text" yaml:"text"`
	Where  string      `json:"where,omitempty" yaml:"where"` // the site or screen this step happens on
	Fields []StepField `json:"fields,omitempty" yaml:"fields"`
	Link   *StepLink   `json:"link,omitempty" yaml:"link"`
}

// StepLink points to another page of the site (href has no language prefix) or to an https address.
type StepLink struct {
	Label string `json:"label" yaml:"label"`
	Href  string `json:"href" yaml:"href"`
}

type StepField struct {
	Label string `json:"label" yaml:"label"` // as printed on the official form
	Help  string `json:"help" yaml:"help"`   // what to enter, in plain words
}

// Guide is the on-site walkthrough for a scheme.
type Guide struct {
	Prerequisites []string `json:"prerequisites,omitempty" yaml:"prerequisites"`
	Documents     []string `json:"documents,omitempty" yaml:"documents"`
	Steps         []Step   `json:"steps,omitempty" yaml:"steps"`
}

// Contact is the official helpdesk for a scheme or procedure.
type Contact struct {
	Name  string `json:"name" yaml:"name"`
	Phone string `json:"phone" yaml:"phone"`
	Email string `json:"email" yaml:"email"`
}

// Glance is the short card at the top of a scheme page: the few things worth remembering,
// each written from the scheme's own longer text.
type Glance struct {
	Gets      string   `json:"gets" yaml:"gets"`             // what the business gets, one sentence
	Who       string   `json:"who" yaml:"who"`               // who can get it, one sentence
	FirstStep string   `json:"first_step" yaml:"first_step"` // the first thing to do
	KeyPoints []string `json:"key_points" yaml:"key_points"` // three to five things to keep in mind
}

// Content is the versioned body of a scheme, stored as JSON in catalog.scheme_version.
type Content struct {
	Summary          string          `json:"summary"`
	Benefit          string          `json:"benefit"`
	EligibilityText  string          `json:"eligibility_text"`
	EligibilityRules json.RawMessage `json:"eligibility_rules,omitempty"`
	HowToApply       string          `json:"how_to_apply"`
	PortalURL        string          `json:"portal_url"`
	Lookup           string          `json:"lookup,omitempty"` // id of a reference list shown with this scheme
	Guide            *Guide          `json:"guide,omitempty"`
	Glance           *Glance         `json:"glance,omitempty"`
	NotPublished     []string        `json:"not_published,omitempty"` // details the official sources do not state
	Contact          *Contact        `json:"contact,omitempty"`
	TeamQuestions    []string        `json:"team_questions,omitempty"` // internal: things to find out; never published
	Sources          []SourceLink    `json:"sources"`
}

// Match holds the conditions that decide whether a scheme is suggested to a business and where it ranks.
// See data/seed/matching.yaml for what each field means.
type Match struct {
	Sells      []string `json:"sells,omitempty" yaml:"sells"`         // "goods", "services"
	Starting   int      `json:"starting,omitempty" yaml:"starting"`   // rank for a business not exporting yet; 0 = not shown
	Exporting  int      `json:"exporting,omitempty" yaml:"exporting"` // rank for a business that already exports; 0 = not shown
	State      string   `json:"state,omitempty" yaml:"state"`         // limited to this state
	Product    string   `json:"product,omitempty" yaml:"product"`     // "", "linked" or "linked_if_known"
	Needs      string   `json:"needs,omitempty" yaml:"needs"`         // conditions we cannot check, in plain words
	AgencyOnly bool     `json:"agency_only,omitempty" yaml:"agency_only"`
	IEC        bool     `json:"iec,omitempty" yaml:"iec"` // the scheme's own text asks for an Importer-Exporter Code
}

// Scheme is the published view of a scheme: its header plus the current version's content.
type Scheme struct {
	Slug             string          `json:"slug"`
	Name             string          `json:"name"`
	Body             string          `json:"body"`
	Category         string          `json:"category"`
	Status           string          `json:"status"`
	ValidTo          *string         `json:"valid_to"`
	Summary          string          `json:"summary"`
	Benefit          string          `json:"benefit"`
	Eligibility      string          `json:"eligibility_text"`
	HowToApply       string          `json:"how_to_apply"`
	PortalURL        string          `json:"portal_url"`
	Lookup           string          `json:"lookup"`
	Guide            *Guide          `json:"guide"`
	Glance           *Glance         `json:"glance"`
	NotPublished     []string        `json:"not_published"`
	Contact          *Contact        `json:"contact"`
	TeamQuestions    []string        `json:"-"`          // for the worksheet only
	EligibilityRules json.RawMessage `json:"-"`          // machine-readable conditions, used when matching
	Match            Match           `json:"-"`          // when to suggest this scheme
	StartRank        int             `json:"start_rank"` // rank for a business not exporting yet (1 = best first scheme); 0 = not one to start with
	NeedsIEC         bool            `json:"needs_iec"`  // the website offers its "check your IEC" step on this scheme
	Needs            string          `json:"needs"`      // conditions we cannot check, shown after "Applies if" (match.needs)
	Sources          []SourceLink    `json:"sources"`
	Verification     string          `json:"verification"`
	VerifiedAt       *time.Time      `json:"verified_at"`
}

const schemeSelect = `
SELECT s.slug, s.name, s.body, s.category, s.status, to_char(s.valid_to, 'YYYY-MM-DD'),
       v.content, v.verification, v.verified_at, s.match
FROM catalog.scheme s
JOIN catalog.scheme_version v ON v.scheme_slug = s.slug AND v.version = s.current_version`

func scan(row pgx.Row) (Scheme, error) {
	var s Scheme
	var raw []byte
	var match []byte
	if err := row.Scan(&s.Slug, &s.Name, &s.Body, &s.Category, &s.Status, &s.ValidTo, &raw, &s.Verification, &s.VerifiedAt, &match); err != nil {
		return s, err
	}
	if err := json.Unmarshal(match, &s.Match); err != nil {
		return s, err
	}
	var c Content
	if err := json.Unmarshal(raw, &c); err != nil {
		return s, err
	}
	s.Summary, s.Benefit, s.Eligibility, s.HowToApply, s.PortalURL, s.Sources, s.Lookup =
		c.Summary, c.Benefit, c.EligibilityText, c.HowToApply, c.PortalURL, c.Sources, c.Lookup
	s.EligibilityRules = c.EligibilityRules
	if !s.Match.AgencyOnly && s.Match.State == "" { // a one-state scheme is not a first scheme for everyone
		s.StartRank = s.Match.Starting
	}
	s.NeedsIEC = s.Match.IEC
	s.Needs = s.Match.Needs
	s.Guide, s.Glance, s.NotPublished, s.Contact, s.TeamQuestions = c.Guide, c.Glance, c.NotPublished, c.Contact, c.TeamQuestions
	if s.NotPublished == nil {
		s.NotPublished = []string{}
	}
	if s.Sources == nil {
		s.Sources = []SourceLink{}
	}
	return s, nil
}

func List(ctx context.Context, db DB) ([]Scheme, error) {
	rows, err := db.Query(ctx, schemeSelect+` ORDER BY s.category, s.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Scheme{}
	for rows.Next() {
		s, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// Get returns (nil, nil) when the slug does not exist.
func Get(ctx context.Context, db DB, slug string) (*Scheme, error) {
	s, err := scan(db.QueryRow(ctx, schemeSelect+` WHERE s.slug = $1`, slug))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &s, nil
}

// Prefixes the embedding model expects: one for stored product texts, one for search queries.
const (
	DocPrefix   = "title: none | text: "
	QueryPrefix = "task: search result | query: "
)

// VectorText writes a vector the way pgvector reads it: "[0.1,0.2,...]".
func VectorText(v []float32) string {
	var b strings.Builder
	b.WriteByte('[')
	for i, f := range v {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(strconv.FormatFloat(float64(f), 'g', -1, 32))
	}
	b.WriteByte(']')
	return b.String()
}

// ProductLine is one product (tariff line) with the schemes that cover it.
type ProductLine struct {
	Code        string          `json:"code"`        // 8-digit Indian tariff item, or 6-digit HS subheading
	Description string          `json:"description"` // as printed in the source
	Group       string          `json:"group"`       // what the line sits under
	Schemes     []ProductScheme `json:"schemes"`
	Similarity  float64         `json:"-"`               // closeness in meaning to the search, 0 to 1
	ByWords     bool            `json:"-"`               // the line contains every word of the search phrase
	ByName      bool            `json:"-"`               // found through a trade name the owner used (catalog.product_alias)
	Deals       []DealGain      `json:"deals,omitempty"` // what each trade deal does to the duty abroad on this line; only when it gains
}

// ProductScheme is a scheme that covers a product.
type ProductScheme struct {
	Slug string `json:"slug"`
	Rate string `json:"rate"` // as printed, with its unit or cap spelled out; empty when the scheme publishes none we hold
}

// SearchProducts finds products for a search phrase two ways and merges them: by meaning
// (nearest embeddings to the query vector) and by words (lines that contain every word of the phrase).
// Meaning finds "coir pith" for "coco peat"; words find "T-shirts" for "t-shirt". Best first.
func SearchProducts(ctx context.Context, db DB, query []float32, phrase string, byMeaning, byWords int) ([]ProductLine, error) {
	rows, err := db.Query(ctx, `
WITH meaning AS (
  SELECT hs_code, 1 - (embedding <=> $1::vector) AS similarity
  FROM catalog.product WHERE embedding IS NOT NULL
  ORDER BY embedding <=> $1::vector LIMIT $2
), words AS (
  SELECT hs_code, 1 - (embedding <=> $1::vector) AS similarity
  FROM catalog.product
  WHERE embedding IS NOT NULL AND $3 <> '' AND search_words @@ plainto_tsquery('english', $3)
  ORDER BY embedding <=> $1::vector LIMIT $4
), hits AS (
  SELECT hs_code, max(similarity) AS similarity, bool_or(w) AS by_words
  FROM (SELECT *, false AS w FROM meaning UNION ALL SELECT *, true FROM words) u GROUP BY hs_code
)
SELECT p.hs_code, p.description, p.group_title, h.similarity, h.by_words,
       coalesce((SELECT json_agg(json_build_object('slug', sp.scheme_slug, 'rate', sp.rate_text, 'cap', coalesce(sp.cap, 0), 'uqc', sp.uqc) ORDER BY sp.scheme_slug)
                 FROM catalog.scheme_product sp WHERE sp.hs_code = p.hs_code), '[]')
FROM hits h JOIN catalog.product p USING (hs_code)
ORDER BY h.by_words DESC, h.similarity DESC`, VectorText(query), byMeaning, phrase, byWords)
	if err != nil {
		return nil, err
	}
	return readLines(rows)
}

func readLines(rows pgx.Rows) ([]ProductLine, error) {
	defer rows.Close()
	var out []ProductLine
	for rows.Next() {
		var l ProductLine
		var raw []byte
		if err := rows.Scan(&l.Code, &l.Description, &l.Group, &l.Similarity, &l.ByWords, &raw); err != nil {
			return nil, err
		}
		var links []struct {
			Slug string  `json:"slug"`
			Rate string  `json:"rate"`
			Cap  float64 `json:"cap"`
			UQC  string  `json:"uqc"`
		}
		if err := json.Unmarshal(raw, &links); err != nil {
			return nil, err
		}
		l.Schemes = []ProductScheme{}
		for _, k := range links {
			rate := k.Rate
			switch {
			case strings.HasPrefix(rate, "Rs") && k.UQC != "":
				rate += " per " + k.UQC
			case rate != "" && k.Cap > 0 && k.UQC != "":
				rate += fmt.Sprintf(", up to Rs %g per %s", k.Cap, k.UQC)
			}
			l.Schemes = append(l.Schemes, ProductScheme{Slug: k.Slug, Rate: rate})
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// Alias is a name owners use for a product, with the places in the tariff where it is classified.
type Alias struct {
	Term    string   // lower-case words, e.g. "coco peat"
	Targets []string // 4, 6 or 8-digit code prefixes, most likely first
}

// LoadAliases reads the trade-name list. With reviewedOnly, entries nobody has checked are left out.
func LoadAliases(ctx context.Context, db DB, reviewedOnly bool) ([]Alias, error) {
	rows, err := db.Query(ctx, `SELECT term, array_agg(target ORDER BY target) FROM catalog.product_alias
WHERE reviewed OR NOT $1 GROUP BY term ORDER BY term`, reviewedOnly)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Alias, error) {
		var a Alias
		return a, r.Scan(&a.Term, &a.Targets)
	})
}

// words lower-cases a phrase and keeps only letters and digits, one space between words:
// "Coco-Peat blocks" becomes "coco peat blocks".
func words(s string) string {
	var b strings.Builder
	space := true
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			space = false
		} else if !space {
			b.WriteByte(' ')
			space = true
		}
	}
	return strings.TrimSpace(b.String())
}

// AliasTargets returns where the tariff puts the goods named in a phrase, for every trade name
// the phrase contains as whole words ("brass diya" contains "diya"; "diyas" matches too).
func AliasTargets(aliases []Alias, phrase string) []string {
	p := " " + words(phrase) + " "
	var out []string
	seen := map[string]bool{}
	for _, a := range aliases {
		t := words(a.Term)
		if t == "" || !(strings.Contains(p, " "+t+" ") || (!strings.HasSuffix(t, "s") && strings.Contains(p, " "+t+"s "))) {
			continue
		}
		for _, target := range a.Targets {
			if !seen[target] {
				seen[target] = true
				out = append(out, target)
			}
		}
	}
	return out
}

// AliasLines returns the product lines under the given code prefixes, the closest in meaning to
// the query first, at most perTarget lines for each prefix.
func AliasLines(ctx context.Context, db DB, query []float32, targets []string, perTarget int) ([]ProductLine, error) {
	if len(targets) == 0 {
		return nil, nil
	}
	rows, err := db.Query(ctx, `
WITH hits AS (
  SELECT hs_code, similarity FROM (
    SELECT p.hs_code, 1 - (p.embedding <=> $1::vector) AS similarity,
           row_number() OVER (PARTITION BY t.prefix ORDER BY p.embedding <=> $1::vector, p.hs_code) AS place
    FROM unnest($2::text[]) AS t(prefix)
    JOIN catalog.product p ON p.hs_code LIKE t.prefix || '%' AND p.embedding IS NOT NULL
  ) ranked WHERE place <= $3
)
SELECT p.hs_code, p.description, p.group_title, max(h.similarity), false,
       coalesce((SELECT json_agg(json_build_object('slug', sp.scheme_slug, 'rate', sp.rate_text, 'cap', coalesce(sp.cap, 0), 'uqc', sp.uqc) ORDER BY sp.scheme_slug)
                 FROM catalog.scheme_product sp WHERE sp.hs_code = p.hs_code), '[]')
FROM hits h JOIN catalog.product p USING (hs_code)
GROUP BY p.hs_code ORDER BY 4 DESC, 1`, VectorText(query), targets, perTarget)
	if err != nil {
		return nil, err
	}
	lines, err := readLines(rows)
	for i := range lines {
		lines[i].ByName = true
	}
	return lines, err
}

// DealGain is what a trade deal does to the duty on one of a business's products in the
// importing market, summed up over that market's tariff lines for the product.
type DealGain struct {
	Deal      string   `json:"deal"`     // catalog.deal.slug, e.g. "eu"
	Product   string   `json:"product"`  // the owner's product, as we named it
	HS6       []string `json:"hs6"`      // the 6-digit products this was read from
	DutyMin   float64  `json:"duty_min"` // duty today among the lines that fall to zero, in percent
	DutyMax   float64  `json:"duty_max"`
	Lines     int      `json:"lines"`      // the market's lines that fall to zero
	DayOne    int      `json:"day_one"`    // of those, how many on the day the deal starts
	FreeYear  int      `json:"free_year"`  // the year of the deal by which all of them are at zero (1 = the day it starts)
	Other     int      `json:"other"`      // lines for the same products that get no cut, a partial cut or a quota
	FromIndia int64    `json:"from_india"` // what the market bought of these products from India in TradeYear
	FromAll   int64    `json:"from_all"`   // and from all outside suppliers
	TradeYear int      `json:"trade_year"`
}

// DealGainFor reads, for a deal, what happens to the duty on the products behind the given
// Indian tariff codes (8 digits, or 6). Codes meet the importing market's lines at six digits.
// It returns nil when no line with a duty today falls to zero: there is nothing to gain.
func DealGainFor(ctx context.Context, db DB, deal string, codes []string) (*DealGain, error) {
	seen := map[string]bool{}
	var hs6 []string
	for _, c := range codes {
		if len(c) >= 6 && !seen[c[:6]] {
			seen[c[:6]] = true
			hs6 = append(hs6, c[:6])
		}
	}
	if len(hs6) == 0 {
		return nil, nil
	}
	g := DealGain{Deal: deal, HS6: hs6}
	var lo, hi *float64
	if err := db.QueryRow(ctx, `
		SELECT min(base_pct) FILTER (WHERE gain)::float8, max(base_pct) FILTER (WHERE gain)::float8,
		       count(*) FILTER (WHERE gain), count(*) FILTER (WHERE gain AND outcome='free_now'),
		       coalesce(max(free_year) FILTER (WHERE gain), 0), count(*) FILTER (WHERE outcome NOT IN ('free_now','staged'))
		FROM (SELECT *, outcome IN ('free_now','staged') AND base_pct > 0 AS gain
		      FROM catalog.deal_tariff WHERE deal=$1 AND hs6 = ANY($2)) t`, deal, hs6).Scan(&lo, &hi, &g.Lines, &g.DayOne, &g.FreeYear, &g.Other); err != nil {
		return nil, err
	}
	if g.Lines == 0 || lo == nil || hi == nil {
		return nil, nil
	}
	g.DutyMin, g.DutyMax = *lo, *hi
	if err := db.QueryRow(ctx, `SELECT coalesce(sum(from_india),0)::bigint, coalesce(sum(from_all),0)::bigint, coalesce(max(year),0)
		FROM catalog.deal_trade WHERE deal=$1 AND hs6 = ANY($2)`, deal, hs6).Scan(&g.FromIndia, &g.FromAll, &g.TradeYear); err != nil {
		return nil, err
	}
	return &g, nil
}
