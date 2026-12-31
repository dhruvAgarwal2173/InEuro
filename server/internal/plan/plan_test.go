package plan

import (
	"context"
	"encoding/json"
	"go/parser"
	"go/token"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"sarvam-hackathon26/server/internal/catalog"
)

func str(s string) *string   { return &s }
func pct(v float64) *float64 { return &v }
func on(day string) time.Time {
	t, _ := time.ParseInLocation("2006-01-02", day, india)
	return t.Add(12 * time.Hour)
}
func ids(list []Action) string { return join(list, func(a Action) string { return a.ID }) }
func slugs(list []Scheme) string {
	return join(list, func(s Scheme) string { return s.Slug })
}
func join[T any](list []T, f func(T) string) string {
	var out []string
	for _, x := range list {
		out = append(out, f(x))
	}
	return strings.Join(out, " ")
}

// A small catalogue: two refunds tied to the product, general schemes, and the steps as shipped.
func stored() Stored {
	desk := &catalog.Contact{Name: "ICEGATE Helpdesk", Phone: "1800-3010-1000", Email: "icegatehelpdesk@icegate.gov.in"}
	goods := []string{"goods"}
	return Stored{
		Deal:        catalog.DealHead{ID: "eu", Title: "India–EU trade deal", Status: "signed", Since: "16 Dec 2026", Checked: "28 Dec 2026"},
		TradeReadOn: "2026-12-20",
		Schemes: []catalog.Scheme{
			{Slug: "rodtep", Status: "expiring", ValidTo: str("2026-12-31"), Contact: desk, Match: catalog.Match{Sells: goods, Starting: 5, Exporting: 1, Product: "linked_if_known"}},
			{Slug: "rosctl", Status: "expiring", ValidTo: str("2026-12-31"), Match: catalog.Match{Sells: goods, Starting: 5, Exporting: 1, Product: "linked"}},
			{Slug: "duty-drawback", Status: "active", Contact: desk, Match: catalog.Match{Sells: goods, Exporting: 2}},
			{Slug: "trace", Status: "active", Contact: &catalog.Contact{Name: "TRACE desk", Phone: "011-1", Email: ""}, Match: catalog.Match{Sells: goods, Starting: 2, Exporting: 3}},
			{Slug: "fairs", Status: "active", Contact: &catalog.Contact{Name: "No way to reach it"}, Match: catalog.Match{Sells: goods, Starting: 1, Exporting: 4}},
			{Slug: "tn-policy", Status: "active", Contact: &catalog.Contact{Name: "TN desk", Email: "tn@example.gov.in"}, Match: catalog.Match{Sells: goods, State: "TN", Starting: 3, Exporting: 5}},
			{Slug: "closed", Status: "expired", Match: catalog.Match{Sells: goods, Starting: 1, Exporting: 1}},
		},
		Actions: []catalog.Action{
			{ID: "dgft-account", Stages: []string{"not_exporting"}},
			{ID: "iec-apply", Stages: []string{"not_exporting"}},
			{ID: "eu-deal-read", Stages: []string{"not_exporting"}},
			{ID: "refund-garments", Stages: []string{"exporting"}, Scheme: "rosctl"},
			{ID: "refund-rate", Stages: []string{"exporting"}, Scheme: "rodtep"},
			{ID: "trade-connect", Stages: []string{"exporting"}},
			{ID: "origin-proof", Stages: []string{"exporting"}},
			{ID: "trade-fairs", Stages: []string{"exporting"}},
		},
		Lines: []catalog.ProductLine{{Code: "03061720", Schemes: []catalog.ProductScheme{{Slug: "rodtep"}}}},
		DealLines: map[string][]catalog.DealLine{
			"030617": {{Outcome: "free_now", BaseRate: "12", BasePct: pct(12), FreeYear: 1}, {Outcome: "staged", BaseRate: "12", BasePct: pct(12), FreeYear: 6}},
			"100630": {{Outcome: "excluded", BaseRate: "175 EUR/1,000 kg"}},
		},
		Trade: map[string]catalog.Trade{"030617": {Year: 2025, FromIndia: 601892791, FromAll: 3389849898, ReadOn: "2026-12-28"}, "100630": {Year: 2025, FromAll: 0}},
		Names: map[string]string{"030617": "Shrimps and prawns", "0306": "Crustaceans"},
	}
}

