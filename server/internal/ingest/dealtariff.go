package ingest

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// seedTariff names a deal's published tariff schedule and the trade statistics shown beside it.
type seedTariff struct {
	Title      string `yaml:"title" json:"name"`             // the schedule (not "title": that key is translated), as its publisher titles it
	URL        string `yaml:"url" json:"url"`                // the PDF
	NotesTitle string `yaml:"notes_title" json:"notes_name"` // where the staging categories are defined
	NotesURL   string `yaml:"notes_url" json:"notes_url"`
	MinLines   int    `yaml:"min_lines" json:"min_lines"` // fewer parsed lines than this means the layout changed: nothing is loaded
	Trade      *struct {
		Title    string `yaml:"title" json:"name"`
		URL      string `yaml:"url" json:"url"`           // the statistics API
		Page     string `yaml:"page" json:"page"`         // a page a person can open
		Reporter string `yaml:"reporter" json:"reporter"` // the importing market's code in the statistics
		All      string `yaml:"all" json:"all"`           // the code for "all outside suppliers"
		Year     int    `yaml:"year" json:"year"`         // the latest full year
		Unit     string `yaml:"unit" json:"unit"`         // currency of the values, e.g. EUR
		Credit   string `yaml:"credit" json:"credit"`     // acknowledgement the publisher asks for
	} `yaml:"trade" json:"trade"`
}

// ScheduleLine is one line of a deal's tariff schedule.
type ScheduleLine struct {
	Code, Description, BaseRate string
	BasePct                     *float64
	Category, Outcome           string
	FreeYear                    int
}

var (
	reSchedLine = regexp.MustCompile(`^(?:ex-)?(\d{4}) (\d{2}) (\d{2})\s+(\S.*)$`)
	reCategory  = regexp.MustCompile(`^(A|B[357]|GSP-B[357]|X|TR .+|TRQ.+)$`)
	rePlainPct  = regexp.MustCompile(`^\d+(\.\d+)?$`)
	reRateish   = regexp.MustCompile(`^[\d+]|EUR|\bkg\b|\bMIN\b|\bMAX\b|^Entry Price`)
	reCatMore   = regexp.MustCompile(`^([A-Z&]|passenger vehicles)`)
	reRateMore  = regexp.MustCompile(`^(\+|EUR|MIN|MAX|\d+ kg|kg)`)
)

// outcomeOf turns a staging category of the EU–India schedule (Annex 2-A, Section C) into what
// happens to the duty: A is duty-free from the day the deal starts; B3, B5 and B7 fall in equal
// yearly steps and are duty-free from 1 January of year 4, 6 and 8 (the GSP- forms keep a lower
// GSP rate meanwhile); X is left out; TR lines are cut but not to zero; TRQ lines get the lower
// rate only inside a quota.
func outcomeOf(category string) (outcome string, freeYear int) {
	c := strings.TrimPrefix(category, "GSP-")
	switch {
	case c == "A":
		return "free_now", 1
	case c == "B3":
		return "staged", 4
	case c == "B5":
		return "staged", 6
	case c == "B7":
		return "staged", 8
	case c == "X":
		return "excluded", 0
	case strings.HasPrefix(c, "TRQ"):
		return "quota", 0
	case strings.HasPrefix(c, "TR "):
		return "partial", 0
	}
	return "", 0
}

