package ingest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Rate is one line of the RoDTEP schedule (Appendix 4R).
type Rate struct {
	Entry       int
	HSCode      string
	Description string
	UQC         string
	RateText    string
	RatePct     *float64
	Cap         *float64
}

const (
	uqcPat = `(?i:kg|u|m2|m3|m|l|kl|pa|mt|tu|g|t|c/k|ct|gi F/S)`
	// A percentage of export value, NIL, or for a few goods a fixed amount in rupees per unit.
	ratePat = `(?:\d+(?:\.\d+)?\s?%|(?i:nil)|Rs\.?\s?\d[\d,]*(?:\.\d+)?)`
	capPat  = `\d[\d,]*(?:\.\d+)?`
)

var (
	reRowStart = regexp.MustCompile(`^\s*(\d{1,5})\s+(\d{8})(?:\s+(.*))?$`)
	rePageEnd  = regexp.MustCompile(`^\s*Page \d+\s*$`)
	// "... description   Kg   0.5%   24": unit, rate and cap are optional but appear in this order at the end of a line.
	reTail    = regexp.MustCompile(`^(.*?)(?:^|\s{2,})(?:(` + uqcPat + `)\s+)?(` + ratePat + `)(?:\s+(` + capPat + `))?\s*$`)
	reUQCOnly = regexp.MustCompile(`^(.*?)(?:^|\s{2,})(` + uqcPat + `)\s*$`)
	reCapOnly = regexp.MustCompile(`^(.*?)(?:^|\s{3,})(` + capPat + `)\s*$`)
	reSpaces  = regexp.MustCompile(`\s+`)
)

// ParseRoDTEPSchedule reads the text of the schedule as produced by `pdftotext -layout`.
// A row starts with its serial number and 8-digit code; its description, unit, rate and cap
// may be spread over the following lines, because the PDF centres some cells vertically.
func ParseRoDTEPSchedule(text string) []Rate {
	var out []Rate
	var cur *Rate
	var desc []string
	flush := func() {
		if cur != nil {
			cur.Description = strings.TrimSpace(reSpaces.ReplaceAllString(strings.Join(desc, " "), " "))
			out = append(out, *cur)
		}
		cur, desc = nil, nil
	}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimRight(line, " \r\f")
		if rePageEnd.MatchString(line) {
			flush() // page headers and footers follow; skip until the next row starts
			continue
		}
		if m := reRowStart.FindStringSubmatch(line); m != nil {
			flush()
			n, _ := strconv.Atoi(m[1])
			cur = &Rate{Entry: n, HSCode: m[2]}
			line = m[3]
		} else if cur == nil {
			continue
		}
		rest := strings.TrimSpace(line)
		if rest == "" {
			continue
		}
		if m := reTail.FindStringSubmatch(rest); m != nil && cur.RateText == "" {
			rest = m[1]
			if m[2] != "" && cur.UQC == "" {
				cur.UQC = m[2]
			}
			cur.RateText = strings.ReplaceAll(m[3], " ", "")
			if strings.HasPrefix(cur.RateText, "Rs") {
				cur.RateText = "Rs " + strings.TrimLeft(cur.RateText, "Rs.") // fixed amount per unit, not a percentage
			} else if strings.EqualFold(cur.RateText, "nil") {
				zero := 0.0
				cur.RateText, cur.RatePct = "NIL", &zero
			} else if f, err := strconv.ParseFloat(strings.TrimSuffix(cur.RateText, "%"), 64); err == nil {
				cur.RatePct = &f
			}
			cur.Cap = parseCap(m[4])
		} else if m := reUQCOnly.FindStringSubmatch(rest); m != nil && cur.UQC == "" {
			rest, cur.UQC = m[1], m[2]
		} else if m := reCapOnly.FindStringSubmatch(rest); m != nil && cur.RateText != "" && cur.Cap == nil {
			rest, cur.Cap = m[1], parseCap(m[2])
		}
		if rest = strings.TrimSpace(rest); rest != "" {
			desc = append(desc, rest)
		}
	}
	flush()
	return out
}

