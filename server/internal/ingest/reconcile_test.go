package ingest

import (
	"reflect"
	"testing"
)

const since = "2025-12-31"

func note(prefix, status, date, number string) Fact {
	return Fact{Kind: "notice", Prefix: prefix, Status: status, Says: "What notice " + number + " decided.", Date: date, Number: number, URL: "https://content.dgft.gov.in/" + number + ".pdf"}
}
func unread(prefix, date, number string) Fact {
	return Fact{Kind: "notice", Prefix: prefix, Date: date, Number: number, Title: "Amendment in export policy", URL: "https://content.dgft.gov.in/" + number + ".pdf"}
}
func rule(id, prefix, status, date string) Fact {
	return Fact{Kind: "rule", Prefix: prefix, Status: status, Says: "Our summary.", Date: date, LicenceID: id}
}
func linked(f Fact, id string) Fact { f.LicenceID = id; return f }

func numbers(facts []Fact) []string {
	out := []string{}
	for _, f := range facts {
		if f.Kind == "rule" {
			out = append(out, f.LicenceID)
		} else {
			out = append(out, f.Number)
		}
	}
	return out
}

func TestReconcile(t *testing.T) {
	cases := []struct {
		name      string
		code      string
		facts     []Fact
		items     []string
		status    string
		facts_    []string // the facts kept, in order
		pending   []string
		conflicts []string
	}{
		{name: "nothing is known", code: "610910", facts: []Fact{note("44013100", "restricted", "2026-04-06", "04")}, status: "", facts_: []string{}, pending: []string{}},
		{name: "one read notice about the item", code: "44013100", facts: []Fact{note("44013100", "restricted", "2026-04-06", "04")}, status: "restricted", facts_: []string{"04"}, pending: []string{}},
		{name: "the notice names one of the product's two items: some kinds", code: "440131", items: []string{"44013100", "44013900"}, facts: []Fact{note("44013100", "restricted", "2026-04-06", "04")}, status: "varies", facts_: []string{"04"}, pending: []string{}},
		{name: "the notice names the product's only item: the whole product", code: "440131", items: []string{"44013100"}, facts: []Fact{note("44013100", "restricted", "2026-04-06", "04")}, status: "restricted", facts_: []string{"04"}, pending: []string{}},
		{name: "the notice names every item between its codes: the whole product", code: "100630", items: []string{"10063011", "10063012", "10063019"}, facts: []Fact{note("10063011", "free_with_conditions", "2026-11-09", "47"), note("10063012", "free_with_conditions", "2026-11-09", "47"), note("10063019", "free_with_conditions", "2026-11-09", "47")}, status: "free_with_conditions", facts_: []string{"47"}, pending: []string{}},
		{name: "a notice for the heading covers the whole product", code: "100630", facts: []Fact{note("1006", "free_with_conditions", "2026-11-09", "47")}, status: "free_with_conditions", facts_: []string{"47"}, pending: []string{}},
		{name: "the more specific fact decides, whatever its date", code: "10063012", facts: []Fact{note("1006", "prohibited", "2026-11-09", "9"), note("10063012", "free", "2026-01-01", "1")}, status: "free", facts_: []string{"1", "9"}, pending: []string{}},
		{name: "equally specific: the newest decides", code: "110100", facts: []Fact{note("1101", "prohibited", "2026-01-16", "55"), note("1101", "free", "2026-08-24", "34")}, status: "free", facts_: []string{"34", "55"}, pending: []string{}},
		{name: "a notice folded into the rule row that sums it up", code: "100630", facts: []Fact{rule("rice-rule", "1006", "free_with_conditions", "2026-12-31"), note("1006", "free_with_conditions", "2026-11-09", "47")}, status: "free_with_conditions", facts_: []string{"rice-rule"}, pending: []string{}},
		{name: "folded too when it names narrower codes and says the same", code: "100630", items: []string{"10063011", "10063012"}, facts: []Fact{rule("rice-rule", "1006", "free_with_conditions", "2026-12-31"), note("10063011", "free_with_conditions", "2026-11-09", "47"), note("10063012", "free_with_conditions", "2026-11-09", "47")}, status: "free_with_conditions", facts_: []string{"rice-rule"}, pending: []string{}},
		{name: "an older notice that disagrees with the row at the same level is folded: the row is the newer summary", code: "170199", facts: []Fact{rule("sugar-rule", "1701", "restricted", "2026-12-31"), note("1701", "prohibited", "2026-05-13", "16")}, status: "restricted", facts_: []string{"sugar-rule"}, pending: []string{}},
		{name: "an older unread notice inside the row's goods is folded, not pending", code: "070310", facts: []Fact{rule("onion-rule", "0703", "free", "2026-12-31"), unread("0703", "2026-09-13", "28")}, status: "free", facts_: []string{"onion-rule"}, pending: []string{}},
		{name: "a read notice about one kind, saying otherwise, is the more exact fact", code: "10019910", facts: []Fact{rule("wheat-rule", "1001", "mixed", "2026-12-31"), note("10019910", "free", "2026-08-24", "35")}, status: "free", facts_: []string{"35", "wheat-rule"}, pending: []string{}},
		{name: "and for the product above it, the answer depends on the kind", code: "100199", items: []string{"10019910", "10019920"}, facts: []Fact{rule("wheat-rule", "1001", "mixed", "2026-12-31"), note("10019910", "free", "2026-08-24", "35")}, status: "varies", facts_: []string{"wheat-rule", "35"}, pending: []string{}},
		{name: "a notice outside the row's goods is its own fact", code: "110100", items: []string{"11010000"}, facts: []Fact{rule("wheat-rule", "1001", "mixed", "2026-12-31"), linked(note("11010000", "free", "2026-08-24", "34"), "wheat-rule")}, status: "free", facts_: []string{"34"}, pending: []string{}},
		{name: "a notice newer than the rule row: both kept, notice first, filed", code: "170199", facts: []Fact{rule("sugar-rule", "1701", "restricted", "2026-12-31"), note("1701", "prohibited", "2027-01-05", "70")}, status: "prohibited", facts_: []string{"70", "sugar-rule"}, pending: []string{}, conflicts: []string{"stale_rule"}},
		{name: "an unread notice newer than the row is pending, and filed", code: "170199", facts: []Fact{rule("sugar-rule", "1701", "restricted", "2026-12-31"), unread("1701", "2027-01-05", "70")}, status: "restricted", facts_: []string{"sugar-rule"}, pending: []string{"70"}, conflicts: []string{"stale_rule"}},
		{name: "a recent unread notice is pending and decides nothing", code: "440131", facts: []Fact{unread("4401", "2026-12-20", "88")}, status: "", facts_: []string{}, pending: []string{"88"}},
		{name: "an old unread notice is not mentioned", code: "440131", facts: []Fact{unread("4401", "2024-12-20", "12")}, status: "", facts_: []string{}, pending: []string{}},
		{name: "an unread notice does not undo what was read", code: "100630", facts: []Fact{note("1006", "free_with_conditions", "2026-11-09", "47"), unread("1006", "2026-12-28", "90")}, status: "free_with_conditions", facts_: []string{"47"}, pending: []string{"90"}},
		{name: "some kinds are stricter than the product", code: "100199", facts: []Fact{note("1001", "free", "2026-08-24", "35"), note("10019920", "prohibited", "2026-08-24", "36")}, status: "varies", facts_: []string{"35", "36"}, pending: []string{}},
		{name: "a rule that says it depends on the kind", code: "100199", facts: []Fact{rule("wheat-rule", "1001", "mixed", "2026-12-31")}, status: "varies", facts_: []string{"wheat-rule"}, pending: []string{}},
		{name: "a fact that is not about permission sets no status", code: "12119054", facts: []Fact{note("12119054", "other", "2026-10-30", "46")}, status: "", facts_: []string{"46"}, pending: []string{}},
		{name: "same goods, same day, different answers: the stricter, and filed", code: "440131", facts: []Fact{note("4401", "free", "2026-04-06", "5"), note("4401", "restricted", "2026-04-06", "4")}, status: "restricted", facts_: []string{"4", "5"}, pending: []string{}, conflicts: []string{"same_day"}},
		{name: "one notice reached through two of its codes is one fact, about the whole product", code: "10019910", facts: []Fact{note("10019910", "free", "2026-08-24", "35"), note("1001", "free", "2026-08-24", "35")}, status: "free", facts_: []string{"35"}, pending: []string{}},
		{name: "a rule row with several codes under the product stands once", code: "020230", facts: []Fact{rule("meat-rule", "0202", "prohibited", "2026-12-31"), rule("meat-rule", "02023000", "prohibited", "2026-12-31")}, status: "prohibited", facts_: []string{"meat-rule"}, pending: []string{}},
	}
	for _, c := range cases {
		pos, conflicts := Reconcile(c.code, c.facts, since, c.items)
		if pos.Status != c.status {
			t.Errorf("%s: status %q, want %q", c.name, pos.Status, c.status)
		}
		if got := numbers(pos.Facts); !reflect.DeepEqual(got, c.facts_) {
			t.Errorf("%s: facts %v, want %v", c.name, got, c.facts_)
		}
		if got := numbers(pos.Pending); !reflect.DeepEqual(got, c.pending) {
			t.Errorf("%s: pending %v, want %v", c.name, got, c.pending)
		}
		why := []string{}
		for _, x := range conflicts {
			why = append(why, x.Why)
		}
		if len(why) != len(c.conflicts) || (len(why) > 0 && !reflect.DeepEqual(why, c.conflicts)) {
			t.Errorf("%s: conflicts %v, want %v", c.name, why, c.conflicts)
		}
	}
}