// ParseTariffSchedule reads the EU schedule as produced by `pdftotext -layout`: a row is the
// 8-digit code ("6109 10 00"), a description, the base rate and the staging category.
//
// A long base rate or category is printed over two or three lines around its row, for example
//
//	                                         12.8 + 171.3 EUR/   TRQ-EU Sheep
//	0204 10 00   - Carcases and half-carcases
//	                                         100 kg              Meat
//
// so pieces found between two rows have to be given to the row above or the row below. Which
// column a piece is in comes from where it sits under the page's column titles. A piece goes to
// the row above when that row's cell is still unfinished (a rate ending in "+" or "/", a category
// continued in words that do not begin a new one); otherwise it opens the row below.
func ParseTariffSchedule(text string) (lines []ScheduleLine, unread []string) {
	type piece struct {
		text string
		col  int // 1 = base rate, 2 = staging category
	}
	type row struct {
		ScheduleLine
		raw       string
		part      bool // "ex-": the schedule treats part of this code differently from the rest
		rate, cat []string
	}
	var rows []*row
	var waiting []piece // pieces seen since the last row
	// pdftotext places the columns a little differently on every row, so a piece is told apart by
	// what it says: a rate has a figure, "EUR", "kg" or starts with "+"; anything else is category wording.
	isRate := func(t string) bool {
		return !strings.HasPrefix(t, "TR") && (reRateish.MatchString(t))
	}
	segs := func(line []rune) (out []struct {
		text  string
		start int
	}) {
		for i := 0; i < len(line); {
			if line[i] == ' ' {
				i++
				continue
			}
			j := i
			for j < len(line) && !(line[j] == ' ' && (j+1 >= len(line) || line[j+1] == ' ')) {
				j++
			}
			out = append(out, struct {
				text  string
				start int
			}{string(line[i:j]), i})
			i = j
		}
		return out
	}
	unfinishedRate := func(r *row) bool {
		if len(r.rate) == 0 {
			return true
		}
		last := r.rate[len(r.rate)-1]
		return strings.HasSuffix(last, "+") || strings.HasSuffix(last, "/")
	}
	// hand the waiting pieces to the row above or keep them for the row below
	settle := func(prev *row) (next []piece) {
		for _, p := range waiting {
			switch {
			case prev == nil:
				if strings.HasPrefix(p.text, "TR ") || strings.HasPrefix(p.text, "TRQ") || (p.text[0] >= '0' && p.text[0] <= '9') { // anything else before the first row is the title page
					next = append(next, p)
				}
			case len(next) > 0:
				next = append(next, p)
			case p.col == 1 && (unfinishedRate(prev) || reRateMore.MatchString(p.text)):
				prev.rate = append(prev.rate, p.text)
			case p.col == 2 && len(prev.cat) == 0:
				prev.cat = append(prev.cat, p.text)
			case p.col == 2 && !strings.HasPrefix(p.text, "TR") && strings.HasPrefix(prev.cat[0], "TR") && reCatMore.MatchString(p.text):
				prev.cat = append(prev.cat, p.text)
			case p.col == 2 && !strings.HasPrefix(p.text, "TR") && !strings.HasPrefix(prev.cat[0], "TR") && len(prev.rate) > 0 && !rePlainPct.MatchString(prev.rate[0]):
				prev.rate = append(prev.rate, p.text) // a rate in words running on: "0.07 EUR/kg/dry lactic" + "matter"
			case p.col == 2 && !strings.HasPrefix(p.text, "TR"):
				// a stray word from a long description: not part of any cell
			default:
				next = append(next, p)
			}
		}
		return next
	}
	for _, raw := range strings.Split(text, "\n") {
		line := []rune(strings.TrimRight(raw, " \r\f"))
		if strings.Contains(raw, "Base rate") && strings.Contains(raw, "Staging category") {
			continue
		}
		m := reSchedLine.FindStringSubmatch(string(line))
		if m == nil {
			for _, sg := range segs(line) {
				if sg.start < 30 { // a description running on, or a heading
					continue
				}
				if isRate(sg.text) {
					waiting = append(waiting, piece{sg.text, 1})
				} else {
					waiting = append(waiting, piece{sg.text, 2})
				}
			}
			continue
		}
		var prev *row
		if len(rows) > 0 {
			prev = rows[len(rows)-1]
		}
		opening := settle(prev)
		waiting = nil
		r := &row{raw: strings.TrimSpace(raw), part: strings.HasPrefix(raw, "ex-")}
		r.Code = m[1] + m[2] + m[3]
		for _, p := range opening {
			if p.col == 1 {
				r.rate = append(r.rate, p.text)
			} else {
				r.cat = append(r.cat, p.text)
			}
		}
		// on the row itself: description, then the rate, then the category
		var f []string
		for _, sg := range segs([]rune(m[4])) {
			f = append(f, sg.text)
		}
		midCat := len(r.cat) > 0 && len(f) > 1 && !isRate(f[len(f)-1]) && reCatMore.MatchString(f[len(f)-1]) // "TRQ-EU" above, "Cucumbers &" on the row
		if n := len(f); n > 0 && (reCategory.MatchString(f[n-1]) || strings.HasPrefix(f[n-1], "TR") || midCat) {
			r.cat, f = append(r.cat, f[n-1]), f[:n-1]
		}
		if n := len(f); n > 0 && isRate(f[n-1]) && (n > 1 || !strings.HasPrefix(f[0], "-")) {
			r.rate, f = append(r.rate, f[n-1]), f[:n-1]
		}
		r.Description = strings.TrimSpace(strings.TrimLeft(strings.Join(f, " "), "- "))
		rows = append(rows, r)
	}
	if len(rows) > 0 {
		settle(rows[len(rows)-1])
	}
	rank := map[string]int{"excluded": 0, "quota": 1, "partial": 2, "staged": 3, "free_now": 4}
	at := map[string]int{}
	for _, r := range rows {
		l := r.ScheduleLine
		l.BaseRate = strings.Join(r.rate, " ")
		l.Category = strings.Join(strings.Fields(strings.Join(r.cat, " ")), " ")
		// a long description can run into the rate column: "... (mammals 0"
		if l.BaseRate == "" {
			if i := strings.LastIndex(l.Description, " "); i > 0 && rePlainPct.MatchString(l.Description[i+1:]) {
				l.BaseRate, l.Description = l.Description[i+1:], l.Description[:i]
			}
		}
		l.Outcome, l.FreeYear = outcomeOf(l.Category)
		if l.Outcome == "" || l.BaseRate == "" {
			unread = append(unread, r.raw)
			continue
		}
		if rePlainPct.MatchString(l.BaseRate) {
			v, _ := strconv.ParseFloat(l.BaseRate, 64)
			l.BasePct = &v
		}
		i, dup := at[l.Code]
		if !dup {
			at[l.Code] = len(lines)
			lines = append(lines, l)
			continue
		}
		if !r.part {
			unread = append(unread, r.raw)
			continue
		}
		// A code the schedule splits in two: both treatments are kept in words, and the line is
		// counted under the less favourable one.
		was := &lines[i]
		if l.Category != was.Category {
			was.Category += " / " + l.Category
		}
		if l.Description != "" && !strings.Contains(was.Description, l.Description) {
			was.Description = strings.TrimSpace(was.Description + "; " + l.Description)
		}
		if rank[l.Outcome] < rank[was.Outcome] {
			was.Outcome, was.FreeYear = l.Outcome, l.FreeYear
		} else if l.Outcome == was.Outcome && l.FreeYear > was.FreeYear {
			was.FreeYear = l.FreeYear
		}
	}
	return lines, unread
}

