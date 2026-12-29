package ingest

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestParseRoDTEPSchedule(t *testing.T) {
	b, err := os.ReadFile("../../../data/fixtures/dgft/appendix-4r-sample.txt")
	if err != nil {
		t.Fatal(err)
	}
	rates := ParseRoDTEPSchedule(string(b))
	byEntry := map[int]Rate{}
	for _, r := range rates {
		byEntry[r.Entry] = r
	}
	// Single-line row.
	if r := byEntry[1]; r.HSCode != "03011100" || r.Description != "Freshwater" || r.UQC != "Kg" || r.RateText != "0.5%" || r.Cap != nil {
		t.Errorf("entry 1: %+v", r)
	}
	// Description over three lines, unit on the second line, rate on the first.
	r3 := byEntry[3]
	want := "Trout (Salmo trutta, Oncorhynchus mykiss, Oncorhynchus clarki, Oncorhynchus aguabonita, Oncorhynchus gilae, Oncorhynchus apache and Oncorhynchus chrysogaster)"
	if r3.Description != want || r3.UQC != "Kg" || r3.RatePct == nil || *r3.RatePct != 0.5 {
		t.Errorf("entry 3: %+v", r3)
	}
	// Row with a cap.
	if r := byEntry[14]; r.HSCode != "03022200" || r.RateText != "3%" || r.Cap == nil || *r.Cap != 24 {
		t.Errorf("entry 14: %+v", r)
	}
	// Page headers, footers and the closing note must not leak into any description.
	for _, r := range rates {
		for _, bad := range []string{"Appendix 4R", "Tariff Item", "Page ", "Note #"} {
			if contains(r.Description, bad) {
				t.Errorf("entry %d description contains %q: %q", r.Entry, bad, r.Description)
			}
		}
	}
}