// The whole answer is built from stored data: there is no language client anywhere in this test.
func TestBuildForAnExporter(t *testing.T) {
	res := Build(Request{Stage: "exporting", Codes: []string{"03061720", "030617", "100630"}, State: "TN"}, stored(), on("2026-12-29"))
	if res.AsOf != "2026-12-28" || res.Deal.ID != "eu" {
		t.Errorf("as_of %q, deal %+v", res.AsOf, res.Deal)
	}
	if len(res.Products) != 2 || res.Products[0] != (Product{Code: "03061720", HS6: "030617", Name: "Shrimps and prawns", Heading: "Crustaceans"}) || res.Products[1].Name != "" {
		t.Errorf("one product for each six digits, named from the headings: %+v", res.Products)
	}
	first := res.Insights[0]
	if first.ID != "eu:030617" || first.Market == nil || first.Market.SharePct != 17.8 || first.Market.Year != 2025 || first.Market.Currency != "EUR" || first.Market.ReadOn != "2026-12-28" {
		t.Errorf("market: %+v", first.Market)
	}
	if d := first.Duty; d.Outcome != "staged" || d.FreeYear != 6 || d.DayOne != 1 || *d.ListedMin != 12 {
		t.Errorf("duty: %+v", d)
	}
	if res.Insights[1].Market != nil || res.Insights[1].Duty.Outcome != "excluded" {
		t.Errorf("no imports at all means no market figures: %+v", res.Insights[1])
	}
	if got := ids(res.Actions); got != "refund-rate trade-connect origin-proof" {
		t.Errorf("steps: %s", got)
	}
	if a := res.Actions[0]; a.Scheme != "rodtep" || a.EndsOn != "2026-12-31" || res.Actions[1].Scheme != "" || res.Actions[1].EndsOn != "" {
		t.Errorf("a step tied to a scheme carries the scheme and its last day: %+v", res.Actions)
	}
	if got := slugs(res.Schemes); got != "rodtep duty-drawback trace fairs tn-policy" {
		t.Errorf("schemes: %s", got)
	}
	if s := res.Schemes[0]; !s.ForProduct || s.Status != "expiring" || *s.ValidTo != "2026-12-31" || res.Schemes[1].ValidTo != nil {
		t.Errorf("scheme facts: %+v", res.Schemes)
	}
	// one entry per helpdesk, the schemes that share it listed together; a contact with no phone or email is left out
	if len(res.Help) != 3 || res.Help[0].Name != "ICEGATE Helpdesk" || strings.Join(res.Help[0].Schemes, " ") != "rodtep duty-drawback" ||
		res.Help[1].Name != "TRACE desk" || res.Help[2].Name != "TN desk" {
		t.Errorf("help: %+v", res.Help)
	}
	if got := strings.Join(res.Caveats, " "); got != "not_in_force normal_rate rivals_zero not_an_order" {
		t.Errorf("caveats: %s", got)
	}
}

func TestASchemeThatEndedYesterdayIsInNeitherSchemesNorSteps(t *testing.T) {
	req := Request{Stage: "exporting", Codes: []string{"030617"}}
	last := Build(req, stored(), on("2026-12-31")) // its last day still counts
	if ids(last.Actions) != "refund-rate trade-connect origin-proof" || !strings.Contains(slugs(last.Schemes), "rodtep") {
		t.Errorf("on the last day: %s / %s", ids(last.Actions), slugs(last.Schemes))
	}
	after := Build(req, stored(), on("2027-01-01"))
	if got := ids(after.Actions); got != "trade-connect origin-proof trade-fairs" {
		t.Errorf("steps the day after: %s", got)
	}
	if got := slugs(after.Schemes); strings.Contains(got, "rodtep") || strings.Contains(got, "closed") {
		t.Errorf("schemes the day after: %s", got)
	}
	for _, h := range after.Help {
		if strings.Contains(strings.Join(h.Schemes, " "), "rodtep") {
			t.Errorf("help still names the ended scheme: %+v", h)
		}
	}
	// "today" is the date in India: 20:00 UTC on the last day is already the next day there
	late := Build(req, stored(), time.Date(2026, 12, 31, 20, 0, 0, 0, time.UTC))
	if strings.Contains(slugs(late.Schemes), "rodtep") {
		t.Errorf("the day is counted in India: %s", slugs(late.Schemes))
	}
}

