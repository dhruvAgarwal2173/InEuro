package ingest

import (
	"slices"
	"sort"
	"strings"
	"time"

	"sarvam-hackathon26/server/internal/catalog"
)

// Reconciling what is known about the export of a product.
//
// Facts about one product arrive from different places: a rule row we wrote ourselves
// (data/seed/licences.yaml, need: policy) and the notices DGFT publishes, some read by hand
// (data/seed/notices.yaml) and some not yet. Shown side by side they can disagree, repeat each
// other, or leave one part of the page saying "nothing needed" under a warning. So they are
// reconciled here, once, when they are loaded, and the result is saved (catalog.export_position):
// one position for each tariff code, which every part of the plan then reads.
//
// The rules, in order:
//  1. A notice a later one replaced is not a fact about today (replaced_by in notices.yaml).
//  2. A rule row is our summary of the notices about its goods, up to the day it was checked.
//     A notice about goods inside the row's, and no newer than that day, is folded into the row:
//     it is the row's source, not a second fact. One exception: a notice that has been read,
//     is about a narrower group of goods than the row, and gives a different status, is the
//     more exact fact and is kept (the row is about "wheat", the notice about one kind of it).
//     A notice NEWER than the row means the row may be out of date: both are kept, the notice
//     first, and the disagreement is filed for review. That holds whether the notice was stated
//     for the row's goods, for some of them, or for a wider group that contains them. An unread
//     notice that reached us after the row was checked counts as newer too (see newer).
//     A notice linked through several codes is weighed code by code: only the part of it that
//     a row covers is folded.
//  3. A notice nobody has read says nothing certain. If it is recent it is kept as `pending`,
//     so the page can say that something changed and has not been read; it never sets the status.
//  4. A fact stated for a wider group of goods (a chapter or heading) applies to the whole
//     product. A fact stated for a narrower one (an eight-digit item under a six-digit product)
//     applies to some kinds of it, unless the items it names are every item the product has:
//     then it is about the whole product after all.
//  5. The status of the product is that of the most specific fact about the whole of it, the
//     newest when two are equally specific. If a narrower fact says something else, the status
//     is "varies": the answer depends on the exact kind.
//  6. Two facts about the same goods, of the same day, that give different statuses cannot be
//     put in order. The stricter one is used and the disagreement is filed for review.

// Fact and Position are stored and served as catalog.ExportFact and catalog.ExportPosition.
type (
	Fact     = catalog.ExportFact
	Position = catalog.ExportPosition
)

// Conflict is a disagreement between facts that a person should look at.
type Conflict struct {
	Code   string
	Why    string // stale_rule | same_day
	Detail string
	ItemID int64 // the notice involved, when there is one
}

var strictness = map[string]int{"prohibited": 4, "restricted": 3, "free_with_conditions": 2, "mixed": 2, "free": 1, "other": 0, "": 0}

// permission reports whether a status says anything about being allowed to export.
func permission(status string) bool { return status != "" && status != "other" }

