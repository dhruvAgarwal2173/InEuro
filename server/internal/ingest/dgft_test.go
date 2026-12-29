package ingest

import (
	"os"
	"strings"
	"testing"
)

func TestParseDGFTList(t *testing.T) {
	f, err := os.Open("../../../data/fixtures/dgft/notification.html")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	items, err := ParseDGFTList(f)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 6 {
		t.Fatalf("got %d items, want 6", len(items))
	}
	first := items[0]
	if first.Number != "54/2026-27" || first.Date == nil || first.Date.Format("2006-01-02") != "2026-12-12" {
		t.Errorf("first row parsed wrongly: %+v", first)
	}
	if !strings.HasPrefix(first.URL, "https://content.dgft.gov.in/") || !strings.Contains(first.Title, "raw sugar") {
		t.Errorf("first row link or title wrong: %+v", first)
	}
	seen := map[string]bool{}
	for _, it := range items {
		if seen[it.Key] {
			t.Errorf("duplicate key for %s", it.Number)
		}
		seen[it.Key] = true
	}
}

func TestParseDGFTListRejectsChangedLayout(t *testing.T) {
	if _, err := ParseDGFTList(strings.NewReader("<html><body><h1>Service unavailable</h1></body></html>")); err == nil {
		t.Fatal("a page without the table must be an error, not an empty list")
	}
}

func TestMatchSchemes(t *testing.T) {
	kw := map[string][]string{"rodtep": {"RoDTEP"}, "epcg": {"EPCG"}}
	got := matchSchemes("Extension of RoDTEP scheme for exports beyond 31.12.2026", kw)
	if len(got) != 1 || got[0] != "rodtep" {
		t.Errorf("got %v", got)
	}
}
