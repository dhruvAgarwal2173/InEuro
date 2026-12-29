package ingest

import (
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// SiteLanguages are the languages the catalogue is published in besides English.
// Keep in step with TARGETS in web/scripts/translate-ui.ts.
var SiteLanguages = []string{"hi", "bn", "ta", "te", "kn", "ml", "mr", "gu", "pa", "od", "as"}

// Translator puts English text into another language (codes like "hi-IN").
type Translator interface {
	Translate(ctx context.Context, text, source, target string) (string, string, error)
}

// Which fields of the exported catalogue are prose for the reader. Everything else stays as
// published: scheme names, ministries, web addresses, the labels printed on official forms
// and the menu paths in `where`, because the reader has to find those exact English words
// on the government website.
var proseKeys = map[string]bool{
	"summary": true, "benefit": true, "eligibility_text": true, "how_to_apply": true, "text": true, "help": true,
	"prerequisites": true, "documents": true, "not_published": true, "intro": true, "short": true,
	"gets": true, "who": true, "first_step": true, "key_points": true,
}

func isProse(path []string) bool {
	if len(path) == 0 {
		return false
	}
	key := path[len(path)-1]
	parent := ""
	if len(path) > 1 {
		parent = path[len(path)-2]
	}
	switch key {
	case "title": // step, guide and journey titles; not the titles of official documents
		return parent != "sources"
	case "label": // the wording on our own link buttons; not labels printed on official forms
		return parent == "link"
	}
	return proseKeys[key]
}

// units cuts a text into pieces small enough to translate and to review: one per line,
// and a long line at its sentence ends.
func units(text string) []string {
	var out []string
	for _, line := range strings.Split(text, "\n") {
		for len(line) > 700 {
			cut := strings.LastIndex(line[:700], ". ")
			if cut < 200 {
				break
			}
			out = append(out, line[:cut+1])
			line = line[cut+2:]
		}
		out = append(out, line)
	}
	return out
}

func fingerprint(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:16])
}

// walk calls fn for every prose string in a decoded JSON document and stores what fn returns.
func walk(node any, path []string, fn func(string) string) any {
	switch v := node.(type) {
	case map[string]any:
		for k, child := range v {
			v[k] = walk(child, append(path, k), fn)
		}
		return v
	case []any:
		for i, child := range v {
			v[i] = walk(child, path, fn)
		}
		return v
	case string:
		if isProse(path) && strings.TrimSpace(v) != "" {
			return fn(v)
		}
	}
	return node
}

// actions.json (the plan steps) is not a core file: until a language has it translated, that
// language has no copy and the website shows the steps in English.
var catalogueFiles = []string{"schemes.json", "guides.json", "deals.json", "actions.json"}

// coreFiles are the ones a language must have (nearly) complete before it is published.
var coreFiles = map[string]bool{"schemes.json": true, "guides.json": true}

func readEnglish(dir, name string) (map[string]any, error) {
	b, err := os.ReadFile(filepath.Join(dir, "en", name))
	if err != nil {
		return nil, err
	}
	var doc map[string]any
	return doc, json.Unmarshal(b, &doc)
}

// Words that must come back unchanged: anything in double quotes (a button or a value to type
// on an official form) and web addresses. They are swapped for a neutral token before sending.
var keepRe = regexp.MustCompile(`"[^"\n]{1,80}"|“[^”\n]{1,80}”|\b(?:[a-z0-9-]+\.)+(?:gov\.in|org|in)\b(?:/[^\s),;]*)?`)

// The name of a button or menu after an instruction such as "click" or "select", recognised by
// its capital letters (the same rule the website uses to make these names bold). The reader has
// to find the English name on the official website, so it is not translated either.
var namedRe = regexp.MustCompile(`\b((?:[Cc]lick(?: on)?|[Tt]ap|[Pp]ress|[Ss]elect|[Cc]hoose|[Tt]ick|[Oo]pen|[Gg]o to|[Uu]nder|[Ee]nter|[Tt]ype) )((?:[A-Z][\w/&'-]*)(?: (?:[A-Z0-9][\w/&'-]*|of|and|for|to|in|&))*)`)
var trailingJoin = regexp.MustCompile(`(?: (?:of|and|for|to|in|&))+$`)

