// Command ingest maintains the scheme catalogue. It runs to completion and exits,
// so it can be a scheduled job (`ingest run`), or keep time itself (`ingest watch`, every INGEST_EVERY).
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"sarvam-hackathon26/server/internal/ingest"
	"sarvam-hackathon26/server/internal/pdfread"
	"sarvam-hackathon26/server/internal/platform"
	"sarvam-hackathon26/server/internal/sarvam"
)

const usage = `usage:
  ingest seed <dir>      load curated sources.yaml and schemes.yaml
  ingest run [--force]   check every source that is due (--force: all of them)
  ingest watch           stay running and do a refresh run every INGEST_EVERY (default 48h); each source is still checked only when its own interval has passed
  ingest read [file.pdf] read the PDFs of notices not read yet into catalog.notice_text (needs pdftotext; for scans a local OCR program, see docs/SETUP.md); with a file, print what the reader makes of it and store nothing
  ingest lookups <dir>   download and load the reference lists named in sources.yaml (needs pdftotext)
  ingest tariff          download India's tariff schedule from DGFT now and rebuild products (needs SARVAM_API_KEY)
  ingest products        rebuild the product table from what is already downloaded, link products to schemes, embed them
  ingest export <dir>    write the published catalogue as JSON for the website (English, plus each language that has stored translations)
  ingest translate <dir> [lang ...]   translate new catalogue text into the site languages and write their files (needs SARVAM_API_KEY)
  ingest review-sheet <lang> <file>   write a language's translations as a CSV for a reviewer
  ingest review-apply <lang> <file> <reviewer>   read the reviewed CSV back (status approved or rejected)
  ingest worksheet <csv> write the list of details still missing, with who to ask`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	limit := 20 * time.Minute
	if os.Args[1] == "watch" {
		limit = 100 * 365 * 24 * time.Hour // runs until stopped; each refresh inside it has its own limit
	}
	if os.Args[1] == "translate" {
		limit = 4 * time.Hour // thousands of paced requests; it stores as it goes and can be run again
	}
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()

	if os.Args[1] == "read" && len(os.Args) > 2 { // try the reader on one file: no database needed
		doc, err := pdfread.ReadFile(ctx, os.Args[2])
		if err != nil {
			fail(err)
		}
		fmt.Print(doc.Text())
		if n := doc.Unread(); len(n) > 0 {
			fail(fmt.Errorf("%d page(s) could not be read: %s", len(n), doc.Pages[n[0]-1].Note))
		}
		return
	}

	pool, err := platform.Connect(ctx, platform.MustEnv("INGEST_DATABASE_URL"))
	if err != nil {
		fail(err)
	}
	defer pool.Close()

	arg := func(i int) string {
		if len(os.Args) <= i {
			fmt.Fprintln(os.Stderr, usage)
			os.Exit(2)
		}
		return os.Args[i]
	}

	switch os.Args[1] {
	case "seed":
		n, changed, err := ingest.Seed(ctx, pool, arg(2))
		if err != nil {
			fail(err)
		}
		slog.Info("seed loaded", "schemes", n, "new_versions", changed)
	case "watch":
		every, err := refreshEvery(os.Getenv("INGEST_EVERY"))
		if err != nil {
			fail(err)
		}
		slog.Info("watching official sources", "every", every.String(), "paid_embedding", scheduledEmbedder() != nil)
		for {
			runCtx, done := context.WithTimeout(ctx, 20*time.Minute)
			res, err := ingest.Run(runCtx, pool, &http.Client{Timeout: 3 * time.Minute}, scheduledEmbedder(), false)
			done()
			if err != nil { // a failed run is logged and tried again next time; the watcher keeps going
				slog.Error("refresh run failed", "err", err)
			} else {
				slog.Info("run finished", "checked", res.Checked, "changed", res.Changed,
					"new_items", res.NewItems, "review_items", res.ReviewItems, "errors", len(res.Errors), "next", time.Now().Add(every).Format(time.RFC1123))
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(every):
			}
		}
	case "run":
		force := len(os.Args) > 2 && os.Args[2] == "--force"
		res, err := ingest.Run(ctx, pool, &http.Client{Timeout: 3 * time.Minute}, scheduledEmbedder(), force)
		if err != nil {
			fail(err)
		}
		slog.Info("run finished", "checked", res.Checked, "changed", res.Changed,
			"new_items", res.NewItems, "review_items", res.ReviewItems, "errors", len(res.Errors))
		if len(res.Errors) > 0 {
			os.Exit(1) // lets the scheduler alert on a failed source
		}
	case "read":
		res, err := ingest.ReadNotices(ctx, pool, &http.Client{Timeout: 3 * time.Minute}, 100)
		if err != nil {
			fail(err)
		}
		slog.Info("notices read", "read", res.Read, "not_read", res.Failed)
		if res.Failed > 0 {
			os.Exit(1)
		}
	case "lookups":
		counts, err := ingest.LoadLookups(ctx, pool, &http.Client{Timeout: 3 * time.Minute}, arg(2))
		if err != nil {
			fail(err)
		}
		for id, n := range counts {
			slog.Info("lookup loaded", "id", id, "rows", n)
		}
	case "deal-tariff":
		// ingest deal-tariff <deal>: load the deal's published tariff schedule (needs pdftotext)
		// and what the importing market buys of each product
		hc := &http.Client{Timeout: 5 * time.Minute}
		n, err := ingest.LoadDealTariff(ctx, pool, hc, arg(2))
		if err != nil {
			fail(err)
		}
		slog.Info("deal tariff schedule loaded", "deal", arg(2), "lines", n)
		if n, err = ingest.LoadDealTrade(ctx, pool, hc, arg(2)); err != nil {
			slog.Warn("trade figures not loaded; the schedule is still usable", "err", err)
		} else {
			slog.Info("trade figures loaded", "deal", arg(2), "products", n)
		}
	case "tariff":
		// download India's tariff schedule now, whatever the schedule says, then rebuild products
		var url string
		if err := pool.QueryRow(ctx, `SELECT url FROM catalog.source WHERE adapter='dgft_itchs' AND enabled`).Scan(&url); err != nil {
			fail(fmt.Errorf("no enabled dgft_itchs source: run seed first (%w)", err))
		}
		changed, lines, err := ingest.RefreshTariff(ctx, pool, &http.Client{Timeout: 3 * time.Minute}, "dgft-itchs", url)
		if err != nil {
			fail(err)
		}
		slog.Info("tariff schedule downloaded", "lines", lines, "changed", changed)
		n, embedded, err := ingest.LoadProducts(ctx, pool, embedder())
		if err != nil {
			fail(err)
		}
		slog.Info("products loaded", "products", n, "newly_embedded", embedded)
	case "products":
		n, embedded, err := ingest.LoadProducts(ctx, pool, embedder())
		if err != nil {
			fail(err)
		}
		slog.Info("products loaded", "products", n, "newly_embedded", embedded)
	case "export":
		n, err := ingest.Export(ctx, pool, arg(2))
		if err != nil {
			fail(err)
		}
		slog.Info("catalogue exported", "schemes", n)
		writeTranslated(ctx, pool, arg(2))
	case "pending":
		// ingest pending <export-dir> <lang>: print, as JSON, the English pieces not yet translated into lang
		pieces, err := ingest.PendingPieces(ctx, pool, arg(2), arg(3))
		if err != nil {
			fail(err)
		}
		if err := json.NewEncoder(os.Stdout).Encode(pieces); err != nil {
			fail(err)
		}
	case "load-translations":
		// ingest load-translations <lang> <file.json>: store translations made outside the paid service
		raw, err := os.ReadFile(arg(3))
		if err != nil {
			fail(err)
		}
		pieces := map[string]string{}
		if err := json.Unmarshal(raw, &pieces); err != nil {
			fail(err)
		}
		stored, refused, err := ingest.StoreTranslations(ctx, pool, arg(2), pieces)
		if err != nil {
			fail(err)
		}
		slog.Info("translations stored", "lang", arg(2), "stored", stored, "refused_lost_a_protected_word", refused)
	case "translate":
		// ingest translate <export-dir> [lang ...]: translate new catalogue text, then write each language's files
		langs := ingest.SiteLanguages
		if len(os.Args) > 3 {
			langs = os.Args[3:]
		}
		var tr ingest.Translator
		if key := os.Getenv("SARVAM_API_KEY"); key != "" {
			tr = sarvam.New(key)
		}
		// Translation is charged per character, so the default is to report what would be sent and stop.
		send := os.Getenv("CONFIRM") == "yes"
		if err := ingest.TranslateCatalogue(ctx, pool, tr, arg(2), langs, send); err != nil {
			fail(err)
		}
		if !send {
			slog.Info("nothing was sent. Check the characters above against your translation price, then run again with CONFIRM=yes")
			return
		}
		writeTranslated(ctx, pool, arg(2))
	case "review-sheet":
		// ingest review-sheet <lang> <file.csv>
		n, err := ingest.ReviewSheet(ctx, pool, arg(2), arg(3))
		if err != nil {
			fail(err)
		}
		slog.Info("review sheet written", "lang", arg(2), "rows", n)
	case "review-apply":
		// ingest review-apply <lang> <file.csv> <reviewer name>
		ok, no, err := ingest.ApplyReview(ctx, pool, arg(2), arg(3), arg(4))
		if err != nil {
			fail(err)
		}
		slog.Info("review applied", "lang", arg(2), "approved", ok, "rejected", no)
	case "worksheet":
		n, err := ingest.Worksheet(ctx, pool, arg(2))
		if err != nil {
			fail(err)
		}
		slog.Info("worksheet written", "questions", n)
	default:
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
}