func TestStepsFollowTheStageAndTheProduct(t *testing.T) {
	s := stored()
	if got := ids(Build(Request{Stage: "not_exporting", Codes: []string{"030617"}}, s, on("2026-12-29")).Actions); got != "dgft-account iec-apply eu-deal-read" {
		t.Errorf("not exporting: %s", got)
	}
	s.Lines = []catalog.ProductLine{{Code: "61091000", Schemes: []catalog.ProductScheme{{Slug: "rosctl"}}}}
	if got := ids(Build(Request{Stage: "exporting", Codes: []string{"610910"}}, s, on("2026-12-29")).Actions); got != "refund-garments trade-connect origin-proof" {
		t.Errorf("garments: %s", got)
	}
	s.Lines = nil // a code that is in no table
	res := Build(Request{Stage: "exporting", Codes: []string{"999999"}}, s, on("2026-12-29"))
	if ids(res.Actions) != "trade-connect origin-proof trade-fairs" || res.Insights[0].Duty.Outcome != "no_line" || res.Insights[0].Market != nil {
		t.Errorf("unknown code: %s %+v", ids(res.Actions), res.Insights[0])
	}
}

func TestCaveatsFollowWhatTheDealDoesToTheFirstProduct(t *testing.T) {
	s := stored()
	s.DealLines["000001"] = []catalog.DealLine{{Outcome: "free_now", BaseRate: "0", BasePct: pct(0), FreeYear: 1}}
	s.DealLines["000002"] = []catalog.DealLine{{Outcome: "quota", BaseRate: "50", BasePct: pct(50)}}
	for code, want := range map[string]string{
		"030617": "not_in_force normal_rate rivals_zero not_an_order",
		"000002": "not_in_force normal_rate rivals_zero not_an_order",
		"100630": "figures_only", "000001": "figures_only", "999999": "figures_only",
	} {
		if got := strings.Join(Build(Request{Stage: "exporting", Codes: []string{code}}, s, on("2026-12-29")).Caveats, " "); got != want {
			t.Errorf("%s: %s, want %s", code, got, want)
		}
	}
	s.Deal.Status = "in_force"
	if got := strings.Join(Build(Request{Stage: "exporting", Codes: []string{"030617"}}, s, on("2026-12-29")).Caveats, " "); got != "normal_rate rivals_zero not_an_order" {
		t.Errorf("once the deal is in force: %s", got)
	}
}

func TestNoBusinessGetsTheDateAndTheDealAndEmptyLists(t *testing.T) {
	s := stored()
	s.Deal.Checked = "not a date"
	res := Build(Request{Stage: "no_business", Codes: []string{"junk"}}, s, on("2026-12-29"))
	raw, _ := json.Marshal(res)
	want := `{"as_of":"2026-12-20","deal":{"id":"eu","title":"India–EU trade deal","status":"signed","since":"16 Dec 2026","checked":"not a date"},"products":[],"insights":[],"actions":[],"schemes":[],"help":[],"caveats":[],"licences":[],"notices":[],"export":[]}`
	if string(raw) != want {
		t.Errorf("got  %s\nwant %s", raw, want)
	}
}

func TestBadRequestsAreRefusedBeforeAnythingIsRead(t *testing.T) {
	h := Handler{} // no database: a refused request must not reach it
	for body, want := range map[string]string{
		`not json`:                                   "bad request",
		`{"stage":"selling","codes":["610910"]}`:     "bad stage",
		`{"stage":"exporting","codes":["61091"]}`:    "bad codes",
		`{"stage":"exporting","codes":["6109100a"]}`: "bad codes",
		`{"stage":"exporting","codes":[]}`:           "bad codes",
		`{"stage":"not_exporting"}`:                  "bad codes",
		`{"stage":"exporting","codes":["100000","200000","300000","400000","500000","600000","700000"]}`: "bad codes",
		`{"stage":"exporting","codes":["610910"],"state":"XX"}`:                                          "bad state",
		`{"stage":"exporting","codes":["610910"],"state":"tn"}`:                                          "bad state",
		`{"stage":"exporting","codes":["610910"],"pad":"` + strings.Repeat("x", 5000) + `"}`:             "bad request",
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/v1/plan", strings.NewReader(body)))
		if w.Code != http.StatusBadRequest || strings.TrimSpace(w.Body.String()) != want {
			t.Errorf("%.60s: %d %q, want 400 %q", body, w.Code, strings.TrimSpace(w.Body.String()), want)
		}
	}
	if p := (Request{Stage: "no_business", State: "TN", Lang: "xx"}).Check(); p != "" {
		t.Errorf("no business needs no code, and an unknown language is not an error: %q", p)
	}
}

