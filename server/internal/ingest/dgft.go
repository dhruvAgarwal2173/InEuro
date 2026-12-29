package ingest

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
)

// Item is one row of an official list page (a notification, notice or circular).
type Item struct {
	Key    string // stable identity of the row
	Number string
	Date   *time.Time
	Title  string
	URL    string
}

// ParseDGFTList reads a DGFT list page (notifications, public notices, trade notices, circulars).
// All four share one table: Sl.No | Number | Year | Description | Date | (hidden) | Attachment.
func ParseDGFTList(r io.Reader) ([]Item, error) {
	doc, err := goquery.NewDocumentFromReader(r)
	if err != nil {
		return nil, err
	}
	var items []Item
	doc.Find("#metaTable tbody tr").Each(func(_ int, tr *goquery.Selection) {
		td := tr.Find("td")
		if td.Length() < 5 {
			return
		}
		cell := func(i int) string { return strings.Join(strings.Fields(td.Eq(i).Text()), " ") }
		it := Item{Number: cell(1), Title: cell(3)}
		if t, err := time.Parse("02/01/2006", cell(4)); err == nil {
			it.Date = &t
		}
		if href, ok := tr.Find("a[href]").First().Attr("href"); ok {
			it.URL = strings.TrimSpace(href)
		}
		if it.Number == "" && it.Title == "" {
			return
		}
		// A re-issued attachment under the same number counts as a new item on purpose (corrigenda).
		sum := sha256.Sum256([]byte(it.Number + "|" + cell(4) + "|" + it.URL))
		it.Key = hex.EncodeToString(sum[:16])
		items = append(items, it)
	})
	if len(items) == 0 {
		// An empty result means the page layout changed or we were served an error page; never treat it as "no notices".
		return nil, errors.New("no rows found in #metaTable: page layout may have changed")
	}
	return items, nil
}

// Fingerprint identifies the parsed content of a page, ignoring markup that changes between fetches.
func Fingerprint(items []Item) string {
	h := sha256.New()
	for _, it := range items {
		io.WriteString(h, it.Key+"\x00"+it.Title+"\n")
	}
	return hex.EncodeToString(h.Sum(nil))
}