// NeedsProtection reports whether a piece of English names a button or menu outside quotes.
func NeedsProtection(s string) bool { return namedRe.MatchString(s) }

func hide(s string) (string, []string) {
	var kept []string
	token := func(m string) string {
		kept = append(kept, m)
		return fmt.Sprintf("XQ%dZ", len(kept))
	}
	out := keepRe.ReplaceAllStringFunc(s, token)
	out = namedRe.ReplaceAllStringFunc(out, func(m string) string {
		sub := namedRe.FindStringSubmatch(m)
		name := trailingJoin.ReplaceAllString(sub[2], "")
		if strings.HasPrefix(name, "XQ") { // already a protected quote
			return m
		}
		return sub[1] + token(name) + sub[2][len(name):]
	})
	return out, kept
}

func containsAll(s string, words []string) bool {
	for _, w := range words {
		if !strings.Contains(s, w) {
			return false
		}
	}
	return true
}

func show(s string, kept []string) (string, bool) {
	for i, k := range kept {
		token := fmt.Sprintf("XQ%dZ", i+1)
		if !strings.Contains(s, token) {
			return "", false
		}
		s = strings.Replace(s, token, k, 1)
	}
	return s, true
}

func translateWithRetry(ctx context.Context, tr Translator, text, target string) (string, error) {
	var err error
	for attempt := 0; attempt < 8; attempt++ {
		var out string
		if out, _, err = tr.Translate(ctx, text, "en-IN", target+"-IN"); err == nil {
			return out, nil
		}
		wait := 3 * time.Second
		if strings.Contains(err.Error(), "429") || strings.Contains(strings.ToLower(err.Error()), "rate limit") {
			wait = 20 * time.Second
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(wait):
		}
	}
	return "", err
}