func parseCap(s string) *float64 {
	if s == "" {
		return nil
	}
	f, err := strconv.ParseFloat(strings.ReplaceAll(s, ",", ""), 64)
	if err != nil {
		return nil
	}
	return &f
}

type seedLookup struct {
	ID            string `yaml:"id"`
	Title         string `yaml:"title"`
	Adapter       string `yaml:"adapter"`
	URL           string `yaml:"url"`
	SourceTitle   string `yaml:"source_title"`
	EffectiveFrom string `yaml:"effective_from"`
	// Amendments are later official notices that change codes in the list. They are applied in
	// the order written. One that cannot be read is left out and reported on the site instead.
	Amendments []lookupNote `yaml:"amendments"`
	NotApplied []lookupNote `yaml:"not_applied"`
}

type lookupNote struct {
	Title string `yaml:"title" json:"title"`
	URL   string `yaml:"url" json:"url"`
}

var (
	reAnnexure     = regexp.MustCompile(`^\s*Annexure-([A-Z])\s*$`)
	reAmendRow     = regexp.MustCompile(`^\s*(?:\d{1,4}\s+)?(\d{8})\s+(\S.*)$`)
	reAmendOmitted = regexp.MustCompile(`(?i)^omitted\.?$`)
)

// ParseRoDTEPAmendment reads a DGFT notice of "Changes in Tariff Items under RoDTEP Schedule 4R".
// Such a notice has annexures: A lists lines for Appendix 4R (ordinary exporters), B the same for
// Appendix 4RE (special zones and export units, which this list does not cover), and sometimes a
// further annexure listing codes removed from both. A row is either "<code> Omitted" or a new
// line with its unit, rate and cap. Only Annexure-A rows and removals are returned.
func ParseRoDTEPAmendment(text string) (lines []Rate, omitted []string) {
	var keep []string // the rows that concern Appendix 4R, renumbered so the schedule parser can read them
	section := ""
	n := 0
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimRight(line, " \r\f")
		if m := reAnnexure.FindStringSubmatch(line); m != nil {
			section = m[1]
			keep = append(keep, "Page 0") // the page heading that follows is not part of the row before it
			continue
		}
		if section == "" || section == "B" {
			continue
		}
		m := reAmendRow.FindStringSubmatch(line)
		if m == nil {
			if section == "A" && strings.TrimSpace(line) != "" && n > 0 {
				keep = append(keep, line) // a description that runs onto the next line
			}
			continue
		}
		if reAmendOmitted.MatchString(strings.TrimSpace(m[2])) {
			omitted = append(omitted, m[1])
			keep = append(keep, "Page 0") // ends the row before it, as a page break does
			continue
		}
		if section != "A" {
			continue
		}
		n++
		rest := strings.TrimSuffix(strings.TrimRight(m[2], " "), "/") // one rate is printed as "0.9%/"
		keep = append(keep, fmt.Sprintf("%d %s %s", n, m[1], rest))
	}
	for _, r := range ParseRoDTEPSchedule(strings.Join(keep, "\n")) {
		if r.RateText != "" { // a heading or note that happened to start with eight digits has no rate
			lines = append(lines, r)
		}
	}
	return lines, omitted
}

// ApplyAmendment returns the list with the notice's removals taken out and its lines added
// (or replaced, where the code was already listed).
func ApplyAmendment(rates []Rate, lines []Rate, omitted []string) []Rate {
	gone := map[string]bool{}
	for _, c := range omitted {
		gone[c] = true
	}
	fresh := map[string]Rate{}
	for _, l := range lines {
		fresh[l.HSCode] = l
		delete(gone, l.HSCode) // listed again with a rate in the same notice: it stays
	}
	out := make([]Rate, 0, len(rates)+len(lines))
	last := 0
	for _, r := range rates {
		if gone[r.HSCode] {
			continue
		}
		if f, ok := fresh[r.HSCode]; ok {
			f.Entry = r.Entry
			r = f
			delete(fresh, r.HSCode)
		}
		out = append(out, r)
		last = max(last, r.Entry)
	}
	for _, l := range lines { // new codes go at the end, in the notice's order
		if f, ok := fresh[l.HSCode]; ok {
			last++
			f.Entry = last
			out = append(out, f)
			delete(fresh, l.HSCode)
		}
	}
	return out
}