func dealTariff(ctx context.Context, pool *pgxpool.Pool, deal string) (*seedTariff, error) {
	var raw []byte
	if err := pool.QueryRow(ctx, `SELECT content->'tariff' FROM catalog.deal WHERE slug=$1`, deal).Scan(&raw); err != nil {
		return nil, fmt.Errorf("deal %s: %w (run seed first)", deal, err)
	}
	var t *seedTariff
	if err := json.Unmarshal(raw, &t); err != nil || t == nil || t.URL == "" {
		return nil, fmt.Errorf("deal %s has no `tariff` entry in deals.yaml", deal)
	}
	return t, nil
}

// LoadDealTariff downloads a deal's tariff schedule and replaces its rows. It needs `pdftotext`.
// Nothing is replaced unless the schedule reads almost completely.
func LoadDealTariff(ctx context.Context, pool *pgxpool.Pool, hc *http.Client, deal string) (int, error) {
	t, err := dealTariff(ctx, pool, deal)
	if err != nil {
		return 0, err
	}
	pdf, err := fetch(ctx, hc, t.URL)
	if err != nil {
		return 0, fmt.Errorf("download %s: %w", t.URL, err)
	}
	text, err := pdfToText(ctx, pdf)
	if err != nil {
		return 0, err
	}
	lines, unread := ParseTariffSchedule(text)
	if len(lines) < t.MinLines || len(unread)*100 > len(lines) {
		return 0, fmt.Errorf("tariff schedule for %s: read %d lines (expected at least %d), %d rows not understood; nothing was replaced. First unread: %q",
			deal, len(lines), t.MinLines, len(unread), first(unread))
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `DELETE FROM catalog.deal_tariff WHERE deal=$1`, deal); err != nil {
		return 0, err
	}
	rows := make([][]any, len(lines))
	for i, l := range lines {
		rows[i] = []any{deal, l.Code, l.Description, l.BaseRate, l.BasePct, l.Category, l.Outcome, l.FreeYear}
	}
	if _, err := tx.CopyFrom(ctx, pgx.Identifier{"catalog", "deal_tariff"},
		[]string{"deal", "code", "description", "base_rate", "base_pct", "category", "outcome", "free_year"}, pgx.CopyFromRows(rows)); err != nil {
		return 0, err
	}
	return len(lines), tx.Commit(ctx)
}

func first(s []string) string {
	if len(s) == 0 {
		return ""
	}
	return s[0]
}

