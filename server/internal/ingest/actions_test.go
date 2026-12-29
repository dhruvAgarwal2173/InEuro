package ingest

import (
	"regexp"
	"strings"
	"testing"

	"sarvam-hackathon26/server/internal/catalog"
)

func seedPages() map[string]map[string]bool {
	return map[string]map[string]bool{
		"guides":  {"dgft-account": true, "iec-application": true, "trade-connect-account": true},
		"schemes": {"rodtep": true, "rosctl": true, "epm-market-access-support": true},
		"deals":   {"eu": true, "claim-lower-duty": true},
	}
}

// The steps file as shipped loads, in its order, and keeps to the wording rules.
func TestTheShippedStepsFileIsAccepted(t *testing.T) {
	var f struct {
		Actions []catalog.Action `yaml:"actions"`
	}
	if err := readYAML("../../../data/seed/actions.yaml", &f); err != nil {
		t.Fatal(err)
	}
	if err := checkActions(f.Actions, seedPages()); err != nil {
		t.Fatal(err)
	}
	var ids []string
	free := regexp.MustCompile(`(?i)\bfree\b`)
	for _, a := range f.Actions {
		ids = append(ids, a.ID)
		if free.MatchString(a.Title + " " + a.Text + " " + a.Link.Label) {
			t.Errorf("%s says \"free\"", a.ID)
		}
	}
	if got, want := strings.Join(ids, " "), "dgft-account iec-apply eu-deal-read refund-garments refund-rate trade-connect origin-proof trade-fairs"; got != want {
		t.Errorf("steps are %s, want %s", got, want)
	}
}

func TestAStepsFileThatWouldBreakAPlanIsRefused(t *testing.T) {
	step := func(id, stage, scheme, href string) catalog.Action {
		return catalog.Action{ID: id, Stages: []string{stage}, Scheme: scheme, Title: "A title", Text: "Some text.", Link: catalog.StepLink{Label: "Open", Href: href}}
	}
	good := func() []catalog.Action {
		var out []catalog.Action
		for _, stage := range actionStages {
			for _, n := range []string{"a", "b", "c"} {
				out = append(out, step(stage[:3]+"-"+n, stage, "", "guides/dgft-account"))
			}
		}
		return out
	}
	if err := checkActions(good(), seedPages()); err != nil {
		t.Fatalf("a sound file was refused: %v", err)
	}
	for name, c := range map[string]struct {
		change func([]catalog.Action) []catalog.Action
		says   string
	}{
		"a repeated id":       {func(a []catalog.Action) []catalog.Action { a[1].ID = a[0].ID; return a }, "used twice"},
		"an id with capitals": {func(a []catalog.Action) []catalog.Action { a[0].ID = "Bad_Id"; return a }, "lower-case"},
		"an unknown stage":    {func(a []catalog.Action) []catalog.Action { a[0].Stages = []string{"no_business"}; return a }, "unknown stage"},
		"no stage":            {func(a []catalog.Action) []catalog.Action { a[0].Stages = nil; return a }, "needs `stages`"},
		"no title":            {func(a []catalog.Action) []catalog.Action { a[0].Title = ""; return a }, "needs `title`"},
		"no link":             {func(a []catalog.Action) []catalog.Action { a[0].Link = catalog.StepLink{}; return a }, "needs `title`"},
		"a link off the site": {func(a []catalog.Action) []catalog.Action { a[0].Link.Href = "https://example.org/x"; return a }, "inside the site"},
		"a guide that does not exist": {func(a []catalog.Action) []catalog.Action {
			a[0].Link.Href = "guides/no-such-guide"
			return a
		}, "not in the seed files"},
		"a scheme page that does not exist": {func(a []catalog.Action) []catalog.Action {
			a[0].Link.Href = "schemes/no-such-scheme/list"
			return a
		}, "not in the seed files"},
		"an unknown scheme": {func(a []catalog.Action) []catalog.Action {
			return append(a, step("extra", "exporting", "no-such-scheme", "deals/eu"))
		}, "not in schemes.yaml"},
		"a stage with two steps that always apply": {func(a []catalog.Action) []catalog.Action {
			a[0].Scheme = "rodtep"
			return a
		}, "needs at least 3"},
	} {
		err := checkActions(c.change(good()), seedPages())
		if err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: got %v, want a refusal saying %q", name, err, c.says)
		}
	}
}