func TestReconcileDoesNotDependOnTheOrderOfTheFacts(t *testing.T) {
	facts := []Fact{rule("wheat-rule", "1001", "mixed", "2026-12-31"), note("10019910", "free", "2026-08-24", "35"), note("1001", "prohibited", "2027-01-02", "71"), unread("10", "2026-12-30", "95"), note("10019920", "prohibited", "2026-08-24", "36")}
	want, _ := Reconcile("100199", facts, since, []string{"10019910", "10019920"})
	for i := range facts {
		turned := append(append([]Fact{}, facts[i:]...), facts[:i]...)
		if got, _ := Reconcile("100199", turned, since, []string{"10019910", "10019920"}); !reflect.DeepEqual(got, want) {
			t.Errorf("turned by %d: %+v, want %+v", i, got, want)
		}
	}
}

func seenOn(f Fact, day string) Fact { f.Seen = day; return f }

// Cases a review found wrong: each was reproduced before it was fixed.
func TestReconcileWeighsEachCopyOfANoticeAndEachLevel(t *testing.T) {
	cases := []struct {
		name      string
		code      string
		facts     []Fact
		items     []string
		status    string
		facts_    []string
		pending   []string
		conflicts int
	}{
		{name: "a notice with one code inside a rule row and one outside it is folded only for the first",
			code: "440399", items: []string{"44039918", "44039919", "44039990"},
			facts:  []Fact{rule("red-sanders-rule", "44039918", "restricted", "2026-12-31"), note("44039918", "prohibited", "2026-11-09", "47"), note("44039919", "prohibited", "2026-11-09", "47")},
			status: "varies", facts_: []string{"red-sanders-rule", "47"}, pending: []string{}},
		{name: "and the item outside the row keeps the notice as its own fact",
			code:   "44039919",
			facts:  []Fact{note("44039919", "prohibited", "2026-11-09", "47")},
			status: "prohibited", facts_: []string{"47"}, pending: []string{}},
		{name: "an unread notice linked inside and outside a row is still pending for the product",
			code: "440399", items: []string{"44039918", "44039919"},
			facts:  []Fact{rule("red-sanders-rule", "44039918", "restricted", "2026-12-31"), unread("44039918", "2026-11-09", "47"), unread("44039919", "2026-11-09", "47")},
			status: "varies", facts_: []string{"red-sanders-rule"}, pending: []string{"47"}},
		{name: "a notice linked to a chapter and a heading counts at the heading",
			code:   "100630",
			facts:  []Fact{note("10", "prohibited", "2026-11-01", "9"), note("1006", "prohibited", "2026-11-01", "9"), note("1006", "free", "2026-01-01", "1")},
			status: "prohibited", facts_: []string{"9", "1"}, pending: []string{}},
		{name: "a newer notice for the heading above a rule row: the notice first, and filed",
			code:   "070310",
			facts:  []Fact{rule("onion-rule", "070310", "free", "2026-12-31"), note("0703", "prohibited", "2027-01-05", "70")},
			status: "prohibited", facts_: []string{"70", "onion-rule"}, pending: []string{}, conflicts: 1},
		{name: "the same for an item under the row",
			code:   "17019910",
			facts:  []Fact{rule("sugar-rule", "170199", "restricted", "2026-12-31"), note("1701", "prohibited", "2027-01-05", "70")},
			status: "prohibited", facts_: []string{"70", "sugar-rule"}, pending: []string{}, conflicts: 1},
		{name: "an older notice for the heading above a rule row stays behind it",
			code:   "070310",
			facts:  []Fact{rule("onion-rule", "070310", "free", "2026-12-31"), note("0703", "prohibited", "2026-03-05", "70")},
			status: "free", facts_: []string{"onion-rule", "70"}, pending: []string{}},
		{name: "an unread notice dated before the check but first held after it is pending, and filed",
			code:   "170199",
			facts:  []Fact{rule("sugar-rule", "1701", "restricted", "2026-12-31"), seenOn(unread("1701", "2026-12-30", "70"), "2027-01-02")},
			status: "restricted", facts_: []string{"sugar-rule"}, pending: []string{"70"}, conflicts: 1},
		{name: "one held on the day of the check is folded",
			code:   "170199",
			facts:  []Fact{rule("sugar-rule", "1701", "restricted", "2026-12-31"), seenOn(unread("1701", "2026-12-30", "70"), "2026-12-31")},
			status: "restricted", facts_: []string{"sugar-rule"}, pending: []string{}},
		{name: "an old notice first held after the check (a store filled from nothing) is folded",
			code:   "170199",
			facts:  []Fact{rule("sugar-rule", "1701", "restricted", "2026-12-31"), seenOn(unread("1701", "2026-02-01", "70"), "2027-03-01")},
			status: "restricted", facts_: []string{"sugar-rule"}, pending: []string{}},
	}
	for _, c := range cases {
		got, conflicts := Reconcile(c.code, c.facts, since, c.items)
		if got.Status != c.status || !reflect.DeepEqual(numbers(got.Facts), c.facts_) || !reflect.DeepEqual(numbers(got.Pending), c.pending) || len(conflicts) != c.conflicts {
			t.Errorf("%s: status %q facts %v pending %v conflicts %v; want %q %v %v %d", c.name, got.Status, numbers(got.Facts), numbers(got.Pending), conflicts, c.status, c.facts_, c.pending, c.conflicts)
		}
	}
}