// readJSONStat reads the product -> value pairs of a JSON-stat answer in which every other
// dimension has a single value (one partner, one year, one measure).
func readJSONStat(body []byte) (map[string]int64, error) {
	var d struct {
		Value     map[string]float64 `json:"value"`
		Size      []int              `json:"size"`
		ID        []string           `json:"id"`
		Dimension map[string]struct {
			Category struct {
				Index map[string]int `json:"index"`
			} `json:"category"`
		} `json:"dimension"`
	}
	if err := json.Unmarshal(body, &d); err != nil {
		return nil, err
	}
	for i, id := range d.ID {
		if id != "product" && d.Size[i] != 1 {
			return nil, fmt.Errorf("trade statistics: %d values for %s, expected one", d.Size[i], id)
		}
	}
	at := map[int]string{}
	for code, i := range d.Dimension["product"].Category.Index {
		at[i] = code
	}
	out := map[string]int64{}
	for k, v := range d.Value {
		i, err := strconv.Atoi(k)
		if err != nil {
			return nil, err
		}
		out[at[i]] = int64(v)
	}
	return out, nil
}

// LoadDealTrade fetches what the importing market bought of each 6-digit product in the configured
// year, from India and from all outside suppliers (Eurostat Comext for the EU), and replaces that year's rows.
func LoadDealTrade(ctx context.Context, pool *pgxpool.Pool, hc *http.Client, deal string) (int, error) {
	t, err := dealTariff(ctx, pool, deal)
	if err != nil {
		return 0, err
	}
	if t.Trade == nil || t.Trade.URL == "" {
		return 0, fmt.Errorf("deal %s has no `tariff.trade` entry in deals.yaml", deal)
	}
	get := func(partner string) (map[string]int64, error) {
		u := fmt.Sprintf("%s?format=JSON&freq=A&reporter=%s&partner=%s&flow=1&indicators=VALUE_IN_EUROS&time=%d", t.Trade.URL, t.Trade.Reporter, partner, t.Trade.Year)
		body, err := fetch(ctx, hc, u)
		if err != nil {
			return nil, fmt.Errorf("trade statistics (%s): %w", partner, err)
		}
		return readJSONStat(body)
	}
	india, err := get("IN")
	if err != nil {
		return 0, err
	}
	all, err := get(t.Trade.All)
	if err != nil {
		return 0, err
	}
	var rows [][]any
	for code, v := range all {
		if len(code) == 6 && isDigits(code) && v > 0 {
			rows = append(rows, []any{deal, code, t.Trade.Year, india[code], v})
		}
	}
	if len(rows) < 1000 {
		return 0, fmt.Errorf("trade statistics for %s: only %d products came back; nothing was replaced", deal, len(rows))
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `DELETE FROM catalog.deal_trade WHERE deal=$1`, deal); err != nil {
		return 0, err
	}
	if _, err := tx.CopyFrom(ctx, pgx.Identifier{"catalog", "deal_trade"}, []string{"deal", "hs6", "year", "from_india", "from_all"}, pgx.CopyFromRows(rows)); err != nil {
		return 0, err
	}
	return len(rows), tx.Commit(ctx)
}

func isDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return s != ""
}

// dealTop is one 4-digit product group in the "who gains most" list.
type dealTop struct {
	Heading   string  `json:"heading"`
	Name      string  `json:"name"`
	DutyMin   float64 `json:"duty_min"` // lowest and highest duty today among the lines that fall to zero
	DutyMax   float64 `json:"duty_max"`
	Lines     int     `json:"lines"`      // lines that fall to zero
	DayOne    int     `json:"day_one"`    // of those, how many on the day the deal starts
	FreeYear  int     `json:"free_year"`  // the year of the deal by which all of them are at zero
	FromIndia int64   `json:"from_india"` // what the market bought from India, for the products that gain
	FromAll   int64   `json:"from_all"`
}