func TestParseRoDTEPFixedAmount(t *testing.T) {
	rates := ParseRoDTEPSchedule(" 4703      44011110     In logs                                    mt      Rs. 400\n 4769  44039912  Other     m3   Rs.280\n")
	if len(rates) != 2 || rates[0].RateText != "Rs 400" || rates[0].UQC != "mt" || rates[0].RatePct != nil || rates[0].Description != "In logs" {
		t.Fatalf("%+v", rates)
	}
	if rates[1].RateText != "Rs 280" || rates[1].UQC != "m3" {
		t.Fatalf("%+v", rates[1])
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

func TestTidyTariffText(t *testing.T) {
	for in, want := range map[string]string{
		"Coconuts :\n-- Desiccated":             "Coconuts: Desiccated",
		"Fresh                              ":   "Fresh",
		"Of shell or nut:":                      "Of shell or nut",
		"Apricots,  cherries,  peaches, fresh.": "Apricots, cherries, peaches, fresh",
	} {
		if got := TidyTariffText(in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

func TestGroupAndSearchText(t *testing.T) {
	n := HSNames{"4402": "Wood charcoal (including shell or nut charcoal)", "440220": "Of shell or nut", "0801": "Coconuts, Brazil nuts and cashew nuts", "080119": "Other"}
	if g := n.Group("44022010"); g != "Wood charcoal (including shell or nut charcoal) > Of shell or nut" {
		t.Error(g)
	}
	if g := n.Group("08011910"); g != "Coconuts, Brazil nuts and cashew nuts" { // "Other" adds nothing
		t.Error(g)
	}
	if s := SearchText("Coconut fibres", "Coir pith", "Coir pith, processed as briquettes or grow bags"); s != "Coconut fibres: Coir pith (Coir pith, processed as briquettes or grow bags)" {
		t.Error(s)
	}
	if s := SearchText("Rice", "Basmati rice", "Basmati rice"); s != "Rice: Basmati rice" {
		t.Error(s)
	}
}

func TestNamesOnOfficialFormsAreNotSentForTranslation(t *testing.T) {
	in := `Click Add New Account, select "RoSCTL" as the scheme name and click Submit. See www.icegate.gov.in for help.`
	hidden, kept := hide(in)
	for _, word := range []string{"Add New Account", `"RoSCTL"`, "Submit", "www.icegate.gov.in"} {
		if strings.Contains(hidden, word) {
			t.Errorf("%q was left in the text sent for translation: %s", word, hidden)
		}
	}
	back, ok := show(hidden, kept)
	if !ok || back != in {
		t.Errorf("round trip changed the text:\n got %s\nwant %s", back, in)
	}
	if _, ok := show("a translation that lost its tokens", kept); ok {
		t.Error("a translation missing a protected word must be refused")
	}
}

func TestOnlyProseIsTranslated(t *testing.T) {
	for path, want := range map[string]bool{
		"schemes/guide/steps/text": true, "schemes/guide/steps/title": true, "schemes/sources/title": false,
		"schemes/guide/steps/where": false, "schemes/guide/steps/fields/label": false, "schemes/guide/steps/fields/help": true,
		"schemes/name": false, "journeys/steps/link/label": true, "schemes/portal_url": false,
	} {
		if got := isProse(strings.Split(path, "/")); got != want {
			t.Errorf("isProse(%s) = %v, want %v", path, got, want)
		}
	}
}

// Rows copied from the two official notices (Notifications 10/2025-26 and 15/2026-27).
const amendmentText = `                                                                         Annexure-A
                                            For DTA units with effect from 01.05.2025
Tariff       Description                                     UQ RoDTEP            Cap
Item                                                         C       Rate as %age in
10063010 Omitted
10063011 Rice, GI recognised                                 kg      0.9%/
10063012 Basmati rice                                        kg      0.9%
29031940 Ethylene dichloride and carbon tetrachloride        kg      0.7%
             mixture
29032900 Omitted
      1    03061910 Krill                                   kg      3.00%     42.00
                                                                         Annexure-B
                                  For AA/EOU/SEZ units with effect from 01.06.2025
10063011 Rice, GI recognised                                 kg      0.5%
    1    03061910 Krill                                       kg     1.80%     25.20
                                                                          Annexure-C
 Sr.      Tariff     Description of Goods    UQC      Rate as % of       Cap (Rs. per
     1 03061900            Omitted
  10 21069050              Omitted
`

func TestCodeChangeNoticeIsReadForOrdinaryExportersOnly(t *testing.T) {
	lines, omitted := ParseRoDTEPAmendment(amendmentText)
	if got := strings.Join(omitted, " "); got != "10063010 29032900 03061900 21069050" {
		t.Errorf("removed codes: %s", got)
	}
	if len(lines) != 4 {
		t.Fatalf("%d lines read, want 4: %+v", len(lines), lines)
	}
	want := map[string]string{"10063011": "0.9%", "10063012": "0.9%", "29031940": "0.7%", "03061910": "3.00%"} // not the special-zone rates of Annexure-B
	for _, l := range lines {
		if l.RateText != want[l.HSCode] || l.UQC != "kg" {
			t.Errorf("%s: rate %q unit %q", l.HSCode, l.RateText, l.UQC)
		}
	}
	if lines[2].Description != "Ethylene dichloride and carbon tetrachloride mixture" {
		t.Errorf("description across two lines: %q", lines[2].Description)
	}
	if lines[3].Cap == nil || *lines[3].Cap != 42 {
		t.Errorf("cap of krill: %v", lines[3].Cap)
	}
}

func TestApplyingANoticeRemovesOldCodesAndAddsNewOnes(t *testing.T) {
	pct := 0.9
	old := []Rate{{Entry: 1, HSCode: "10063010", RateText: "0.9%", RatePct: &pct}, {Entry: 2, HSCode: "10063020", RateText: "0.9%"}, {Entry: 3, HSCode: "10063012", RateText: "0.5%"}}
	lines, omitted := ParseRoDTEPAmendment(amendmentText)
	got := ApplyAmendment(old, lines, omitted)
	var codes []string
	for _, r := range got {
		codes = append(codes, fmt.Sprintf("%d:%s:%s", r.Entry, r.HSCode, r.RateText))
	}
	// 10063010 is gone, 10063012 keeps its place with the new rate, new codes follow in the notice's order
	if s := strings.Join(codes, " "); s != "2:10063020:0.9% 3:10063012:0.9% 4:10063011:0.9% 5:29031940:0.7% 6:03061910:3.00%" {
		t.Errorf("%s", s)
	}
}