// The plan must never be able to spend money: this package does not import the language service.
func TestThisPackageDoesNotImportTheLanguageService(t *testing.T) {
	pkgs, err := parser.ParseDir(token.NewFileSet(), ".", nil, parser.ImportsOnly)
	if err != nil {
		t.Fatal(err)
	}
	for _, pkg := range pkgs {
		for name, file := range pkg.Files {
			for _, imp := range file.Imports {
				if strings.Contains(imp.Path.Value, "/sarvam\"") {
					t.Errorf("%s imports %s", name, imp.Path.Value)
				}
			}
		}
	}
}

// The handler against the real tables (skipped without a database; run with: make mocktest).
func TestMockPlanFromTheRealTables(t *testing.T) {
	url := os.Getenv("API_DATABASE_URL")
	if url == "" {
		t.Skip("no database configured; run with: make mocktest")
	}
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Skip("database not reachable: ", err)
	}
	defer pool.Close()
	var loaded int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM catalog.deal_tariff WHERE deal='eu'`).Scan(&loaded); err != nil || loaded == 0 {
		t.Skip("the EU tariff schedule is not loaded: make deal-tariff")
	}
	h := Handler{DB: pool, Schemes: func(ctx context.Context) ([]catalog.Scheme, error) { return catalog.List(ctx, pool) }}
	ask := func(body string) (int, Response) {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/v1/plan", strings.NewReader(body)))
		var res Response
		if w.Code == http.StatusOK {
			if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
				t.Fatalf("%s: %v", body, err)
			}
			for _, list := range []string{`"products":null`, `"insights":null`, `"actions":null`, `"schemes":null`, `"help":null`, `"caveats":null`, `"licences":null`, `"notices":null`, `"export":null`} {
				if strings.Contains(w.Body.String(), list) {
					t.Errorf("%s: %s", body, list)
				}
			}
		}
		return w.Code, res
	}

	// what the product needs, from catalog.licence_product, and the notices about it, from catalog.notice_product
	needs := func(r Response) string { return join(r.Licences, func(l Licence) string { return l.ID }) }
	if _, pepper := ask(`{"stage":"not_exporting","codes":["09041110"],"state":"KL","lang":"en"}`); needs(pepper) != "fssai spices-cres" {
		t.Errorf("black pepper needs %q", needs(pepper))
	}
	if _, rice := ask(`{"stage":"exporting","codes":["100630"],"state":"PB","lang":"en"}`); needs(rice) != "fssai apeda phytosanitary rice-rule" || len(rice.Notices) == 0 || !strings.Contains(rice.Notices[0].Title, "1006") {
		t.Errorf("rice needs %q, notices %+v", needs(rice), rice.Notices)
	}
	// every product has one reconciled position (catalog.export_position), whatever the facts came from
	position := func(body string) string {
		_, res := ask(body)
		out := []string{}
		for _, e := range res.Export {
			line := e.HS6 + "=" + e.Status
			for _, f := range e.Facts {
				line += " " + f.Kind + ":" + f.LicenceID + f.Number + ":" + f.Scope
			}
			out = append(out, line)
		}
		return strings.Join(out, "; ")
	}
	for body, want := range map[string]string{
		`{"stage":"exporting","codes":["440131"],"state":"PB","lang":"en"}`:          "440131=restricted notice:04/2026-27:all",                            // the notice names the product's only item
		`{"stage":"exporting","codes":["100630"],"state":"PB","lang":"en"}`:          "100630=free_with_conditions rule:rice-rule:all",                     // the rice notices are folded into our row
		`{"stage":"exporting","codes":["100199"],"state":"PB","lang":"en"}`:          "100199=varies rule:wheat-rule:all notice:wheat-rule35/2026-27:some", // wheat is open, meslin is not
		`{"stage":"exporting","codes":["10019910"],"state":"PB","lang":"en"}`:        "100199=free notice:wheat-rule35/2026-27:all rule:wheat-rule:all",    // the notice about exactly this item decides
		`{"stage":"exporting","codes":["110100"],"state":"PB","lang":"en"}`:          "110100=free notice:wheat-rule34/2026-27:all",
		`{"stage":"not_exporting","codes":["440399"],"state":"AP","lang":"en"}`:      "440399=varies rule:red-sanders-rule:some", // one kind of the product is restricted
		`{"stage":"exporting","codes":["070320"],"state":"MP","lang":"en"}`:          "",                                         // garlic is not onions
		`{"stage":"exporting","codes":["610910"],"state":"TN","lang":"en"}`:          "",
		`{"stage":"exporting","codes":["440131","610910"],"state":"TN","lang":"en"}`: "440131=restricted notice:04/2026-27:all",
	} {
		if got := position(body); got != want {
			t.Errorf("%s:\n got  %q\n want %q", body, got, want)
		}
	}
	// a notice that has been read says what it decided (catalog.notice_note), is linked by the codes it prints,
	// and is left out once a later notice replaced it
	if _, pellets := ask(`{"stage":"exporting","codes":["440131"],"state":"PB","lang":"en"}`); len(pellets.Notices) != 1 || pellets.Notices[0].Status != "restricted" || !strings.Contains(pellets.Notices[0].Says, "Wood pellets") {
		t.Errorf("wood pellets: %+v", pellets.Notices)
	}
	if _, wheat := ask(`{"stage":"exporting","codes":["100199"],"state":"PB","lang":"en"}`); len(wheat.Notices) != 1 || wheat.Notices[0].Number != "35/2026-27" || wheat.Notices[0].Status != "free" {
		t.Errorf("wheat shows only the notice in force: %+v", wheat.Notices)
	}
	if _, soya := ask(`{"stage":"exporting","codes":["120190"],"state":"MP","lang":"en"}`); len(soya.Notices) != 0 {
		t.Errorf("a notice about agarwood is not about soya beans: %+v", soya.Notices)
	}
	if _, shirts := ask(`{"stage":"not_exporting","codes":["610910"],"state":"TN","lang":"en"}`); len(shirts.Licences) != 0 || len(shirts.Notices) != 0 {
		t.Errorf("cotton T-shirts need nothing of their own: %+v %+v", shirts.Licences, shirts.Notices)
	}

	code, res := ask(`{"stage":"not_exporting","codes":["610910"],"state":"TN","lang":"en"}`)
	if code != 200 || res.Deal.ID != "eu" || res.AsOf == "" || len(res.Products) != 1 || !strings.Contains(res.Products[0].Name, "T-shirts") {
		t.Fatalf("cotton T-shirts: %d %+v", code, res)
	}
	in := res.Insights[0]
	if in.Duty.Outcome != "free_now" || in.Duty.ListedMin == nil || *in.Duty.ListedMin != 12 || in.Duty.FreeYear != 1 || in.Market == nil || in.Market.FromIndia <= 0 || in.Market.FromIndia >= in.Market.FromAll {
		t.Errorf("cotton T-shirts pay 12%% and go to zero on day one: %+v %+v", in.Duty, in.Market)
	}
	if ids(res.Actions) != "dgft-account iec-apply eu-deal-read" || len(res.Schemes) == 0 || len(res.Schemes) > 6 || len(res.Help) == 0 || len(res.Help) > 3 {
		t.Errorf("steps %s, %d schemes, %d helpdesks", ids(res.Actions), len(res.Schemes), len(res.Help))
	}

	if _, res = ask(`{"stage":"exporting","codes":["030617"],"state":"AP","lang":"en"}`); len(res.Insights) != 1 || res.Insights[0].Duty.Outcome != "staged" || res.Insights[0].Duty.FreeYear <= 1 {
		t.Errorf("shrimp falls in steps: %+v", res.Insights)
	}
	known := map[string]bool{}
	actions, _ := catalog.Actions(context.Background(), pool)
	for _, a := range actions {
		known[a.ID] = true
	}
	if len(res.Actions) != 3 {
		t.Errorf("an exporter gets three steps: %s", ids(res.Actions))
	}
	for _, a := range res.Actions {
		if !known[a.ID] {
			t.Errorf("step %q is not in the catalogue", a.ID)
		}
	}

	for hs6, want := range map[string]string{"091030": "already_zero", "100630": "excluded", "720839": "quota", "640399": "free_now", "999999": "no_line", "020751": "partial"} {
		_, res := ask(`{"stage":"exporting","codes":["` + hs6 + `"],"state":""}`)
		if len(res.Insights) != 1 || res.Insights[0].Duty.Outcome != want {
			t.Errorf("%s: %+v, want %s", hs6, res.Insights, want)
			continue
		}
		caveats := strings.Join(res.Caveats, " ")
		switch want {
		case "already_zero", "excluded", "no_line":
			if caveats != "figures_only" {
				t.Errorf("%s: caveats %s", hs6, caveats)
			}
		default:
			if !strings.HasSuffix(caveats, "normal_rate rivals_zero not_an_order") {
				t.Errorf("%s: caveats %s", hs6, caveats)
			}
		}
		if d := res.Insights[0].Duty; hs6 == "640399" && (d.ListedMin == nil || *d.ListedMin != 5 || *d.ListedMax != 8) {
			t.Errorf("640399 is listed at 5 to 8: %+v", d)
		}
		if hs6 == "999999" && res.Insights[0].Market != nil {
			t.Errorf("999999 has no trade figures: %+v", res.Insights[0].Market)
		}
	}

	if code, res := ask(`{"stage":"no_business","codes":[],"state":"","lang":"en"}`); code != 200 || res.AsOf == "" || len(res.Products)+len(res.Insights)+len(res.Actions)+len(res.Schemes)+len(res.Help)+len(res.Caveats) != 0 {
		t.Errorf("no business: %d %+v", code, res)
	}
}

func TestLicencesAndNoticesAreGroupedByRowWithTheirProducts(t *testing.T) {
	s := stored()
	s.Licences = []catalog.LicenceHit{
		{ID: "fssai", Need: "law", Code: "090411"}, {ID: "fssai", Need: "law", Code: "09041110"}, {ID: "fssai", Need: "law", Code: "100630"},
		{ID: "spices-cres", Need: "law", Code: "090411"},
		{ID: "rice-policy", Need: "policy", Code: "100630"},
	}
	s.Notices = []catalog.PolicyNotice{
		{Number: "47", Date: "2026-11-09", Title: "Amendment in Export Policy Condition under HSN 1006", URL: "https://content.dgft.gov.in/a.pdf", Code: "100630"},
		{Number: "47", Date: "2026-11-09", Title: "Amendment in Export Policy Condition under HSN 1006", URL: "https://content.dgft.gov.in/a.pdf", Code: "10063010"},
		{Number: "12", Date: "2026-04-10", Title: "Amendment in Export Policy Condition under HSN 1006", URL: "https://content.dgft.gov.in/b.pdf", Code: "100630"},
	}
	res := Build(Request{Stage: "not_exporting", Codes: []string{"090411", "100630"}}, s, on("2026-12-31"))
	got, _ := json.Marshal(map[string]any{"l": res.Licences, "n": res.Notices})
	want := `{"l":[{"id":"fssai","need":"law","hs6":["090411","100630"]},{"id":"spices-cres","need":"law","hs6":["090411"]},{"id":"rice-policy","need":"policy","hs6":["100630"]}],` +
		`"n":[{"number":"47","date":"2026-11-09","title":"Amendment in Export Policy Condition under HSN 1006","url":"https://content.dgft.gov.in/a.pdf","hs6":["100630"]},` +
		`{"number":"12","date":"2026-04-10","title":"Amendment in Export Policy Condition under HSN 1006","url":"https://content.dgft.gov.in/b.pdf","hs6":["100630"]}]}`
	if string(got) != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestANoticeCarriesWhatItDecidedOnlyWhenRead(t *testing.T) {
	s := stored()
	s.Notices = []catalog.PolicyNotice{
		{Number: "04/2026-27", Date: "2026-04-06", Title: "Amendment in Export Policy of Wood Pellets", URL: "https://content.dgft.gov.in/a.pdf", Code: "440131", Status: "restricted", Says: "Wood pellets need an export authorisation."},
		{Number: "9", Date: "2026-03-01", Title: "Amendment in export policy of wood chips", URL: "https://content.dgft.gov.in/b.pdf", Code: "440131"},
	}
	got, _ := json.Marshal(Build(Request{Stage: "exporting", Codes: []string{"440131"}}, s, on("2026-12-31")).Notices)
	want := `[{"number":"04/2026-27","date":"2026-04-06","title":"Amendment in Export Policy of Wood Pellets","url":"https://content.dgft.gov.in/a.pdf","hs6":["440131"],"status":"restricted","says":"Wood pellets need an export authorisation."},{"number":"9","date":"2026-03-01","title":"Amendment in export policy of wood chips","url":"https://content.dgft.gov.in/b.pdf","hs6":["440131"]}]`
	if string(got) != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestAtMostFiveNotices(t *testing.T) {
	s := stored()
	for i := 0; i < 8; i++ {
		s.Notices = append(s.Notices, catalog.PolicyNotice{Number: string(rune('1' + i)), Date: "2026-06-01", Title: "Amendment in export policy of sugar", URL: "https://content.dgft.gov.in/x.pdf", Code: "170199"})
	}
	if n := len(Build(Request{Stage: "exporting", Codes: []string{"170199"}}, s, on("2026-12-31")).Notices); n != maxNotices {
		t.Errorf("%d notices, want %d", n, maxNotices)
	}
}

func TestPositionCodes(t *testing.T) {
	for _, c := range []struct{ asked, want []string }{
		{[]string{"440131"}, []string{"440131"}},
		{[]string{"10019910"}, []string{"10019910"}},
		{[]string{"10019910", "10019910"}, []string{"10019910"}},
		{[]string{"10019910", "610910", "10019920"}, []string{"100199", "610910"}},
		{[]string{"100199", "10019910"}, []string{"100199"}},
		{[]string{"10019910", "100199", "10019920"}, []string{"100199"}},
	} {
		if got := positionCodes(c.asked); !slices.Equal(got, c.want) {
			t.Errorf("positionCodes(%v) = %v, want %v", c.asked, got, c.want)
		}
	}
}

// Goods whose export is restricted get the DGFT authorisation as a step: for the whole product,
// or marked "some kinds" when only a narrower fact restricts.
func TestRestrictedGoodsGetTheAuthorisationStep(t *testing.T) {
	s := stored()
	s.Authorisation = "export-authorisation"
	s.Export = []catalog.ExportPosition{
		{Code: "440131", Status: "restricted", Facts: []catalog.ExportFact{{Kind: "notice", Scope: "all", Status: "restricted"}}},
		{Code: "440399", Status: "varies", Facts: []catalog.ExportFact{{Kind: "rule", Scope: "some", Status: "restricted"}}},
		{Code: "110100", Status: "free", Facts: []catalog.ExportFact{{Kind: "notice", Scope: "all", Status: "free"}}},
		{Code: "020230", Status: "varies", Facts: []catalog.ExportFact{{Kind: "rule", Scope: "all", Status: "mixed"}}},
	}
	res := Build(Request{Stage: "exporting", Codes: []string{"440131", "440399", "110100", "020230"}, State: "PB", Lang: "en"}, s, time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC))
	if len(res.Licences) == 0 || res.Licences[0].ID != "export-authorisation" || !slices.Equal(res.Licences[0].HS6, []string{"440131", "440399"}) || !slices.Equal(res.Licences[0].Some, []string{"440399"}) {
		t.Errorf("licences = %+v, want the authorisation first, for 440131 and (some kinds) 440399", res.Licences)
	}
	s.Authorisation = "" // a catalogue without the row: no step, nothing invented
	if res := Build(Request{Stage: "exporting", Codes: []string{"440131"}, State: "PB", Lang: "en"}, s, time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)); len(res.Licences) != 0 {
		t.Errorf("without the row: licences = %+v", res.Licences)
	}
}
