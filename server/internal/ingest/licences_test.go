package ingest

import (
	"reflect"
	"strings"
	"testing"

	"sarvam-hackathon26/server/internal/catalog"
)

// Titles as DGFT printed them (catalog.source_item, Dec 2026).
func TestTitleCodes(t *testing.T) {
	for title, want := range map[string][]string{
		"Amendment in Export Policy Condition under HSN 1006 of Schedule-II (Export Policy), ITC(HS) 2022":                                                               {"1006"},
		"Amendment in export policy of Wheat flour and related items falling under HS Code 1101- regarding.":                                                             {"1101"},
		"Amendment in Export Policy and Policy Condition of Wood Pellets (HS 44013100) and Wood Briquettes (HS 44013200) under Chapter 44 of ITC (HS) 2022, Schedule-II": {"44013100", "44013200"},
		"Amendment in Export Policy of Agarwood under Chapter 12, Schedule-2 ITC (HS) Export Policy, 2022":                                                               {"12"},
		"Amendment in Export Policy of Non-Basmati Rice under Chapter 10 of Schedule- II (Export Policy) of ITC (HS) 2022 -regarding.":                                   {"10"},
		"Amendment in export policy of items under HS Codes 1101 and 1102, 110311 – regarding.":                                                                          {"1101", "1102", "110311"},
		"Amendment in Export Policy of items under Chapter 7 - regarding":                                                                                                {"07"},
		// named in words only: left to the watch words of a policy row
		"Amendment in the Export Policy of Wheat - reg.":                                    nil,
		"Harmonisation of Schedule-II (Export Policy), ITS (HS) 2022 with Finance Act 2026": nil,
		"Amendment in Export Policy of Prepared Culture Media — regarding":                  nil,
		// import policy is not ours, whatever codes it names
		"Amendment in import policy of raw sugar classified under Exim Code 170114 of Chapter 17 of Schedule–1 (Import Policy)": nil,
		"Amendment in Import Policy Condition of Cut Flowers under HS Code 0603 of Chapter 06 of ITC (HS), 2022":                nil,
		// a five or seven-digit number is not a tariff code
		"Amendment in Export Policy under HS Code 12345 - regarding": nil,
	} {
		if got := TitleCodes(title); !reflect.DeepEqual(got, want) && !(len(got) == 0 && len(want) == 0) {
			t.Errorf("%q\n got  %v\n want %v", title, got, want)
		}
	}
}

func TestTitleWatches(t *testing.T) {
	wheat := []string{"wheat"}
	for title, want := range map[string]bool{
		"Amendment in the Export Policy of Wheat - reg.":              true,
		"Amendment in export policy of Wheat flour and related items": true,
		"Amendment in export policy of sugar":                         false,
		"Amendment in Export Policy of Buckwheat - regarding":         false, // part of a longer word
		"Amendment in import policy of Wheat":                         false, // import policy
		"Extension of the scheme for wheat growers":                   false, // not a policy notice
	} {
		if got := TitleWatches(title, wheat); got != want {
			t.Errorf("%q: got %v, want %v", title, got, want)
		}
	}
	if !TitleWatches("Amendment in Export Policy of Red Sanders (Pterocarpus Santalinus) - regarding", []string{"red sanders"}) {
		t.Error("a watch word of two words should match")
	}
}

func TestLicencesFileIsValid(t *testing.T) {
	var f struct {
		Licences []catalog.Licence `yaml:"licences"`
	}
	if err := readYAML("../../../data/seed/licences.yaml", &f); err != nil {
		t.Fatal(err)
	}
	if len(f.Licences) == 0 {
		t.Fatal("no licences in the file")
	}
	if err := checkLicences(f.Licences); err != nil {
		t.Fatal(err)
	}
	// Voice rules of the catalogue: never "free" as a price, and no bare http links.
	for _, l := range f.Licences {
		if strings.Contains(strings.ToLower(" "+l.Text+" "), " free ") {
			t.Errorf("%s: the text says \"free\"", l.ID)
		}
	}
}

func TestCheckLicencesRefusesBadRows(t *testing.T) {
	good := catalog.Licence{ID: "fssai", Need: "law", Name: "FSSAI licence", Body: "FSSAI", Text: "A food licence.", Products: []string{"09"},
		Link: catalog.Outside{Label: "FSSAI", URL: "https://foscos.fssai.gov.in"}, Source: catalog.SourceLink{Title: "FAQ", URL: "https://www.fssai.gov.in/faq"}, Checked: "31 Dec 2026"}
	if err := checkLicences([]catalog.Licence{good}); err != nil {
		t.Fatalf("a good row was refused: %v", err)
	}
	bad := func(name string, change func(*catalog.Licence)) {
		l := good
		l.Products = append([]string{}, good.Products...)
		change(&l)
		if err := checkLicences([]catalog.Licence{l}); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	bad("id with capitals", func(l *catalog.Licence) { l.ID = "FSSAI" })
	bad("unknown need", func(l *catalog.Licence) { l.Need = "must" })
	bad("no products", func(l *catalog.Licence) { l.Products = nil })
	bad("five-digit product", func(l *catalog.Licence) { l.Products = []string{"09041"} })
	bad("http link", func(l *catalog.Licence) { l.Link.URL = "http://fssai.gov.in" })
	bad("no source", func(l *catalog.Licence) { l.Source = catalog.SourceLink{} })
	bad("no checked day", func(l *catalog.Licence) { l.Checked = "" })
	bad("no body", func(l *catalog.Licence) { l.Body = "" })
	bad("watch on a licence", func(l *catalog.Licence) { l.Watch = []string{"spices"} })
	bad("unknown relay", func(l *catalog.Licence) {
		l.Relay = "nowhere"
		l.Check = &catalog.Outside{Label: "x", URL: "https://x.gov.in"}
	})
	bad("policy row with a body", func(l *catalog.Licence) { l.Need = "policy" })
	bad("short watch word", func(l *catalog.Licence) { l.Need = "policy"; l.Body = ""; l.Watch = []string{"ri"} })
	if err := checkLicences([]catalog.Licence{good, good}); err == nil {
		t.Error("the same id twice: accepted")
	}
}