// TranslateCatalogue sends every piece of catalogue prose that has no stored translation yet
// to the translation service and stores the result as status 'machine'. dir is the export
// folder; the English export must be there already. Safe to stop and run again.
//
// The translation service charges for every character sent. With send=false nothing is sent:
// the function only reports how much each language would send, so the cost can be judged first.
func TranslateCatalogue(ctx context.Context, pool *pgxpool.Pool, tr Translator, dir string, langs []string, send bool) error {
	if tr == nil && send {
		return errors.New("SARVAM_API_KEY is not set")
	}
	seen := map[string]bool{}
	var all []string
	for _, name := range catalogueFiles {
		doc, err := readEnglish(dir, name)
		if err != nil {
			return err
		}
		walk(doc, nil, func(s string) string {
			for _, u := range units(s) {
				if u = strings.TrimSpace(u); u != "" && !seen[u] {
					seen[u] = true
					all = append(all, u)
				}
			}
			return s
		})
	}
	for _, lang := range langs {
		have := map[string]bool{}
		rows, err := pool.Query(ctx, `SELECT source_hash, english, body, status FROM catalog.translation WHERE lang=$1`, lang)
		if err != nil {
			return err
		}
		var redo []string
		for rows.Next() {
			var h, english, body, status string
			if err := rows.Scan(&h, &english, &body, &status); err != nil {
				return err
			}
			// An unreviewed translation that dropped a protected word (a button name, a quoted
			// value, a web address) is thrown away and made again.
			if _, names := hide(english); status == "machine" && !containsAll(body, names) {
				redo = append(redo, h)
				continue
			}
			have[h] = true
		}
		rows.Close()
		if len(redo) > 0 && send {
			if _, err := pool.Exec(ctx, `DELETE FROM catalog.translation WHERE lang=$1 AND source_hash = ANY($2)`, lang, redo); err != nil {
				return err
			}
		}
		var batches [][]string
		size := 0
		for _, u := range all {
			if have[fingerprint(u)] {
				continue
			}
			if n := len(batches); n == 0 || len(batches[n-1]) == 10 || size+len(u) > 900 {
				batches, size = append(batches, nil), 0
			}
			batches[len(batches)-1] = append(batches[len(batches)-1], u)
			size += len(u)
		}
		if !send {
			pieces, chars := 0, 0
			for _, b := range batches {
				for _, u := range b {
					pieces++
					chars += len([]rune(u))
				}
			}
			slog.Info("would send for translation", "lang", lang, "pieces", pieces, "characters", chars, "requests", len(batches))
			continue
		}
		var mu sync.Mutex
		done, kept := 0, 0
		store := func(english, body string) error {
			_, err := pool.Exec(ctx, `INSERT INTO catalog.translation (lang, source_hash, english, body) VALUES ($1,$2,$3,$4)
				ON CONFLICT (lang, source_hash) DO NOTHING`, lang, fingerprint(english), english, body)
			return err
		}
		one := func(u string) error {
			hidden, names := hide(u)
			out, err := translateWithRetry(ctx, tr, hidden, lang)
			if err != nil {
				return err
			}
			body, ok := show(strings.TrimSpace(out), names)
			mu.Lock()
			defer mu.Unlock()
			if !ok || body == "" {
				kept++ // a protected word was lost: this piece stays English
				return nil
			}
			done++
			return store(u, body)
		}
		work := make(chan []string)
		errs := make(chan error, 3)
		var wg sync.WaitGroup
		for w := 0; w < 3; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for b := range work {
					// several pieces in one request, one per line; if the lines do not come back
					// one for one, send that batch piece by piece
					var hidden []string
					var names [][]string
					for _, u := range b {
						h, n := hide(u)
						hidden, names = append(hidden, h), append(names, n)
					}
					var lines []string
					if len(b) > 1 {
						out, err := translateWithRetry(ctx, tr, strings.Join(hidden, "\n"), lang)
						if err != nil {
							errs <- err
							return
						}
						for _, l := range strings.Split(out, "\n") {
							if l = strings.TrimSpace(l); l != "" {
								lines = append(lines, l)
							}
						}
					}
					if len(lines) == len(b) && len(b) > 1 {
						for i, u := range b {
							body, ok := show(lines[i], names[i])
							if !ok {
								if err := one(u); err != nil {
									errs <- err
									return
								}
								continue
							}
							mu.Lock()
							done++
							err := store(u, body)
							mu.Unlock()
							if err != nil {
								errs <- err
								return
							}
						}
						continue
					}
					for _, u := range b {
						if err := one(u); err != nil {
							errs <- err
							return
						}
					}
				}
			}()
		}
		var failed error
	send:
		for _, b := range batches {
			select {
			case work <- b:
			case failed = <-errs:
				break send
			}
		}
		close(work)
		wg.Wait()
		if failed == nil {
			select {
			case failed = <-errs:
			default:
			}
		}
		slog.Info("catalogue translated", "lang", lang, "pieces", len(all), "translated_now", done, "kept_english", kept)
		if failed != nil {
			return fmt.Errorf("%s: %w", lang, failed)
		}
	}
	return nil
}

// pruneGlance removes a scheme's key-facts card from a document when the card is not fully
// available in the language. The card is the first thing on the page; half of it in English
// would be worse than none, and without it the page simply shows its sections open.
func pruneGlance(doc map[string]any, have map[string]string) {
	schemes, _ := doc["schemes"].([]any)
	for _, item := range schemes {
		scheme, _ := item.(map[string]any)
		glance, ok := scheme["glance"].(map[string]any)
		if !ok {
			continue
		}
		complete := true
		walk(map[string]any{"glance": glance}, nil, func(s string) string {
			for _, u := range units(s) {
				if t := strings.TrimSpace(u); t != "" {
					if _, ok := have[fingerprint(t)]; !ok {
						complete = false
					}
				}
			}
			return s
		})
		if !complete {
			scheme["glance"] = nil
		}
	}
}

