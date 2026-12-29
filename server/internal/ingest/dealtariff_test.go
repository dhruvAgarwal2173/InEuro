package ingest

import "testing"

// Rows as `pdftotext -layout` prints the EU schedule, including cells spread over the lines around their row.
const scheduleSample = `                                         TARIFF SCHEDULE OF THE EUROPEAN UNION
CN code 2022                                     Description                            Base rate      Staging category
0201           Meat of bovine animals, fresh or chilled
                                                                12.8 +
0201 10 00     - Carcases and half-carcases                                        X
                                                                176.8 EUR/100 kg
                                                                        12.8 + 171.3 EUR/   TRQ-EU Sheep
0204 10 00     - Carcases and half-carcases of lamb, fresh or chilled
                                                                        100 kg              Meat
                                                                                      0.07 EUR/kg/dry lactic
0404 10 48     ----- Not exceeding 1.5 %                                                                       B7
                                                                                      matter
0404 10 52     ----- Exceeding 1.5 % but not exceeding 27 %                           135.7 EUR/100 kg         B7
0707 00 05     - Cucumbers                                                     Entry Price System   TR EP
                                                                                                                         TRQ-EU
0711 40 00     - Cucumbers and gherkins                                                         12                       Cucumbers &
                                                                                                                         Gherkins 1
                                                                                                9.6 +
0711 51 00     -- Mushrooms of the genus Agaricus                                                                        TR GSP
                                                                                                191 EUR/100 kg/net eda
                                                                                                     9 + EA MAX 18.7
1704 90 81      ----- Compressed tablets                                                                               TR EA
                                                                                                     +ADSZ
                                                                                                     9 + EA MAX 18.7
ex-1704 90 99   ----- Other (below 70 % sugar content)                                                                 TR EA-HSC
                                                                                                     +ADSZ
                                                                                                     9 + EA MAX 18.7   TRQ-EU PAPS-
ex-1704 90 99   ----- Other (equal to or above 70 % sugar content)
                                                                                                     +ADSZ             HSC
CN code 2022                                      Description                                            Base rate      Staging category
               -- Whales, dolphins and porpoises (mammals of the order Cetacea); manatees and
0106 12 00     dugongs (mammals of the order Sirenia); seals, sea lions and walruses (mammals 0                   A
               of the suborder Pinnipedia)
6109           T-shirts, singlets and other vests, knitted or crocheted
6109 10 00     - Of cotton                                                                            12                 A
0306 17 99     ---- Other                                                                             12                 GSP-B5
`

func TestParseTariffSchedule(t *testing.T) {
	lines, unread := ParseTariffSchedule(scheduleSample)
	if len(unread) != 0 {
		t.Fatalf("unread: %q", unread)
	}
	want := map[string][4]string{ // base rate, category, outcome, description
		"02011000": {"12.8 + 176.8 EUR/100 kg", "X", "excluded", "Carcases and half-carcases"},
		"02041000": {"12.8 + 171.3 EUR/ 100 kg", "TRQ-EU Sheep Meat", "quota", "Carcases and half-carcases of lamb, fresh or chilled"},
		"04041048": {"0.07 EUR/kg/dry lactic matter", "B7", "staged", "Not exceeding 1.5 %"},
		"04041052": {"135.7 EUR/100 kg", "B7", "staged", "Exceeding 1.5 % but not exceeding 27 %"},
		"07070005": {"Entry Price System", "TR EP", "partial", "Cucumbers"},
		"07114000": {"12", "TRQ-EU Cucumbers & Gherkins 1", "quota", "Cucumbers and gherkins"},
		"07115100": {"9.6 + 191 EUR/100 kg/net eda", "TR GSP", "partial", "Mushrooms of the genus Agaricus"},
		"17049081": {"9 + EA MAX 18.7 +ADSZ", "TR EA", "partial", "Compressed tablets"},
		"17049099": {"9 + EA MAX 18.7 +ADSZ", "TR EA-HSC / TRQ-EU PAPS- HSC", "quota", "Other (below 70 % sugar content); Other (equal to or above 70 % sugar content)"},
		"01061200": {"0", "A", "free_now", "dugongs (mammals of the order Sirenia); seals, sea lions and walruses (mammals"},
		"61091000": {"12", "A", "free_now", "Of cotton"},
		"03061799": {"12", "GSP-B5", "staged", "Other"},
	}
	if len(lines) != len(want) {
		t.Errorf("read %d lines, want %d", len(lines), len(want))
	}
	for _, l := range lines {
		w, ok := want[l.Code]
		if !ok {
			t.Errorf("unexpected line %+v", l)
			continue
		}
		if got := [4]string{l.BaseRate, l.Category, l.Outcome, l.Description}; got != w {
			t.Errorf("%s:\n got %q\nwant %q", l.Code, got, w)
		}
	}
	for _, l := range lines {
		switch l.Code {
		case "61091000":
			if l.BasePct == nil || *l.BasePct != 12 || l.FreeYear != 1 {
				t.Errorf("T-shirts: %+v", l)
			}
		case "03061799":
			if l.FreeYear != 6 {
				t.Errorf("shrimp free year: %d", l.FreeYear)
			}
		case "02011000":
			if l.BasePct != nil {
				t.Errorf("a compound rate is not a plain percentage: %+v", l)
			}
		}
	}
}