// LoadLookups downloads each reference list named in sources.yaml and replaces its rows.
// It needs the `pdftotext` program (poppler-utils).
func LoadLookups(ctx context.Context, pool *pgxpool.Pool, hc *http.Client, seedDir string) (map[string]int, error) {
	var cfg struct {
		Sources []seedSource `yaml:"sources"`
		Lookups []seedLookup `yaml:"lookups"`
	}
	if err := readYAML(filepath.Join(seedDir, "sources.yaml"), &cfg); err != nil {
		return nil, err
	}
	counts := map[string]int{}
	for _, l := range cfg.Lookups {
		if l.Adapter != "rodtep_schedule" {
			return counts, fmt.Errorf("lookup %s: unknown adapter %q", l.ID, l.Adapter)
		}
		pdf, err := fetch(ctx, hc, l.URL)
		if err != nil {
			return counts, fmt.Errorf("lookup %s: %w", l.ID, err)
		}
		text, err := pdfToText(ctx, pdf)
		if err != nil {
			return counts, fmt.Errorf("lookup %s: %w", l.ID, err)
		}
		rates := ParseRoDTEPSchedule(text)
		// The schedule has over ten thousand lines. Far fewer means the document or its layout changed:
		// keep the existing list rather than replace it with a broken one.
		if len(rates) < 5000 {
			return counts, fmt.Errorf("lookup %s: only %d rows parsed; refusing to replace the list", l.ID, len(rates))
		}
		pending := append([]lookupNote{}, l.NotApplied...)
		sourceTitle := l.SourceTitle
		for _, am := range l.Amendments {
			time.Sleep(perHostWait) // the notices are on the same site as the schedule
			lines, omitted, err := fetchAmendment(ctx, hc, am.URL)
			// A notice changes a few hundred codes at most. Nothing read, or thousands, means its layout changed.
			if err == nil && (len(lines)+len(omitted) < 10 || len(lines)+len(omitted) > 3000) {
				err = fmt.Errorf("%d lines and %d removals read", len(lines), len(omitted))
			}
			if err != nil {
				slog.Warn("code-change notice not applied", "lookup", l.ID, "notice", am.Title, "err", err)
				pending = append(pending, am)
				continue
			}
			before := len(rates)
			rates = ApplyAmendment(rates, lines, omitted)
			sourceTitle += "; with " + am.Title
			slog.Info("code-change notice applied", "lookup", l.ID, "notice", am.Title, "lines", len(lines), "removed", len(omitted), "rows_before", before, "rows_after", len(rates))
		}
		notApplied, _ := json.Marshal(pending)
		tx, err := pool.Begin(ctx)
		if err != nil {
			return counts, err
		}
		defer tx.Rollback(ctx)
		if _, err = tx.Exec(ctx, `
			INSERT INTO catalog.lookup (id, title, source_title, source_url, effective_from, not_applied, row_count, loaded_at)
			VALUES ($1,$2,$3,$4,$5::date,$6,$7,now())
			ON CONFLICT (id) DO UPDATE SET title=$2, source_title=$3, source_url=$4, effective_from=$5::date,
			  not_applied=$6, row_count=$7, loaded_at=now()`,
			l.ID, l.Title, sourceTitle, l.URL, l.EffectiveFrom, notApplied, len(rates)); err != nil {
			return counts, err
		}
		if _, err = tx.Exec(ctx, `DELETE FROM catalog.rodtep_rate WHERE lookup_id=$1`, l.ID); err != nil {
			return counts, err
		}
		_, err = tx.CopyFrom(ctx, pgx.Identifier{"catalog", "rodtep_rate"},
			[]string{"lookup_id", "entry", "hs_code", "description", "uqc", "rate_text", "rate_pct", "cap"},
			pgx.CopyFromSlice(len(rates), func(i int) ([]any, error) {
				r := rates[i]
				return []any{l.ID, r.Entry, r.HSCode, r.Description, r.UQC, r.RateText, r.RatePct, r.Cap}, nil
			}))
		if err != nil {
			return counts, fmt.Errorf("lookup %s: %w", l.ID, err)
		}
		if err = tx.Commit(ctx); err != nil {
			return counts, err
		}
		counts[l.ID] = len(rates)
	}
	return counts, nil
}