// embedder is the language service used to embed products; nil without a key.
// writeTranslated writes the catalogue in each site language from the stored translations.
// TRANSLATION_REVIEW=require publishes only what a reviewer approved; anything else (the default,
// "skip") publishes machine translations too, except those a reviewer rejected.
func writeTranslated(ctx context.Context, pool *pgxpool.Pool, dir string) {
	require := os.Getenv("TRANSLATION_REVIEW") == "require"
	counts, err := ingest.ExportTranslated(ctx, pool, dir, ingest.SiteLanguages, require)
	if err != nil {
		fail(err)
	}
	for lang, c := range counts {
		slog.Info("catalogue written", "lang", lang, "pieces_translated", c[0], "pieces_left_in_english", c[1], "review_required", require)
	}
}

func embedder() ingest.Embedder {
	if key := os.Getenv("SARVAM_API_KEY"); key != "" {
		return sarvam.New(key)
	}
	return nil
}

// scheduledEmbedder is the embedder for refresh runs nobody is watching. Embedding costs
// credits, so a scheduled run does it only when INGEST_SPEND=yes; otherwise new or changed
// products are stored without vectors and `make products` embeds them when you choose to.
func scheduledEmbedder() ingest.Embedder {
	if os.Getenv("INGEST_SPEND") == "yes" {
		return embedder()
	}
	return nil
}

// refreshEvery reads INGEST_EVERY: a number with h or m ("48h", "90m"), or a number of days ("2d").
func refreshEvery(s string) (time.Duration, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 48 * time.Hour, nil
	}
	var d time.Duration
	var err error
	if days, ok := strings.CutSuffix(s, "d"); ok {
		var n int
		n, err = strconv.Atoi(days)
		d = time.Duration(n) * 24 * time.Hour
	} else {
		d, err = time.ParseDuration(s)
	}
	if err != nil || d < 10*time.Minute {
		return 0, fmt.Errorf("INGEST_EVERY=%q is not usable: write something like 48h, 2d or 90m (10 minutes at least)", s)
	}
	return d, nil
}

func fail(err error) {
	slog.Error("ingest failed", "err", err)
	os.Exit(1)
}