// Reconcile works out the position of one tariff code (six or eight digits) from every fact
// whose goods overlap it. `since` (YYYY-MM-DD) is the day before which an unread notice is too
// old to mention ("" keeps them all: the plan leaves the old ones out when it is asked). `items` are the eight-digit lines of the schedule under a six-digit code (none
// for an eight-digit code). Pure: the same facts always give the same position.
func Reconcile(code string, facts []Fact, since string, items []string) (Position, []Conflict) {
	pos := Position{Code: code, Facts: []Fact{}, Pending: []Fact{}}
	var conflicts []Conflict

	overlaps := func(prefix string) bool { return strings.HasPrefix(code, prefix) || strings.HasPrefix(prefix, code) }
	var rows []Fact // every rule row code that overlaps the product, as stated
	for _, f := range facts {
		if f.Kind == "rule" && overlaps(f.Prefix) {
			rows = append(rows, f)
		}
	}

	// rule 2. A notice can be linked through several codes, and each of those copies is weighed on
	// its own: the copy stated for goods inside a rule row is folded into that row, the copy stated
	// for goods outside it stays. Being newer than a row, or more exact than one, is true of the
	// notice as a whole.
	stale := map[string]Fact{}  // notices newer than a rule row about overlapping goods -> that row
	level := map[string]int{}   // such a notice is weighed at the level of the row it is newer than
	exact := map[string]bool{}  // read notices about a narrower group than a row, with another status
	inside := map[string]bool{} // copies of a notice that a rule row already accounts for
	for _, f := range facts {
		if f.Kind != "notice" || !overlaps(f.Prefix) {
			continue
		}
		id := identity(f)
		for _, r := range rows {
			in := strings.HasPrefix(f.Prefix, r.Prefix)
			if !in && !strings.HasPrefix(r.Prefix, f.Prefix) {
				continue
			}
			switch {
			case newer(f, r):
				if had, ok := stale[id]; !ok || r.LicenceID+r.Prefix < had.LicenceID+had.Prefix {
					stale[id] = r
				}
				level[id] = max(level[id], min(len(r.Prefix), len(code)))
			case !in:
				// stated for a wider group than the row and older than it: a fact of its own, which the
				// row, more specific, outranks
			case f.Says != "" && len(f.Prefix) > len(r.Prefix) && permission(f.Status) && f.Status != r.Status:
				exact[id] = true
			default:
				inside[id+"|"+f.Prefix] = true
			}
		}
	}

	// only the facts about these goods, each marked with how much of the product it covers
	var mine []Fact
	named := map[string][]string{} // a fact -> the narrower codes it is stated for
	for _, f := range facts {
		if !overlaps(f.Prefix) {
			continue
		}
		id := identity(f)
		if _, isStale := stale[id]; f.Kind == "notice" && inside[id+"|"+f.Prefix] && !exact[id] && !isStale {
			continue
		}
		f.Scope = "all"
		if !strings.HasPrefix(code, f.Prefix) {
			f.Scope = "some"
			if !slices.Contains(named[id], f.Prefix) {
				named[id] = append(named[id], f.Prefix)
			}
		}
		mine = append(mine, f)
	}
	// rule 4: a fact whose narrower codes cover every item of the product is about the whole of it
	whole := map[string]bool{}
	for id, prefixes := range named {
		all := len(items) > 0
		for _, item := range items {
			all = all && slices.ContainsFunc(prefixes, func(p string) bool { return strings.HasPrefix(item, p) })
		}
		whole[id] = all
	}
	// The same fact reached through several of its codes is one fact. The copy that stands for it:
	// about the whole product before about some kinds, then the most specific. Whatever the order
	// the copies came in.
	best := map[string]Fact{}
	var ids []string
	for _, f := range mine {
		id := identity(f)
		if f.Scope == "some" && whole[id] {
			f.Scope, f.Prefix = "all", code
		}
		had, ok := best[id]
		switch {
		case !ok:
			ids = append(ids, id)
			best[id] = f
		case f.Scope != had.Scope:
			if f.Scope == "all" {
				best[id] = f
			}
		case f.Scope == "all" && len(f.Prefix) != len(had.Prefix):
			if len(f.Prefix) > len(had.Prefix) {
				best[id] = f
			}
		case f.Prefix < had.Prefix:
			best[id] = f
		}
	}
	sort.Strings(ids)
	for _, id := range ids {
		f := best[id]
		if f.Scope == "some" { // a fact about some kinds of the product says which
			f.Codes = append([]string{}, named[id]...)
			sort.Strings(f.Codes)
		}
		if f.Kind == "notice" {
			if r, ok := stale[id]; ok && (f.Says != "" || f.Date >= since) { // rule 2
				conflicts = append(conflicts, Conflict{Code: code, Why: "stale_rule", ItemID: f.ItemID,
					Detail: "notice " + f.Number + " of " + f.Date + " is newer than rule row " + r.LicenceID + ", checked " + r.Date})
			}
			if f.Says == "" { // rule 3
				if f.Date >= since {
					pos.Pending = append(pos.Pending, f)
				}
				continue
			}
		}
		pos.Facts = append(pos.Facts, f)
	}

	// How specific a fact about the whole product is: the length of the code it is stated for. A
	// notice newer than a rule row is weighed at that row's level, so that the row, older, cannot
	// outrank it only because the notice was stated for the whole heading.
	rank := func(f Fact) int { return max(len(f.Prefix), level[identity(f)]) }

	// the fact that decides first: about the whole product before about some kinds, then the most
	// specific, then the newest, then the stricter (rule 6), then by number so the order never wobbles
	less := func(a, b Fact) bool {
		if a.Scope != b.Scope {
			return a.Scope == "all"
		}
		if a.Scope == "all" && rank(a) != rank(b) {
			return rank(a) > rank(b)
		}
		if a.Date != b.Date {
			return a.Date > b.Date
		}
		if strictness[a.Status] != strictness[b.Status] {
			return strictness[a.Status] > strictness[b.Status]
		}
		if a.Number != b.Number {
			return a.Number > b.Number
		}
		return a.LicenceID+a.Prefix < b.LicenceID+b.Prefix
	}
	sort.SliceStable(pos.Facts, func(i, j int) bool { return less(pos.Facts[i], pos.Facts[j]) })
	sort.SliceStable(pos.Pending, func(i, j int) bool {
		a, b := pos.Pending[i], pos.Pending[j]
		if a.Date != b.Date {
			return a.Date > b.Date
		}
		return a.Number > b.Number
	})

	// rule 5: the status of the whole product, then whether some kinds differ
	for i, f := range pos.Facts {
		if f.Scope != "all" || !permission(f.Status) {
			continue
		}
		pos.Status = f.Status
		for _, g := range pos.Facts[i+1:] { // rule 6
			if g.Scope == "all" && rank(g) == rank(f) && g.Date == f.Date && permission(g.Status) && g.Status != f.Status {
				conflicts = append(conflicts, Conflict{Code: code, Why: "same_day", ItemID: g.ItemID,
					Detail: describe(f) + " says " + f.Status + ", " + describe(g) + " says " + g.Status + ", both dated " + f.Date})
			}
		}
		break
	}
	if pos.Status == "mixed" {
		pos.Status = "varies" // the fact itself says the answer differs by kind
	}
	for _, f := range pos.Facts {
		if f.Scope == "some" && permission(f.Status) && f.Status != pos.Status {
			pos.Status = "varies"
			break
		}
	}
	return pos, conflicts
}

// newer reports whether a notice is later than the day a rule row was checked, so that the row
// cannot have taken it into account. An unread notice counts by the day we first held it as well:
// one published on the day of the check, or uploaded late with an earlier date, was not there to
// be read. Only for a notice dated within thirty days of the check, so that a store filled from
// nothing after the check does not make every old notice look new.
func newer(notice, row Fact) bool {
	if notice.Date > row.Date {
		return true
	}
	if notice.Says != "" || notice.Seen <= row.Date {
		return false
	}
	checked, err := time.Parse("2006-01-02", row.Date)
	return err == nil && notice.Date >= checked.AddDate(0, 0, -30).Format("2006-01-02")
}

// identity names a fact whatever code it was reached through.
func identity(f Fact) string {
	if f.Kind == "rule" {
		return "rule|" + f.LicenceID
	}
	return "notice|" + f.Number + "|" + f.Date
}

func describe(f Fact) string {
	if f.Kind == "rule" {
		return "rule row " + f.LicenceID
	}
	return "notice " + f.Number
}
