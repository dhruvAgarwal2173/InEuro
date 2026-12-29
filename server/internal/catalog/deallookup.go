package catalog

import (
	"context"
	"math"
	"regexp"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
)

// DealLine is one line of a deal's tariff schedule, as the website shows it.
type DealLine struct {
	Code        string   `json:"code"`
	Description string   `json:"description"`
	BaseRate    string   `json:"base_rate"`
	BasePct     *float64 `json:"base_pct"`
	Category    string   `json:"category"`
	Outcome     string   `json:"outcome"`
	FreeYear    int      `json:"free_year"`
}

// DealProduct is one 6-digit product with the importing market's lines under it.
type DealProduct struct {
	HS6       string     `json:"hs6"`
	Name      string     `json:"name"`    // the product in plain words (6-digit description)
	Heading   string     `json:"heading"` // the 4-digit group it belongs to
	FromIndia int64      `json:"from_india"`
	FromAll   int64      `json:"from_all"`
	Lines     []DealLine `json:"lines"`
}

// DealLookupResult says how the products were found, so the page can be honest about a loose match.
type DealLookupResult struct {
	By       string        `json:"by"` // code, name (a trade name), words, any_word, meaning, or none
	Products []DealProduct `json:"products"`
}

var reWord = regexp.MustCompile(`[\p{L}][\p{L}\p{N}-]*`)

