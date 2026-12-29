package intake

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"sarvam-hackathon26/server/internal/catalog"
	"sarvam-hackathon26/server/internal/sarvam"
)

// These tests run the whole search against the real product table without calling Sarvam.
// The language service is replaced by a stand-in:
//   - a search phrase is given the stored vector of a known tariff line (the "anchor"), which
//     is where a real embedding of that phrase should land;
//   - the model's "choose a line" step always takes the first line offered for each product.
// So they test what our own code and the database do: what is searched, what is offered and
// in what order, which schemes follow, and that the same input gives the same answer.
// They are skipped when no database is configured (run them with: make mocktest).

type mockLang struct {
	fake
	anchors map[string][]float32 // search phrase -> stand-in vector
	offered *string              // the text last sent to the choosing step
}

func (f mockLang) Embed(_ context.Context, in []string) ([][]float32, error) {
	out := make([][]float32, len(in))
	for i, q := range in {
		out[i] = f.anchors[strings.TrimPrefix(q, catalog.QueryPrefix)]
	}
	return out, nil
}

var productHead = regexp.MustCompile(`^Product (\d+):`)
var codeLine = regexp.MustCompile(`^  (\d{8}) \|`)

func (f mockLang) ChatJSON(ctx context.Context, m string, msgs []sarvam.Message, name string, sch json.RawMessage, n int, out any) error {
	if name != "picks" {
		return f.fake.ChatJSON(ctx, m, msgs, name, sch, n, out)
	}
	*f.offered = msgs[1].Content
	var p picks
	product, taken := -1, map[int]bool{}
	for _, line := range strings.Split(msgs[1].Content, "\n") {
		if h := productHead.FindStringSubmatch(line); h != nil {
			product, _ = strconv.Atoi(h[1])
		} else if c := codeLine.FindStringSubmatch(line); c != nil && product >= 0 && !taken[product] {
			taken[product] = true
			p.Picks = append(p.Picks, struct {
				Product int    `json:"product"`
				Code    string `json:"code"`
			}{product, c[1]})
		}
	}
	raw, _ := json.Marshal(p)
	return json.Unmarshal(raw, out)
}

