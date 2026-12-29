package catalog

import "testing"

func pct(v float64) *float64 { return &v }

func TestDutyOfNamesTheBestThingThatHappensToAnyLine(t *testing.T) {
	line := func(outcome, rate string, p *float64, year int) DealLine {
		return DealLine{Outcome: outcome, BaseRate: rate, BasePct: p, FreeYear: year}
	}
	for _, c := range []struct {
		name  string
		lines []DealLine
		want  Duty
	}{
		{"no line", nil, Duty{Outcome: "no_line"}},
		{"one line to zero on day one", []DealLine{line("free_now", "12", pct(12), 1)},
			Duty{Outcome: "free_now", ListedMin: pct(12), ListedMax: pct(12), ListedText: "12", FreeYear: 1, Lines: 1, DayOne: 1}},
		{"a range of duties", []DealLine{line("free_now", "8", pct(8), 1), line("free_now", "5", pct(5), 1), line("free_now", "0", pct(0), 1)},
			Duty{Outcome: "free_now", ListedMin: pct(5), ListedMax: pct(8), FreeYear: 1, Lines: 3, DayOne: 2}},
		{"steps, with some lines on day one", []DealLine{line("free_now", "12", pct(12), 1), line("staged", "12", pct(12), 4), line("staged", "12", pct(12), 6)},
			Duty{Outcome: "staged", ListedMin: pct(12), ListedMax: pct(12), ListedText: "12", FreeYear: 6, Lines: 3, DayOne: 1}},
		{"steps beside a line that is left out", []DealLine{line("staged", "7.7", pct(7.7), 6), line("excluded", "9", pct(9), 0)},
			Duty{Outcome: "staged", ListedMin: pct(7.7), ListedMax: pct(7.7), ListedText: "7.7", FreeYear: 6, Lines: 2, SomeOther: true}},
		{"a duty that is not a percentage", []DealLine{line("staged", "32 EUR/hl", nil, 6), line("staged", "32 EUR/hl", nil, 6)},
			Duty{Outcome: "staged", ListedText: "32 EUR/hl", FreeYear: 6, Lines: 2}},
		{"a free_now line with no percentage counts as day one", []DealLine{line("free_now", "1.9 EUR/kg", nil, 1)},
			Duty{Outcome: "free_now", ListedText: "1.9 EUR/kg", FreeYear: 1, Lines: 1, DayOne: 1}},
		{"partial before quota and excluded", []DealLine{line("excluded", "10", pct(10), 0), line("quota", "20", pct(20), 0), line("partial", "30", pct(30), 0)},
			Duty{Outcome: "partial", ListedMin: pct(30), ListedMax: pct(30), ListedText: "30", Lines: 3}},
		{"quota", []DealLine{line("quota", "50", pct(50), 0), line("free_now", "0", pct(0), 1)},
			Duty{Outcome: "quota", ListedMin: pct(50), ListedMax: pct(50), ListedText: "50", Lines: 2}},
		{"excluded", []DealLine{line("excluded", "175 EUR/1,000 kg", nil, 0)},
			Duty{Outcome: "excluded", ListedText: "175 EUR/1,000 kg", Lines: 1}},
		{"already at zero", []DealLine{line("free_now", "0", pct(0), 1)}, Duty{Outcome: "already_zero", Lines: 1}},
	} {
		got := DutyOf(c.lines)
		same := func(a, b *float64) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }
		if got.Outcome != c.want.Outcome || !same(got.ListedMin, c.want.ListedMin) || !same(got.ListedMax, c.want.ListedMax) ||
			got.ListedText != c.want.ListedText || got.FreeYear != c.want.FreeYear || got.Lines != c.want.Lines ||
			got.DayOne != c.want.DayOne || got.SomeOther != c.want.SomeOther {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
	}
}