func fetchAmendment(ctx context.Context, hc *http.Client, url string) ([]Rate, []string, error) {
	pdf, err := fetch(ctx, hc, url)
	if err != nil {
		return nil, nil, err
	}
	text, err := pdfToText(ctx, pdf)
	if err != nil {
		return nil, nil, err
	}
	lines, omitted := ParseRoDTEPAmendment(text)
	return lines, omitted, nil
}

func pdfToText(ctx context.Context, pdf []byte) (string, error) {
	if !bytes.HasPrefix(pdf, []byte("%PDF")) {
		return "", errors.New("downloaded file is not a PDF")
	}
	f, err := os.CreateTemp("", "lookup-*.pdf")
	if err != nil {
		return "", err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(pdf); err != nil {
		return "", err
	}
	f.Close()
	out, err := exec.CommandContext(ctx, "pdftotext", "-layout", f.Name(), "-").Output()
	if err != nil {
		return "", fmt.Errorf("pdftotext (is poppler-utils installed?): %w", err)
	}
	return string(out), nil
}

// exportLookups writes each loaded list as compact JSON: one array per row
// [code, description, unit, rate as printed, cap or null].
func exportLookups(ctx context.Context, pool *pgxpool.Pool, dir string) (int, error) {
	rows, err := pool.Query(ctx, `SELECT id, title, source_title, source_url, to_char(effective_from,'YYYY-MM-DD'), not_applied, loaded_at FROM catalog.lookup`)
	if err != nil {
		return 0, err
	}
	type meta struct {
		ID            string          `json:"id"`
		Title         string          `json:"title"`
		SourceTitle   string          `json:"source_title"`
		SourceURL     string          `json:"source_url"`
		EffectiveFrom *string         `json:"effective_from"`
		NotApplied    json.RawMessage `json:"not_applied"`
		LoadedAt      any             `json:"loaded_at"`
		Rows          [][]any         `json:"rows"`
	}
	metas, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (meta, error) {
		var m meta
		return m, r.Scan(&m.ID, &m.Title, &m.SourceTitle, &m.SourceURL, &m.EffectiveFrom, &m.NotApplied, &m.LoadedAt)
	})
	if err != nil {
		return 0, err
	}
	for _, m := range metas {
		rs, err := pool.Query(ctx, `SELECT hs_code, description, uqc, rate_text, cap FROM catalog.rodtep_rate WHERE lookup_id=$1 ORDER BY hs_code, entry`, m.ID)
		if err != nil {
			return 0, err
		}
		m.Rows, err = pgx.CollectRows(rs, func(r pgx.CollectableRow) ([]any, error) {
			var code, d, u, rt string
			var c *float64
			if err := r.Scan(&code, &d, &u, &rt, &c); err != nil {
				return nil, err
			}
			return []any{code, d, u, rt, c}, nil
		})
		if err != nil {
			return 0, err
		}
		b, err := json.Marshal(m)
		if err != nil {
			return 0, err
		}
		target := filepath.Join(dir, "lookups", m.ID+".json")
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return 0, err
		}
		if err := os.WriteFile(target+".tmp", b, 0o644); err != nil {
			return 0, err
		}
		if err := os.Rename(target+".tmp", target); err != nil {
			return 0, err
		}
	}
	return len(metas), nil
}