func mockDB(t *testing.T) *pgxpool.Pool {
	url := os.Getenv("API_DATABASE_URL")
	if url == "" {
		t.Skip("no database configured; run with: make mocktest")
	}
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Skip("database not reachable: ", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func anchor(t *testing.T, pool *pgxpool.Pool, code string) []float32 {
	var text string
	if err := pool.QueryRow(context.Background(), `SELECT embedding::text FROM catalog.product WHERE hs_code=$1 AND embedding IS NOT NULL`, code).Scan(&text); err != nil {
		t.Skipf("tariff line %s has no stored vector: %v", code, err)
	}
	parts := strings.Split(strings.Trim(text, "[]"), ",")
	v := make([]float32, len(parts))
	for i, p := range parts {
		f, _ := strconv.ParseFloat(p, 32)
		v[i] = float32(f)
	}
	return v
}

func offeredCodes(text string) []string {
	var out []string
	for _, line := range strings.Split(text, "\n") {
		if c := codeLine.FindStringSubmatch(line); c != nil {
			out = append(out, c[1])
		}
	}
	return out
}

func TestMockSearchAgainstTheRealProductTable(t *testing.T) {
	pool := mockDB(t)
	ctx := context.Background()
	schemes, err := catalog.List(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	find := func(ctx context.Context, q []float32, phrase string) ([]catalog.ProductLine, error) {
		return catalog.SearchProducts(ctx, pool, q, phrase, 12, 10)
	}
	cases := []struct {
		name, said, facts string
		anchors           map[string]string // phrase -> tariff line whose vector stands in for it
		wantFirst         string            // the line that must be offered among the first three
		wantChapters      string            // every one of the first six offered lines starts with one of these
		never             string            // no offered line may start with this
		wantScheme        string            // a scheme that must be in the answer
	}{
		{
			name: "coir pith is not cocoa", said: "we export coir pith from Kerala",
			facts:   `{"is_business":true,"understood":"Your business exports coir pith.","exports_already":"yes","sells":"goods","state":"KL","products":[{"name":"coir pith","kind":"own","terms":["coco peat"]}]}`,
			anchors: map[string]string{"coir pith": "53050040", "coco peat": "53050040"}, wantFirst: "53050040", wantChapters: "53 14", never: "18", wantScheme: "rodtep",
		},
		{
			name: "dried coconut", said: "I sell dried coconut",
			facts:   `{"is_business":true,"understood":"Your business sells dried coconut.","exports_already":"unknown","sells":"goods","state":"","products":[{"name":"dried coconut","kind":"own","terms":["coconut"]}]}`,
			anchors: map[string]string{"dried coconut": "08011920", "coconut": "08011920"}, wantFirst: "08011920", wantChapters: "08", never: "18", wantScheme: "rodtep",
		},
		{
			name: "cotton T-shirts bring the garment scheme", said: "we make cotton t-shirts and sell to the UK",
			facts:   `{"is_business":true,"understood":"Your business makes cotton T-shirts.","exports_already":"yes","sells":"goods","state":"","products":[{"name":"cotton t-shirts","kind":"own","terms":["t-shirts"]}]}`,
			anchors: map[string]string{"cotton t-shirts": "61091000", "t-shirts": "61091000"}, wantFirst: "61091000", wantChapters: "61", never: "52", wantScheme: "rosctl",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var offered string
			lang := mockLang{fake: fake{c.facts}, anchors: map[string][]float32{}, offered: &offered}
			for phrase, code := range c.anchors {
				lang.anchors[phrase] = anchor(t, pool, code)
			}
			phraseVectors.Lock() // each case starts with no remembered vectors
			phraseVectors.m = map[string][]float32{}
			phraseVectors.Unlock()
			res, err := Understand(ctx, lang, schemes, find, Request{Text: c.said, Reply: "en"})
			if err != nil {
				t.Fatal(err)
			}
			codes := offeredCodes(offered)
			t.Logf("offered %d lines, first six %v; chosen %s; schemes: %s", len(codes), codes[:min(6, len(codes))], res.Products[0].Lines[0].Code, slugs(res.Schemes))
			if len(codes) == 0 || len(codes) > perProduct {
				t.Fatalf("offered %d lines, want 1 to %d", len(codes), perProduct)
			}
			inFirst := false
			for i, code := range codes {
				inFirst = inFirst || (i < 3 && code == c.wantFirst)
				if strings.HasPrefix(code, c.never) {
					t.Errorf("line %s from chapter %s was offered", code, c.never)
				}
				if i < 6 && !strings.Contains(c.wantChapters, code[:2]) {
					t.Errorf("line %s is among the first six offered; expected chapters %s there", code, c.wantChapters)
				}
			}
			if !inFirst {
				t.Errorf("%s is not among the first three lines offered: %v", c.wantFirst, codes[:min(3, len(codes))])
			}
			if res.ProductsUnchecked || len(res.Products) != 1 {
				t.Fatalf("products: %+v unchecked=%v", res.Products, res.ProductsUnchecked)
			}
			if !strings.Contains(" "+slugs(res.Schemes)+" ", " "+c.wantScheme+" ") {
				t.Errorf("scheme %s missing from: %s", c.wantScheme, slugs(res.Schemes))
			}
			// the same question again gives exactly the same answer
			var again string
			lang.offered = &again
			res2, _ := Understand(ctx, lang, schemes, find, Request{Text: c.said, Reply: "en"})
			a, _ := json.Marshal(res)
			b, _ := json.Marshal(res2)
			if string(a) != string(b) || offered != again {
				t.Error("the second run gave a different answer")
			}
		})
	}
}

func TestMockSearchSaysSoWhenProductsCannotBeChecked(t *testing.T) {
	facts := `{"is_business":true,"understood":"Your business sells brass lamps.","exports_already":"no","sells":"goods","state":"","products":[{"name":"brass lamps","kind":"own","terms":["diya"]}]}`
	down := func(context.Context, []float32, string) ([]catalog.ProductLine, error) {
		return nil, context.DeadlineExceeded
	}
	res, err := Understand(context.Background(), fake{facts}, cat, down, Request{Text: "brass lamps", Reply: "en"})
	if err != nil {
		t.Fatal(err)
	}
	if !res.ProductsUnchecked || len(res.Products) != 0 || len(res.Schemes) == 0 {
		t.Fatalf("want unchecked products and still some schemes, got unchecked=%v products=%d schemes=%d", res.ProductsUnchecked, len(res.Products), len(res.Schemes))
	}
}

// An owner writes "hum achar banate hain". The model's English phrases say "pickles"; the stand-in
// vector is deliberately a wrong neighbourhood (cocoa powder), as if meaning search had missed.
// The trade-name list must still put the pickle lines on the shortlist, first.
func TestMockTradeNamePutsTheRightLinesOnTheShortlist(t *testing.T) {
	pool := mockDB(t)
	ctx := context.Background()
	aliases, err := catalog.LoadAliases(ctx, pool, false)
	if err != nil || len(aliases) == 0 {
		t.Skip("no trade names loaded; run make seed")
	}
	find := func(ctx context.Context, q []float32, phrase string) ([]catalog.ProductLine, error) {
		lines, err := catalog.SearchProducts(ctx, pool, q, phrase, 12, 10)
		if err != nil {
			return nil, err
		}
		more, err := catalog.AliasLines(ctx, pool, q, catalog.AliasTargets(aliases, phrase), 6)
		return append(lines, more...), err
	}
	named := func(ctx context.Context, q []float32, text string) ([]catalog.ProductLine, error) {
		return catalog.AliasLines(ctx, pool, q, catalog.AliasTargets(aliases, text), 6)
	}
	facts := `{"is_business":true,"understood":"Your business makes preserved vegetables.","exports_already":"no","sells":"goods","state":"","products":[{"name":"preserved vegetables","kind":"own","terms":["prepared vegetables"]}]}`
	wrong := anchor(t, pool, "18050000")
	for _, c := range []struct {
		name  string
		named []Finder
		want  bool
	}{{"without the list the vinegar-pickle line is missing", nil, false}, {"with the list they lead", []Finder{named}, true}} {
		t.Run(c.name, func(t *testing.T) {
			var offered string
			lang := mockLang{fake: fake{facts}, anchors: map[string][]float32{"preserved vegetables": wrong, "prepared vegetables": wrong}, offered: &offered}
			phraseVectors.Lock()
			phraseVectors.m = map[string][]float32{}
			phraseVectors.Unlock()
			if _, err := Understand(ctx, lang, nil, find, Request{Text: "hum achar banate hain", Reply: "en"}, c.named...); err != nil {
				t.Fatal(err)
			}
			codes := offeredCodes(offered)
			place := map[string]int{}
			for i, code := range codes {
				place[code] = i + 1
			}
			// 20019000 is pickles in vinegar, 20059900 vegetables in oil or brine: where achar is classified
			t.Logf("%d lines offered; first four %v; 20019000 at place %d, 20059900 at place %d (0 = not offered)", len(codes), codes[:min(4, len(codes))], place["20019000"], place["20059900"])
			if !c.want && place["20019000"] != 0 {
				t.Errorf("20019000 was offered without the trade-name list; this test no longer shows its effect")
			}
			if c.want && (place["20019000"] == 0 || place["20019000"] > 12 || place["20059900"] == 0 || place["20059900"] > 12) {
				t.Errorf("the pickle lines should be among the first twelve offered")
			}
		})
	}
}

// A business selling cotton T-shirts is told what the EU deal does to its duty; one selling
// something the EU already lets in free of duty is told nothing.
func TestMockDealGainForTheOwnersProduct(t *testing.T) {
	pool := mockDB(t)
	var loaded int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM catalog.deal_tariff WHERE deal='eu'`).Scan(&loaded); err != nil || loaded == 0 {
		t.Skip("the EU tariff schedule is not loaded: make deal-tariff")
	}
	g, err := catalog.DealGainFor(context.Background(), pool, "eu", []string{"61091000", "61099090"})
	if err != nil || g == nil {
		t.Fatalf("T-shirts: %v %+v", err, g)
	}
	if g.DutyMax != 12 || g.DutyMin != 12 || g.DayOne != g.Lines || g.FreeYear != 1 || g.Lines < 3 || g.Other != 0 {
		t.Errorf("T-shirts pay 12%% today and go to zero on day one: %+v", g)
	}
	if g.FromAll > 0 && (g.FromIndia <= 0 || g.FromIndia >= g.FromAll) {
		t.Errorf("trade figures look wrong: %+v", g)
	}
	// frozen shrimp: zero only after yearly steps
	if g, err = catalog.DealGainFor(context.Background(), pool, "eu", []string{"03061790"}); err != nil || g == nil || g.FreeYear <= 1 || g.DayOne == g.Lines {
		t.Errorf("shrimp falls in steps: %v %+v", err, g)
	}
	// cocoa beans are duty-free in the EU already
	if g, err = catalog.DealGainFor(context.Background(), pool, "eu", []string{"18010000"}); err != nil || g != nil {
		t.Errorf("nothing to gain on cocoa beans: %v %+v", err, g)
	}
	// rice is left out of the deal
	if g, err = catalog.DealGainFor(context.Background(), pool, "eu", []string{"10063020"}); err != nil || g != nil {
		t.Errorf("nothing to gain on rice: %v %+v", err, g)
	}
}

// The lookup on the "which products gain" page: a word finds the product, not a group that merely mentions it.
func TestMockDealLookupFindsWhatWasAsked(t *testing.T) {
	pool := mockDB(t)
	var loaded int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM catalog.deal_tariff WHERE deal='eu'`).Scan(&loaded); err != nil || loaded == 0 {
		t.Skip("the EU tariff schedule is not loaded: make deal-tariff")
	}
	aliases, err := catalog.LoadAliases(context.Background(), pool, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		q, by     string
		first     []string // the first product is one of these 4-digit groups
		neverLead string   // and none of the first three is in this one
	}{
		{"camera", "words", []string{"8525", "9006", "9007"}, "4202"},          // not camera cases
		{"turmeric", "words", []string{"0910"}, ""},                            // the spice leads, not the oils that mention it
		{"furniture", "words", []string{"9403", "9401"}, "8452"},               // not sewing-machine furniture
		{"brass handicraft", "name", []string{"7418", "7419", "8306"}, "6212"}, // "bras" must not answer for "brass"
		{"achar", "name", []string{"2001", "2005", "2008"}, ""},
		{"61091000", "code", []string{"6109"}, ""},
		{"0306 17", "code", []string{"0306"}, ""},
	} {
		res, err := catalog.DealLookup(context.Background(), pool, "eu", c.q, aliases, nil)
		if err != nil || len(res.Products) == 0 {
			t.Errorf("%q: nothing found (%v)", c.q, err)
			continue
		}
		lead := res.Products[0].HS6[:4]
		ok := false
		for _, f := range c.first {
			ok = ok || f == lead
		}
		if !ok || res.By != c.by {
			t.Errorf("%q: first is %s %q found by %s; want one of %v by %s", c.q, res.Products[0].HS6, res.Products[0].Name, res.By, c.first, c.by)
		}
		for i, p := range res.Products {
			if i < 3 && c.neverLead != "" && p.HS6[:4] == c.neverLead {
				t.Errorf("%q: %s is among the first three", c.q, p.HS6)
			}
			if len(p.Lines) == 0 {
				t.Errorf("%q: %s has no lines", c.q, p.HS6)
			}
		}
	}
	if res, _ := catalog.DealLookup(context.Background(), pool, "eu", "xyzzy", aliases, nil); res.By != "none" || len(res.Products) != 0 {
		t.Errorf("nonsense should find nothing: %+v", res)
	}
}

// The plan page reads the state and whether the business exports from the same single answer:
// both are in what the model already returns, so no second request is made for them.
func TestMockIntakeAnswerCarriesStateAndExports(t *testing.T) {
	answer := func(state, exports string) map[string]any {
		facts := `{"is_business":true,"understood":"Your business makes cotton T-shirts.","exports_already":"` + exports + `","sells":"goods","state":"` + state + `","products":[]}`
		calls := 0
		h := Handlers{Lang: countingLang{fake{facts}, &calls}, Schemes: func(context.Context) ([]catalog.Scheme, error) { return cat, nil }}
		w := httptest.NewRecorder()
		h.Text(w, httptest.NewRequest(http.MethodPost, "/v1/intake", strings.NewReader(`{"text":"we make cotton t-shirts","reply":"en"}`)))
		if w.Code != http.StatusOK {
			t.Fatalf("status %d: %s", w.Code, w.Body)
		}
		if calls != 1 {
			t.Errorf("the model was asked %d times, want once", calls)
		}
		var out map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	for _, c := range []struct{ state, exports, wantState, wantExports, wantJourney string }{
		{"Tamil Nadu", "no", "TN", "no", "explore"},
		{"TN", "yes", "TN", "yes", "grow"},
		{"Atlantis", "unknown", "", "unknown", "explore"},
		{"", "maybe", "", "unknown", "explore"},
	} {
		out := answer(c.state, c.exports)
		if out["state"] != c.wantState || out["exports_already"] != c.wantExports || out["journey"] != c.wantJourney || out["is_business"] != true {
			t.Errorf("state %q, exports %q: got state=%v exports_already=%v journey=%v", c.state, c.exports, out["state"], out["exports_already"], out["journey"])
		}
	}
}

// countingLang counts the requests made to the chat model.
type countingLang struct {
	fake
	calls *int
}

func (c countingLang) ChatJSON(ctx context.Context, m string, msgs []sarvam.Message, name string, sch json.RawMessage, n int, out any) error {
	*c.calls++
	return c.fake.ChatJSON(ctx, m, msgs, name, sch, n, out)
}