// ExportTranslated writes the catalogue in each language next to the English export.
// requireReview decides what is published: false = every stored translation except rejected ones;
// true = only translations a reviewer has approved, with everything else left in English.
func ExportTranslated(ctx context.Context, pool *pgxpool.Pool, dir string, langs []string, requireReview bool) (map[string][2]int, error) {
	counts := map[string][2]int{} // lang -> pieces in the language, pieces left in English
	for _, lang := range langs {
		where := `status <> 'rejected'`
		if requireReview {
			where = `status = 'approved'`
		}
		rows, err := pool.Query(ctx, `SELECT source_hash, english, body, status FROM catalog.translation WHERE lang=$1 AND `+where, lang)
		if err != nil {
			return nil, err
		}
		have := map[string]string{}
		for rows.Next() {
			var h, english, b, status string
			if err := rows.Scan(&h, &english, &b, &status); err != nil {
				return nil, err
			}
			// An unreviewed translation that changed a button name, a quoted value or a web address
			// is not published: that piece stays English until it is made again or a reviewer fixes it.
			if _, names := hide(english); status == "machine" && !containsAll(b, names) {
				continue
			}
			have[h] = b
		}
		rows.Close()
		if len(have) == 0 {
			// nothing to publish in this language: remove an old copy so the site falls back to English
			_ = os.RemoveAll(filepath.Join(dir, lang))
			continue
		}
		// A language that is only partly translated would give pages that switch between two
		// languages mid-paragraph. Without a review step, it is published only once nearly all of
		// it is there. (With review required, English for unapproved pieces is the intended result.)
		// The schemes and guides decide whether the language is published at all. A file added
		// later (the trade-deal pages) is judged on its own: until it is translated that file stays
		// English, without taking the rest of the language down with it.
		skip := map[string]bool{}
		if !requireReview {
			total, missing := 0, 0
			for _, name := range catalogueFiles {
				fileTotal, fileMissing := 0, 0
				doc, err := readEnglish(dir, name)
				if err != nil {
					return nil, err
				}
				pruneGlance(doc, have)
				walk(doc, nil, func(s string) string {
					for _, u := range units(s) {
						if t := strings.TrimSpace(u); t != "" {
							fileTotal++
							if _, ok := have[fingerprint(t)]; !ok {
								fileMissing++
							}
						}
					}
					return s
				})
				if coreFiles[name] {
					total, missing = total+fileTotal, missing+fileMissing
				} else if fileMissing*10 > fileTotal {
					skip[name] = true
					_ = os.Remove(filepath.Join(dir, lang, name))
					slog.Warn("file left in English for this language: translation incomplete", "lang", lang, "file", name, "pieces", fileTotal, "missing", fileMissing)
				}
			}
			if missing*10 > total { // more than a tenth still English
				slog.Warn("catalogue not published in this language yet: translation incomplete", "lang", lang, "pieces", total, "missing", missing)
				_ = os.RemoveAll(filepath.Join(dir, lang))
				continue
			}
		}
		var used, english int
		for _, name := range catalogueFiles {
			if skip[name] {
				continue
			}
			doc, err := readEnglish(dir, name)
			if err != nil {
				return nil, err
			}
			pruneGlance(doc, have)
			walk(doc, nil, func(s string) string {
				lines := strings.Split(s, "\n")
				for i, line := range lines {
					var parts []string
					for _, u := range units(line) {
						t := strings.TrimSpace(u)
						if t == "" {
							parts = append(parts, u)
						} else if b, ok := have[fingerprint(t)]; ok {
							parts = append(parts, b)
							used++
						} else {
							parts = append(parts, u)
							english++
						}
					}
					lines[i] = strings.Join(parts, " ")
				}
				return strings.Join(lines, "\n")
			})
			if _, ok := doc["lang"]; ok {
				doc["lang"] = lang
			}
			b, err := json.MarshalIndent(doc, "", "  ")
			if err != nil {
				return nil, err
			}
			target := filepath.Join(dir, lang, name)
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return nil, err
			}
			if err := os.WriteFile(target+".tmp", b, 0o644); err != nil {
				return nil, err
			}
			if err := os.Rename(target+".tmp", target); err != nil {
				return nil, err
			}
		}
		counts[lang] = [2]int{used, english}
	}
	return counts, nil
}

