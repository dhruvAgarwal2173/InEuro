package catalog

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
)

// The queries behind a plan (POST /v1/plan): the steps catalogue, a deal's header, the Indian
// tariff lines under a product, and what a deal's schedule and the market's imports say about it.

// Action is one step a plan can show under "Your next steps" (data/seed/actions.yaml).
type Action struct {
	ID     string   `json:"id" yaml:"id"`
	Stages []string `json:"stages" yaml:"stages"`                     // "not_exporting", "exporting"
	Scheme string   `json:"scheme,omitempty" yaml:"scheme,omitempty"` // shown only while this scheme is current and fits the business
	Title  string   `json:"title" yaml:"title"`
	Text   string   `json:"text" yaml:"text"`
	Link   StepLink `json:"link" yaml:"link"` // one page inside the site, without the language prefix
}

// Actions returns the steps in the order of the seed file.
func Actions(ctx context.Context, db DB) ([]Action, error) {
	rows, err := db.Query(ctx, `SELECT content FROM catalog.action ORDER BY position`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Action, error) {
		var raw []byte
		var a Action
		if err := r.Scan(&raw); err != nil {
			return a, err
		}
		return a, json.Unmarshal(raw, &a)
	})
}

// DealHead is the few facts of a deal page that a plan repeats.
type DealHead struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Status  string `json:"status"`  // in_force | signed
	Since   string `json:"since"`   // as written in deals.yaml, e.g. "16 Dec 2026"
	Checked string `json:"checked"` // the day the facts were last read on the official pages
}

// DealHeader returns (nil, nil) when the deal does not exist.
func DealHeader(ctx context.Context, db DB, slug string) (*DealHead, error) {
	var raw []byte
	err := db.QueryRow(ctx, `SELECT content FROM catalog.deal WHERE slug=$1`, slug).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	d := DealHead{ID: slug}
	return &d, json.Unmarshal(raw, &d)
}

// LinesUnder returns India's tariff lines for a set of codes, with the schemes linked to each:
// the line itself for an eight-digit code, every line under it for a six-digit one.
func LinesUnder(ctx context.Context, db DB, codes []string) ([]ProductLine, error) {
	var eight, six []string
	for _, c := range codes {
		switch len(c) {
		case 8:
			eight = append(eight, c)
		case 6:
			six = append(six, c)
		}
	}
	if len(eight)+len(six) == 0 {
		return nil, nil
	}
	rows, err := db.Query(ctx, `
SELECT p.hs_code, p.description, p.group_title, 0::float8, false,
       coalesce((SELECT json_agg(json_build_object('slug', sp.scheme_slug, 'rate', sp.rate_text, 'cap', coalesce(sp.cap, 0), 'uqc', sp.uqc) ORDER BY sp.scheme_slug)
                 FROM catalog.scheme_product sp WHERE sp.hs_code = p.hs_code), '[]')
FROM catalog.product p
WHERE p.hs_code = ANY($1::text[]) OR left(p.hs_code, 6) = ANY($2::text[])
ORDER BY p.hs_code`, eight, six)
	if err != nil {
		return nil, err
	}
	return readLines(rows)
}

// HeadingNames returns the plain-words name of each four or six-digit code that has one.
func HeadingNames(ctx context.Context, db DB, codes []string) (map[string]string, error) {
	out := map[string]string{}
	if len(codes) == 0 {
		return out, nil
	}
	rows, err := db.Query(ctx, `SELECT code, description FROM catalog.hs_heading WHERE code = ANY($1)`, codes)
	if err != nil {
		return nil, err
	}
	var code, name string
	_, err = pgx.ForEachRow(rows, []any{&code, &name}, func() error {
		out[code] = name
		return nil
	})
	return out, err
}

// DealLines returns every line of a deal's tariff schedule under the given six-digit products.
func DealLines(ctx context.Context, db DB, deal string, hs6 []string) (map[string][]DealLine, error) {
	out := map[string][]DealLine{}
	if len(hs6) == 0 {
		return out, nil
	}
	rows, err := db.Query(ctx, `SELECT hs6, code, description, base_rate, base_pct::float8, category, outcome, free_year
		FROM catalog.deal_tariff WHERE deal=$1 AND hs6 = ANY($2) ORDER BY code`, deal, hs6)
	if err != nil {
		return nil, err
	}
	var h string
	var l DealLine
	_, err = pgx.ForEachRow(rows, []any{&h, &l.Code, &l.Description, &l.BaseRate, &l.BasePct, &l.Category, &l.Outcome, &l.FreeYear}, func() error {
		out[h] = append(out[h], l)
		return nil
	})
	return out, err
}