func TestReconcileDoesNotDependOnTheOrderOfNestedCopies(t *testing.T) {
	sets := []struct {
		code  string
		items []string
		facts []Fact
	}{
		{"100630", nil, []Fact{note("10", "prohibited", "2026-11-01", "9"), note("1006", "prohibited", "2026-11-01", "9"), note("1006", "free", "2026-01-01", "1")}},
		{"10063011", nil, []Fact{note("1006", "prohibited", "2026-11-01", "9"), note("10063011", "prohibited", "2026-11-01", "9"), note("100630", "free", "2026-01-01", "1")}},
		{"100199", []string{"10019910", "10019920"}, []Fact{note("1001", "restricted", "2026-11-01", "9"), note("10019910", "restricted", "2026-11-01", "9"), rule("wheat-rule", "1001", "mixed", "2026-06-30"), rule("wheat-rule", "10", "mixed", "2026-06-30")}},
	}
	for _, s := range sets {
		want, wantConflicts := Reconcile(s.code, s.facts, since, s.items)
		var turn func(k int, list []Fact)
		turn = func(k int, list []Fact) { // every order of the facts
			if k == len(list) {
				if got, conflicts := Reconcile(s.code, list, since, s.items); !reflect.DeepEqual(got, want) || !reflect.DeepEqual(conflicts, wantConflicts) {
					t.Errorf("%s in another order: %+v %v, want %+v %v", s.code, got, conflicts, want, wantConflicts)
				}
				return
			}
			for i := k; i < len(list); i++ {
				list[k], list[i] = list[i], list[k]
				turn(k+1, list)
				list[k], list[i] = list[i], list[k]
			}
		}
		turn(0, append([]Fact{}, s.facts...))
	}
}
