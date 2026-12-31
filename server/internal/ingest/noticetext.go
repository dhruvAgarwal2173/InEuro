package ingest

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"sarvam-hackathon26/server/internal/pdfread"
)

// Reading the notices themselves.
//
// The watcher learns of a notice from DGFT's list: a number, a date, a title and the address of
// a PDF. What the notice decides is inside the PDF, usually in a table, and most of them are
// scans. ReadNotices downloads the PDF of each notice that is linked to products and has no text
// stored yet, reads it on this machine (pdfread: text layer or local OCR, tables rebuilt from
// their ruled lines) and stores the text in catalog.notice_text. Nothing is decided from it here:
// the plain sentence a plan shows still comes from data/seed/notices.yaml. The stored text is
// what that sentence is written from, compact enough to hand to a language model in place of the
// page images.

// NoticeHosts are the only hosts a notice is downloaded from, whatever address the list gave.
var noticeHosts = []string{"content.dgft.gov.in", "www.dgft.gov.in", "dgft.gov.in"}

// NoticesRead says what a pass over the unread notices did.
type NoticesRead struct {
	Read, Failed int
	Errors       []string
}

// ReadNotices reads up to `limit` notices that have no stored text, newest first. A notice that
// cannot be downloaded or read is reported and left for the next pass; it never stops the others.
func ReadNotices(ctx context.Context, pool *pgxpool.Pool, hc *http.Client, limit int) (NoticesRead, error) {
	var res NoticesRead
	rows, err := pool.Query(ctx, `
		SELECT i.id, i.url FROM catalog.source_item i
		WHERE EXISTS (SELECT 1 FROM catalog.notice_product np WHERE np.source_item_id = i.id)
		  AND NOT EXISTS (SELECT 1 FROM catalog.notice_text t WHERE t.source_item_id = i.id)
		  AND i.url ILIKE 'https://%.pdf'
		ORDER BY i.item_date DESC NULLS LAST, i.id DESC LIMIT $1`, limit)
	if err != nil {
		return res, err
	}
	type notice struct {
		id  int64
		url string
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (notice, error) {
		var n notice
		return n, r.Scan(&n.id, &n.url)
	})
	if err != nil {
		return res, err
	}
	for i, n := range list {
		if i > 0 {
			select { // be polite: the PDFs all come from one host
			case <-ctx.Done():
				return res, ctx.Err()
			case <-time.After(perHostWait):
			}
		}
		if err := readNotice(ctx, pool, hc, n.id, n.url); err != nil {
			res.Failed++
			res.Errors = append(res.Errors, fmt.Sprintf("notice %d: %v", n.id, err))
			slog.Warn("notice not read", "item", n.id, "err", err)
			continue
		}
		res.Read++
	}
	return res, nil
}

func readNotice(ctx context.Context, pool *pgxpool.Pool, hc *http.Client, id int64, address string) error {
	address = strings.ReplaceAll(address, " ", "%20") // DGFT lists file names with spaces in them
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "https" || !oneOf(noticeHosts, u.Hostname()) {
		return fmt.Errorf("not an address a notice is read from: %q", address)
	}
	pdf, err := fetch(ctx, hc, u.String())
	if err != nil {
		return err
	}
	doc, err := pdfread.Read(ctx, pdf)
	if err != nil {
		return err
	}
	return storeNoticeText(ctx, pool, id, doc)
}

// storeNoticeText keeps what was read. A document of which no page could be read is not stored:
// it stays on the list, and is read on the first pass that has an OCR program to read it with.
func storeNoticeText(ctx context.Context, pool *pgxpool.Pool, id int64, doc pdfread.Doc) error {
	unread := len(doc.Unread())
	if len(doc.Pages) == 0 || unread == len(doc.Pages) {
		why := "the PDF has no pages"
		if len(doc.Pages) > 0 {
			why = doc.Pages[0].Note
		}
		return fmt.Errorf("no page could be read: %s", why)
	}
	method, doubtful, conf, ocr := "text", 0, 0.0, 0
	for _, p := range doc.Pages {
		doubtful += p.Doubtful
		if p.Method == "ocr" {
			method = "ocr"
			conf += p.Confidence
			ocr++
		}
	}
	if ocr > 0 {
		conf /= float64(ocr)
	}
	_, err := pool.Exec(ctx, `
		INSERT INTO catalog.notice_text (source_item_id, text, pages, pages_unread, method, doubtful, confidence)
		VALUES ($1,$2,$3,$4,$5,$6,$7)
		ON CONFLICT (source_item_id) DO UPDATE SET text = EXCLUDED.text, pages = EXCLUDED.pages,
		  pages_unread = EXCLUDED.pages_unread, method = EXCLUDED.method, doubtful = EXCLUDED.doubtful,
		  confidence = EXCLUDED.confidence, read_at = now()`,
		id, doc.Text(), len(doc.Pages), unread, method, doubtful, conf)
	return err
}
