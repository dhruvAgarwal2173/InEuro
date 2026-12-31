package ingest

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestTheNoticesFileIsValid(t *testing.T) {
	var f struct {
		Notices []NoticeNote `yaml:"notices"`
	}
	if err := readYAML(filepath.Join("..", "..", "..", "data", "seed", "notices.yaml"), &f); err != nil {
		t.Fatal(err)
	}
	if len(f.Notices) == 0 {
		t.Fatal("no notices read")
	}
	if err := checkNoticeNotes(f.Notices); err != nil {
		t.Error(err)
	}
	for _, n := range f.Notices {
		// the voice rules of the seed files: never "free" as a price, and no advice
		for _, bad := range []string{"for free", "free of charge", "you should", "we recommend"} {
			if strings.Contains(strings.ToLower(n.Says), bad) {
				t.Errorf("%s: says contains %q", n.Number, bad)
			}
		}
	}
}

func TestANoticeNoteThatWouldMisleadIsRefused(t *testing.T) {
	ok := NoticeNote{Number: "04/2026-27", Date: "2026-04-06", Status: "restricted", Says: "Wood pellets need an export authorisation.", Codes: []string{"44013100"}, Checked: "31 Dec 2026"}
	if err := checkNoticeNotes([]NoticeNote{ok}); err != nil {
		t.Fatalf("a good note was refused: %v", err)
	}
	change := func(f func(*NoticeNote)) []NoticeNote { n := ok; f(&n); return []NoticeNote{n} }
	bad := map[string][]NoticeNote{
		"no number":              change(func(n *NoticeNote) { n.Number = "" }),
		"date not a day":         change(func(n *NoticeNote) { n.Date = "6 Apr 2026" }),
		"unknown status":         change(func(n *NoticeNote) { n.Status = "banned" }),
		"nothing said":           change(func(n *NoticeNote) { n.Says = "See notice." }),
		"too long":               change(func(n *NoticeNote) { n.Says = strings.Repeat("word ", 70) + "end" }),
		"no codes":               change(func(n *NoticeNote) { n.Codes = nil }),
		"a code that is no code": change(func(n *NoticeNote) { n.Codes = []string{"4401.31"} }),
		"replaced by itself":     change(func(n *NoticeNote) { n.ReplacedBy = n.Number }),
		"replaced by a stranger": change(func(n *NoticeNote) { n.ReplacedBy = "99/2026-27" }),
		"not said when read":     change(func(n *NoticeNote) { n.Checked = "" }),
		"listed twice":           {ok, ok},
	}
	for name, list := range bad {
		if err := checkNoticeNotes(list); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