// ReviewSheet writes one language's translations as a CSV for a reviewer:
// fingerprint, English, translation, status. The reviewer corrects the translation column
// where needed and sets status to approved or rejected.
func ReviewSheet(ctx context.Context, pool *pgxpool.Pool, lang, path string) (int, error) {
	rows, err := pool.Query(ctx, `SELECT source_hash, english, body, status FROM catalog.translation WHERE lang=$1 ORDER BY status DESC, english`, lang)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	f, err := os.Create(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	w := csv.NewWriter(f)
	_ = w.Write([]string{"id", "english", "translation", "status"})
	n := 0
	for rows.Next() {
		var rec [4]string
		if err := rows.Scan(&rec[0], &rec[1], &rec[2], &rec[3]); err != nil {
			return n, err
		}
		_ = w.Write(rec[:])
		n++
	}
	w.Flush()
	return n, errors.Join(rows.Err(), w.Error())
}

// ApplyReview reads a reviewed sheet back. A row changes only if its status is approved or
// rejected; an approved row also takes the reviewer's wording.
func ApplyReview(ctx context.Context, pool *pgxpool.Pool, lang, path, reviewer string) (approved, rejected int, err error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, 0, err
	}
	defer f.Close()
	recs, err := csv.NewReader(f).ReadAll()
	if err != nil {
		return 0, 0, err
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, 0, err
	}
	defer tx.Rollback(ctx)
	for i, rec := range recs {
		if i == 0 || len(rec) < 4 {
			continue
		}
		status := strings.ToLower(strings.TrimSpace(rec[3]))
		if status != "approved" && status != "rejected" {
			continue
		}
		body := strings.TrimSpace(rec[2])
		if status == "approved" && body == "" {
			return 0, 0, fmt.Errorf("row %d: approved with an empty translation", i+1)
		}
		var tag pgx.Row = tx.QueryRow(ctx, `UPDATE catalog.translation SET status=$3, body=CASE WHEN $3='approved' THEN $4 ELSE body END,
			reviewed_by=$5, updated_at=now() WHERE lang=$1 AND source_hash=$2 RETURNING status`, lang, strings.TrimSpace(rec[0]), status, body, reviewer)
		var got string
		if err := tag.Scan(&got); errors.Is(err, pgx.ErrNoRows) {
			continue // the English has changed since the sheet was written
		} else if err != nil {
			return 0, 0, err
		}
		if status == "approved" {
			approved++
		} else {
			rejected++
		}
	}
	return approved, rejected, tx.Commit(ctx)
}

// PendingPieces lists the English catalogue pieces that have no stored translation in lang,
// for translating by some means other than the paid service. dir is the export folder.
func PendingPieces(ctx context.Context, pool *pgxpool.Pool, dir, lang string) ([]string, error) {
	have := map[string]bool{}
	rows, err := pool.Query(ctx, `SELECT source_hash FROM catalog.translation WHERE lang=$1`, lang)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var h string
		if err := rows.Scan(&h); err != nil {
			return nil, err
		}
		have[h] = true
	}
	rows.Close()
	out := []string{}
	for _, name := range catalogueFiles {
		doc, err := readEnglish(dir, name)
		if err != nil {
			return nil, err
		}
		walk(doc, nil, func(s string) string {
			for _, u := range units(s) {
				if u = strings.TrimSpace(u); u != "" && !have[fingerprint(u)] {
					have[fingerprint(u)] = true
					out = append(out, u)
				}
			}
			return s
		})
	}
	return out, nil
}

// StoreTranslations saves translations made outside the paid service (a map of English piece to
// its translation) as status 'machine'. A translation that dropped a protected word (a quoted
// on-screen label, a button name, a web address) is refused, as it is for the service.
// An existing translation is never overwritten.
func StoreTranslations(ctx context.Context, pool *pgxpool.Pool, lang string, pieces map[string]string) (stored, refused int, err error) {
	for english, body := range pieces {
		english, body = strings.TrimSpace(english), strings.TrimSpace(body)
		if _, names := hide(english); english == "" || body == "" || !containsAll(body, names) {
			refused++
			continue
		}
		tag, err := pool.Exec(ctx, `INSERT INTO catalog.translation (lang, source_hash, english, body) VALUES ($1,$2,$3,$4)
			ON CONFLICT (lang, source_hash) DO NOTHING`, lang, fingerprint(english), english, body)
		if err != nil {
			return stored, refused, err
		}
		stored += int(tag.RowsAffected())
	}
	return stored, refused, nil
}