// Duty sums up what a deal does to the duty on one six-digit product, over the market's lines for it.
type Duty struct {
	Outcome    string   `json:"outcome"`     // free_now | staged | partial | quota | excluded | already_zero | no_line
	ListedMin  *float64 `json:"listed_min"`  // the listed duty among the lines that decide the outcome, when every one is a plain percentage
	ListedMax  *float64 `json:"listed_max"`  //
	ListedText string   `json:"listed_text"` // the listed duty as printed, when every deciding line prints the same
	FreeYear   int      `json:"free_year"`   // free_now and staged: the year of the deal by which the deciding lines are at zero (1 = the day it starts)
	Lines      int      `json:"lines"`       // every line under the six digits
	DayOne     int      `json:"day_one"`     // lines with a duty today that go to zero on the day the deal starts
	SomeOther  bool     `json:"some_other"`  // free_now and staged: there is also a line with a partial cut, a quota or no cut
}

// DutyOf reads a product's outcome from its lines. A line that is already at zero decides
// nothing; among the rest, the best that happens to any of them names the outcome.
func DutyOf(lines []DealLine) Duty {
	d := Duty{Outcome: "no_line", Lines: len(lines)}
	if len(lines) == 0 {
		return d
	}
	by := map[string][]DealLine{}
	for _, l := range lines {
		kind := l.Outcome
		if kind == "free_now" {
			kind = "day_one"
			if l.BasePct != nil && *l.BasePct == 0 {
				kind = "already"
			}
		}
		by[kind] = append(by[kind], l)
	}
	d.DayOne = len(by["day_one"])
	other := len(by["partial"])+len(by["quota"])+len(by["excluded"]) > 0
	var deciding []DealLine
	switch {
	case len(by["staged"]) > 0:
		d.Outcome, d.SomeOther = "staged", other
		deciding = append(append(deciding, by["day_one"]...), by["staged"]...)
	case d.DayOne > 0:
		d.Outcome, d.SomeOther = "free_now", other
		deciding = by["day_one"]
	case len(by["partial"]) > 0:
		d.Outcome, deciding = "partial", by["partial"]
	case len(by["quota"]) > 0:
		d.Outcome, deciding = "quota", by["quota"]
	case len(by["excluded"]) > 0:
		d.Outcome, deciding = "excluded", by["excluded"]
	default:
		d.Outcome = "already_zero"
		return d
	}
	plain, same := true, true
	var lo, hi float64
	for i, l := range deciding {
		if (d.Outcome == "staged" || d.Outcome == "free_now") && l.FreeYear > d.FreeYear {
			d.FreeYear = l.FreeYear
		}
		same = same && l.BaseRate == deciding[0].BaseRate
		if l.BasePct == nil {
			plain = false
			continue
		}
		if i == 0 || *l.BasePct < lo {
			lo = *l.BasePct
		}
		if i == 0 || *l.BasePct > hi {
			hi = *l.BasePct
		}
	}
	if plain {
		d.ListedMin, d.ListedMax = &lo, &hi
	}
	if same {
		d.ListedText = deciding[0].BaseRate
	}
	return d
}

// Trade is what the importing market bought of one product in a year.
type Trade struct {
	Year      int
	FromIndia int64
	FromAll   int64
	ReadOn    string // the day the figures were read, YYYY-MM-DD
}

// NewestTrade returns, for each six-digit product that has figures, those of the newest year.
func NewestTrade(ctx context.Context, db DB, deal string, hs6 []string) (map[string]Trade, error) {
	out := map[string]Trade{}
	if len(hs6) == 0 {
		return out, nil
	}
	rows, err := db.Query(ctx, `SELECT DISTINCT ON (hs6) hs6, year, from_india, from_all, to_char(loaded_on, 'YYYY-MM-DD')
		FROM catalog.deal_trade WHERE deal=$1 AND hs6 = ANY($2) ORDER BY hs6, year DESC`, deal, hs6)
	if err != nil {
		return nil, err
	}
	var h string
	var t Trade
	_, err = pgx.ForEachRow(rows, []any{&h, &t.Year, &t.FromIndia, &t.FromAll, &t.ReadOn}, func() error {
		out[h] = t
		return nil
	})
	return out, err
}

// TradeReadOn is the newest day a deal's trade figures were read, or "" when none are loaded.
func TradeReadOn(ctx context.Context, db DB, deal string) (string, error) {
	var day *string
	err := db.QueryRow(ctx, `SELECT to_char(max(loaded_on), 'YYYY-MM-DD') FROM catalog.deal_trade WHERE deal=$1`, deal).Scan(&day)
	if err != nil || day == nil {
		return "", err
	}
	return *day, nil
}