// exportDealTariffs writes, for each deal with a loaded schedule, one file the website reads:
// the top product groups, and every line as [code, description, base rate, base % or null, category, outcome, free year].
func exportDealTariffs(ctx context.Context, pool *pgxpool.Pool, dir string) error {
	deals, err := pool.Query(ctx, `SELECT DISTINCT deal FROM catalog.deal_tariff`)
	if err != nil {
		return err
	}
	slugs, err := pgx.CollectRows(deals, pgx.RowTo[string])
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(dir, "deals"), 0o755); err != nil {
		return err
	}
	for _, deal := range slugs {
		t, err := dealTariff(ctx, pool, deal)
		if err != nil {
			continue // the deal page no longer names a schedule: its file is left as it was
		}
		rows, err := pool.Query(ctx, `SELECT code, description, base_rate, base_pct::float8, category, outcome, free_year FROM catalog.deal_tariff WHERE deal=$1 ORDER BY code`, deal)
		if err != nil {
			return err
		}
		var lines [][]any
		counts := map[string]int{}
		var code, desc, rate, cat, outcome string
		var pct *float64
		var year int
		if _, err := pgx.ForEachRow(rows, []any{&code, &desc, &rate, &pct, &cat, &outcome, &year}, func() error {
			lines = append(lines, []any{code, desc, rate, pct, cat, outcome, year})
			counts[outcome]++
			return nil
		}); err != nil {
			return err
		}
		// what the market bought, per 6-digit product: [from all outside suppliers, from India]
		trade := map[string][2]int64{}
		tr, err := pool.Query(ctx, `SELECT hs6, from_all, from_india FROM catalog.deal_trade WHERE deal=$1`, deal)
		if err != nil {
			return err
		}
		var hs6 string
		var a, in int64
		if _, err := pgx.ForEachRow(tr, []any{&hs6, &a, &in}, func() error {
			trade[hs6] = [2]int64{a, in}
			return nil
		}); err != nil {
			return err
		}
		var readOn *string
		if err := pool.QueryRow(ctx, `SELECT to_char(max(loaded_on), 'YYYY-MM-DD') FROM catalog.deal_trade WHERE deal=$1`, deal).Scan(&readOn); err != nil {
			return err
		}
		// Names of the 4-digit groups, in plain words, for the groups that appear.
		names := map[string]string{}
		hn, err := pool.Query(ctx, `SELECT code, description FROM catalog.hs_heading WHERE length(code)=4`)
		if err != nil {
			return err
		}
		var hc, hd string
		if _, err := pgx.ForEachRow(hn, []any{&hc, &hd}, func() error {
			names[hc] = hd
			return nil
		}); err != nil {
			return err
		}
		// "Most to gain": per 4-digit group, the duty that falls to zero, weighted by what the
		// market already buys from India. A product counts once, at its highest duty.
		top, err := topGains(ctx, pool, deal, names)
		if err != nil {
			return err
		}
		used := map[string]string{}
		for _, l := range lines {
			h := l[0].(string)[:4]
			if n, ok := names[h]; ok {
				used[h] = n
			}
		}
		b, err := json.Marshal(map[string]any{
			"deal": deal, "source": t, "trade_read_on": readOn, "counts": counts, "top": top, "headings": used, "trade": trade, "rows": lines,
		})
		if err != nil {
			return err
		}
		target := filepath.Join(dir, "deals", deal+"-tariff.json")
		if err := os.WriteFile(target+".tmp", b, 0o644); err != nil {
			return err
		}
		if err := os.Rename(target+".tmp", target); err != nil {
			return err
		}
	}
	return nil
}

func topGains(ctx context.Context, pool *pgxpool.Pool, deal string, names map[string]string) ([]dealTop, error) {
	rows, err := pool.Query(ctx, `
		WITH p AS (
		  SELECT hs6, min(base_pct)::float8 lo, max(base_pct)::float8 hi, count(*) n,
		         count(*) FILTER (WHERE outcome='free_now') day_one, max(free_year) yr
		  FROM catalog.deal_tariff
		  WHERE deal=$1 AND outcome IN ('free_now','staged') AND base_pct > 0
		  GROUP BY hs6)
		SELECT left(p.hs6,4), min(p.lo), max(p.hi), sum(p.n)::int, sum(p.day_one)::int, max(p.yr),
		       coalesce(sum(t.from_india),0)::bigint, coalesce(sum(t.from_all),0)::bigint,
		       coalesce(sum(p.hi * t.from_india),0)::float8 AS weight
		FROM p LEFT JOIN catalog.deal_trade t ON t.deal=$1 AND t.hs6=p.hs6
		GROUP BY 1`, deal)
	if err != nil {
		return nil, err
	}
	type scored struct {
		dealTop
		weight float64
	}
	var all []scored
	var s scored
	if _, err := pgx.ForEachRow(rows, []any{&s.Heading, &s.DutyMin, &s.DutyMax, &s.Lines, &s.DayOne, &s.FreeYear, &s.FromIndia, &s.FromAll, &s.weight}, func() error {
		s.Name = names[s.Heading]
		if s.Name != "" && s.weight > 0 {
			all = append(all, s)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	sort.Slice(all, func(i, j int) bool { return all[i].weight > all[j].weight })
	if len(all) > 40 {
		all = all[:40]
	}
	out := make([]dealTop, len(all))
	for i, x := range all {
		out[i] = x.dealTop
	}
	return out, nil
}