// DealLookup finds the products a visitor means and returns what the deal does to each.
//
// It looks the way the main search does, cheapest first: a product code; a trade name from
// catalog.product_alias; the words of the phrase in India's tariff descriptions and in the
// deal's own descriptions (every word, then any word); and only when all of that finds
// nothing, closeness in meaning, if embed is given (that one calls the paid language service).
// A product matched in its own description ranks above one matched only in the group it sits under.
func DealLookup(ctx context.Context, db DB, deal, phrase string, aliases []Alias, embed func(context.Context, string) ([]float32, error)) (DealLookupResult, error) {
	phrase = strings.TrimSpace(phrase)
	res := DealLookupResult{By: "none", Products: []DealProduct{}}
	score := map[string]float64{}
	add := func(hs6 string, s float64) {
		if s > score[hs6] {
			score[hs6] = s
		}
	}
	collect := func(sql string, args ...any) (int, error) {
		rows, err := db.Query(ctx, sql, args...)
		if err != nil {
			return 0, err
		}
		n := 0
		var hs6 string
		var s float64
		_, err = pgx.ForEachRow(rows, []any{&hs6, &s}, func() error {
			add(hs6, s)
			n++
			return nil
		})
		return n, err
	}

	if digits := strings.NewReplacer(" ", "", ".", "").Replace(phrase); len(digits) >= 2 && isDigits(digits) {
		if len(digits) > 8 {
			digits = digits[:8]
		}
		// an Indian 8-digit code meets the market's lines at six digits
		prefix := digits
		if len(prefix) > 6 {
			prefix = prefix[:6]
		}
		if _, err := collect(`SELECT hs6, 1.0::float8 FROM catalog.deal_tariff WHERE deal=$1 AND code LIKE $2 || '%' GROUP BY hs6 ORDER BY hs6 LIMIT 40`, deal, prefix); err != nil {
			return res, err
		}
		res.By = "code"
	} else {
		words := reWord.FindAllString(strings.ToLower(phrase), -1)
		if len(words) == 0 {
			return res, nil
		}
		if len(words) > 8 {
			words = words[:8]
		}
		// 1. a trade name the owner used ("achar", "coco peat"): the places it is classified, most likely first
		for i, t := range AliasTargets(aliases, phrase) {
			if len(t) > 6 {
				t = t[:6]
			}
			if _, err := collect(`SELECT hs6, $3::float8 FROM catalog.deal_tariff WHERE deal=$1 AND code LIKE $2 || '%' GROUP BY hs6`, deal, t, 3.0-float64(i)*0.05); err != nil {
				return res, err
			}
		}
		if len(score) > 0 {
			res.By = "name"
		}
		// 2. the words, in India's tariff descriptions and in the deal's own
		// Rank is divided by the length of the text, so "Spices; turmeric" leads "essential oils ... of turmeric",
		// and a product whose name begins with the word asked for leads one that mentions it in passing.
		const inIndia = `
			SELECT left(hs_code, 6), max(ts_rank(setweight(to_tsvector('english', description), 'A') || setweight(to_tsvector('english', group_title), 'C'), q, 1))::float8
			FROM catalog.product, websearch_to_tsquery('english', $1) q
			WHERE search_words @@ q GROUP BY 1`
		const inDeal = `
			SELECT t.hs6, max(ts_rank(setweight(to_tsvector('english', coalesce(h.description, '')), 'A') || setweight(to_tsvector('english', t.description), 'B'), q, 1)
			                  + CASE WHEN to_tsvector('english', split_part(coalesce(h.description, ''), ';', 1)) @@ q THEN 0.5 ELSE 0 END)::float8
			FROM catalog.deal_tariff t LEFT JOIN catalog.hs_heading h ON h.code = t.hs6, websearch_to_tsquery('english', $2) q
			WHERE t.deal = $1 AND (to_tsvector('english', t.description) || to_tsvector('english', coalesce(h.description, ''))) @@ q GROUP BY 1`
		for _, form := range []struct{ by, q string }{{"words", strings.Join(words, " ")}, {"any_word", strings.Join(words, " OR ")}} {
			if form.by == "any_word" && (len(words) < 2 || res.By != "none") {
				break
			}
			a, err := collect(inIndia, form.q)
			if err != nil {
				return res, err
			}
			b, err := collect(inDeal, deal, form.q)
			if err != nil {
				return res, err
			}
			if a+b > 0 && res.By == "none" {
				res.By = form.by
			}
		}
		// 3. closeness in meaning, only when nothing else matched
		if len(score) == 0 && embed != nil {
			if v, err := embed(ctx, phrase); err == nil && len(v) > 0 {
				if _, err := collect(`SELECT left(hs_code, 6), max(s)::float8 FROM (
					SELECT hs_code, 1 - (embedding <=> $1::vector) AS s FROM catalog.product
					WHERE embedding IS NOT NULL ORDER BY embedding <=> $1::vector LIMIT 12) n GROUP BY 1`, VectorText(v)); err != nil {
					return res, err
				}
				if len(score) > 0 {
					res.By = "meaning"
				}
			}
		}
	}
	if len(score) == 0 {
		res.By = "none"
		return res, nil
	}
	order := make([]string, 0, len(score))
	for h := range score {
		order = append(order, h)
	}
	sort.Slice(order, func(i, j int) bool {
		if score[order[i]] != score[order[j]] {
			return score[order[i]] > score[order[j]]
		}
		return order[i] < order[j]
	})
	limit := 12
	if res.By == "code" {
		limit = 40
	}
	if len(order) > limit*3 { // some candidates are not in the schedule; keep spares
		order = order[:limit*3]
	}

	rows, err := db.Query(ctx, `
		SELECT t.hs6, coalesce(h6.description, ''), coalesce(h4.description, ''), coalesce(d.from_india, 0), coalesce(d.from_all, 0),
		       t.code, t.description, t.base_rate, t.base_pct::float8, t.category, t.outcome, t.free_year
		FROM catalog.deal_tariff t
		LEFT JOIN catalog.hs_heading h6 ON h6.code = t.hs6
		LEFT JOIN catalog.hs_heading h4 ON h4.code = left(t.hs6, 4)
		LEFT JOIN LATERAL (SELECT from_india, from_all FROM catalog.deal_trade WHERE deal = t.deal AND hs6 = t.hs6 ORDER BY year DESC LIMIT 1) d ON true
		WHERE t.deal = $1 AND t.hs6 = ANY($2) ORDER BY t.code`, deal, order)
	if err != nil {
		return res, err
	}
	found := map[string]*DealProduct{}
	var p DealProduct
	var l DealLine
	if _, err := pgx.ForEachRow(rows, []any{&p.HS6, &p.Name, &p.Heading, &p.FromIndia, &p.FromAll, &l.Code, &l.Description, &l.BaseRate, &l.BasePct, &l.Category, &l.Outcome, &l.FreeYear}, func() error {
		g := found[p.HS6]
		if g == nil {
			c := p
			c.Lines = nil
			g = &c
			found[p.HS6] = g
		}
		g.Lines = append(g.Lines, l)
		return nil
	}); err != nil {
		return res, err
	}
	// Among products matched by their words, the ones India already sells to this market come first:
	// they are the likelier meaning of a short word such as "shrimp" or "medicines".
	if res.By != "code" {
		for h, g := range found {
			if score[h] < 2.5 { // not a trade-name match, whose order is set by hand
				score[h] *= 1 + 0.15*math.Log10(1+float64(g.FromIndia)/1e6)
			}
		}
		sort.SliceStable(order, func(i, j int) bool { return score[order[i]] > score[order[j]] })
	}
	for _, h := range order {
		if g := found[h]; g != nil && len(res.Products) < limit {
			res.Products = append(res.Products, *g)
		}
	}
	if len(res.Products) == 0 {
		res.By = "none"
	}
	return res, nil
}

func isDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return s != ""
}
