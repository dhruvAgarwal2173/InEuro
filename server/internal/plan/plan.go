// Package plan answers POST /v1/plan: for a business's stage, products and state, the facts its
// plan page shows. Everything is read from stored data by fixed rules. No model and no language
// service is called here, and nothing in the answer is prose: the website has the sentences.
package plan

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"regexp"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"sarvam-hackathon26/server/internal/catalog"
	"sarvam-hackathon26/server/internal/intake"
)

const (
	deal       = "eu" // the only deal with a loaded tariff schedule
	maxCodes   = 6
	maxActions = 3
	maxHelp    = 3
	maxNotices = 5
	// how far back an export-policy notice is still shown with a plan
	noticeMonths = 12
	maxBody      = 4 << 10
)

// Request is what the plan page knows about the business.
type Request struct {
	Stage string   `json:"stage"` // exporting | not_exporting | no_business
	Codes []string `json:"codes"` // six-digit products or eight-digit Indian tariff lines
	State string   `json:"state"` // "" or a two-letter code
	Lang  string   `json:"lang"`  // accepted and not used: nothing in the answer is prose
}

type Response struct {
	AsOf     string           `json:"as_of"`
	Deal     catalog.DealHead `json:"deal"`
	Products []Product        `json:"products"`
	Insights []Insight        `json:"insights"`
	Actions  []Action         `json:"actions"`
	Schemes  []Scheme         `json:"schemes"`
	Help     []Help           `json:"help"`
	Caveats  []string         `json:"caveats"`
	// What the products need before export, beyond the IEC, and the official notices that
	// changed their export policy in the last year. Ids and official titles only.
	Licences []Licence `json:"licences"`
	Notices  []Notice  `json:"notices"`
	// what is known about the export of each product, reconciled into one position (catalog.export_position).
	// A product with nothing known is left out. The page reads this, not `notices` or the policy rows of `licences`:
	// those stay for pages built before it.
	Export []Export `json:"export"`
}

// Licence is a row of the licences catalogue by its id; the wording is in the exported licences.json.
type Licence struct {
	ID   string   `json:"id"`
	Need string   `json:"need"` // law | benefits | buyer | policy
	HS6  []string `json:"hs6"`  // the products of the plan it is for
	// The products of which it is for some kinds only: the licence is stated for narrower tariff
	// lines than the product, and not for all of them.
	Some []string `json:"some,omitempty"`
}

// Export is the reconciled position of one of the plan's products.
type Export struct {
	HS6     string               `json:"hs6"`
	Status  string               `json:"status"` // free | free_with_conditions | restricted | prohibited | varies | ""
	Facts   []catalog.ExportFact `json:"facts"`
	Pending []catalog.ExportFact `json:"pending"`
}

// Notice is an official notice about the export policy of the plan's products, as published.
type Notice struct {
	Number string   `json:"number"`
	Date   string   `json:"date"`
	Title  string   `json:"title"`
	URL    string   `json:"url"`
	HS6    []string `json:"hs6"`
	// What the notice decided, where it has been read by hand: the policy of the goods after it
	// (free | free_with_conditions | restricted | prohibited | mixed | other) and one or two plain
	// sentences. Left out when nobody has read the notice yet.
	Status string `json:"status,omitempty"`
	Says   string `json:"says,omitempty"`
}

type Product struct {
	Code    string `json:"code"` // the first code sent for this product
	HS6     string `json:"hs6"`
	Name    string `json:"name"`    // the six-digit product in plain words, "" when unknown
	Heading string `json:"heading"` // the four-digit group it belongs to
}

// Insight is what the market buys of one product and what the deal does to its duty.
type Insight struct {
	ID     string       `json:"id"` // "<deal>:<hs6>"
	Deal   string       `json:"deal"`
	HS6    string       `json:"hs6"`
	Market *Market      `json:"market"` // null when there are no trade figures
	Duty   catalog.Duty `json:"duty"`
}

type Market struct {
	FromAll   int64   `json:"from_all"`
	FromIndia int64   `json:"from_india"`
	SharePct  float64 `json:"share_pct"` // India's share, to one decimal
	Year      int     `json:"year"`
	Currency  string  `json:"currency"`
	ReadOn    string  `json:"read_on"`
}

// Action is a step by its id; the wording is in the exported actions.json.
type Action struct {
	ID     string `json:"id"`
	Scheme string `json:"scheme,omitempty"`  // the scheme the step depends on
	EndsOn string `json:"ends_on,omitempty"` // that scheme's last day, when it has one
}

type Scheme struct {
	Slug       string  `json:"slug"`
	Status     string  `json:"status"`
	ValidTo    *string `json:"valid_to"`
	ForProduct bool    `json:"for_product"`
}

// Help is one official helpdesk, with the schemes it answers for.
type Help struct {
	Name    string   `json:"name"`
	Phone   string   `json:"phone"`
	Email   string   `json:"email"`
	Schemes []string `json:"schemes"`
}

var (
	reCode = regexp.MustCompile(`^([0-9]{6}|[0-9]{8})$`)
	// India has one time zone and no summer time, so "today" needs no time zone database.
	india = time.FixedZone("IST", 5*3600+1800)
)

// Check says what is wrong with a request, in the words the API answers with, or "".
func (r Request) Check() string {
	switch r.Stage {
	case "exporting", "not_exporting", "no_business":
	default:
		return "bad stage"
	}
	if r.Stage != "no_business" {
		if len(r.Codes) == 0 || len(r.Codes) > maxCodes {
			return "bad codes"
		}
		for _, c := range r.Codes {
			if !reCode.MatchString(c) {
				return "bad codes"
			}
		}
	}
	if r.State != "" && !intake.KnownState(r.State) {
		return "bad state"
	}
	return ""
}

// Stored is everything a plan is built from, as read from the database.
type Stored struct {
	Deal          catalog.DealHead
	TradeReadOn   string                        // the newest day the deal's trade figures were read
	Schemes       []catalog.Scheme              // every scheme
	Actions       []catalog.Action              // every step, in file order
	Lines         []catalog.ProductLine         // India's tariff lines under the request's codes
	DealLines     map[string][]catalog.DealLine // the deal's lines, by six digits
	Trade         map[string]catalog.Trade      // newest trade figures, by six digits
	Names         map[string]string             // four and six-digit product names
	Licences      []catalog.LicenceHit          // what the request's codes need, in file order
	Notices       []catalog.PolicyNotice        // export-policy notices about the request's codes, newest first
	Authorisation string                        // the id of the catalogue row for DGFT's export authorisation, "" when there is none
	Export        []catalog.ExportPosition      // the reconciled position of each of the request's codes that has one
}

// Build puts a plan together from stored data by fixed rules. req must have passed Check.
// today is the date in India; it decides which schemes are still current.
func Build(req Request, s Stored, today time.Time) Response {
	res := Response{AsOf: asOf(s), Deal: s.Deal, Products: []Product{}, Insights: []Insight{}, Actions: []Action{}, Schemes: []Scheme{}, Help: []Help{}, Caveats: []string{}, Licences: []Licence{}, Notices: []Notice{}, Export: []Export{}}
	if req.Stage == "no_business" {
		return res
	}
	for _, h := range s.Licences {
		i := len(res.Licences) - 1
		if i < 0 || res.Licences[i].ID != h.ID {
			res.Licences = append(res.Licences, Licence{ID: h.ID, Need: h.Need})
			i++
		}
		if hs6 := h.Code[:6]; !has(res.Licences[i].HS6, hs6) {
			res.Licences[i].HS6 = append(res.Licences[i].HS6, hs6)
			if h.Some {
				res.Licences[i].Some = append(res.Licences[i].Some, hs6)
			}
		}
	}
	// Goods whose export is restricted need DGFT's export authorisation: the catalogue row that says
	// how to get one joins the list, for the whole product or for the kinds a fact restricts.
	permit := Licence{ID: s.Authorisation, Need: "law", HS6: []string{}}
	placed := map[string]bool{} // one position for each product, as there is one product for each six digits
	for _, p := range s.Export {
		if hs6 := p.Code[:6]; !placed[hs6] {
			placed[hs6] = true
			res.Export = append(res.Export, Export{HS6: hs6, Status: p.Status, Facts: p.Facts, Pending: p.Pending})
			if some := slices.ContainsFunc(p.Facts, func(f catalog.ExportFact) bool { return f.Status == "restricted" }); p.Status == "restricted" || some {
				permit.HS6 = append(permit.HS6, hs6)
				if p.Status != "restricted" {
					permit.Some = append(permit.Some, hs6)
				}
			}
		}
	}
	if permit.ID != "" && len(permit.HS6) > 0 {
		res.Licences = append([]Licence{permit}, res.Licences...)
	}
	for _, n := range s.Notices {
		i := len(res.Notices) - 1
		if i < 0 || res.Notices[i].Number != n.Number || res.Notices[i].Date != n.Date || res.Notices[i].Title != n.Title {
			if len(res.Notices) == maxNotices {
				break
			}
			res.Notices = append(res.Notices, Notice{Number: n.Number, Date: n.Date, Title: n.Title, URL: n.URL, Status: n.Status, Says: n.Says})
			i++
		}
		if hs6 := n.Code[:6]; !has(res.Notices[i].HS6, hs6) {
			res.Notices[i].HS6 = append(res.Notices[i].HS6, hs6)
		}
	}
	seen := map[string]bool{}
	for _, code := range req.Codes {
		hs6 := code[:6]
		if seen[hs6] {
			continue
		}
		seen[hs6] = true
		res.Products = append(res.Products, Product{Code: code, HS6: hs6, Name: s.Names[hs6], Heading: s.Names[hs6[:4]]})
		in := Insight{ID: s.Deal.ID + ":" + hs6, Deal: s.Deal.ID, HS6: hs6, Duty: catalog.DutyOf(s.DealLines[hs6])}
		if t, ok := s.Trade[hs6]; ok && t.FromAll > 0 {
			in.Market = &Market{FromAll: t.FromAll, FromIndia: t.FromIndia, SharePct: math.Round(1000*float64(t.FromIndia)/float64(t.FromAll)) / 10,
				Year: t.Year, Currency: "EUR", ReadOn: t.ReadOn}
		}
		res.Insights = append(res.Insights, in)
	}

	// Schemes: the stored matching rules, over the schemes that have not ended.
	day := today.In(india).Format("2006-01-02")
	var current []catalog.Scheme
	bySlug := map[string]catalog.Scheme{}
	for _, sc := range s.Schemes {
		if sc.Status == "expired" || (sc.ValidTo != nil && *sc.ValidTo != "" && *sc.ValidTo < day) {
			continue
		}
		current = append(current, sc)
		bySlug[sc.Slug] = sc
	}
	exports := "no"
	if req.Stage == "exporting" {
		exports = "yes"
	}
	facts := intake.Facts{Sells: "goods", Exports: exports, State: req.State, HasGoods: true}
	own := []intake.Product{{Kind: "own", Lines: s.Lines}}
	for _, sc := range intake.ChooseSchemes(current, facts, own) {
		res.Schemes = append(res.Schemes, Scheme{Slug: sc.Slug, Status: sc.Status, ValidTo: bySlug[sc.Slug].ValidTo, ForProduct: sc.ForProduct})
	}

	// Steps: the first three of the stage that apply. One tied to a scheme applies while that scheme fits.
	fits := map[string]bool{}
	for _, sc := range intake.FitSchemes(current, facts, own) {
		fits[sc.Slug] = true
	}
	for _, a := range s.Actions {
		if len(res.Actions) == maxActions {
			break
		}
		if !has(a.Stages, req.Stage) || (a.Scheme != "" && !fits[a.Scheme]) {
			continue
		}
		step := Action{ID: a.ID, Scheme: a.Scheme}
		if v := bySlug[a.Scheme].ValidTo; a.Scheme != "" && v != nil {
			step.EndsOn = *v
		}
		res.Actions = append(res.Actions, step)
	}

	// Who can help: the helpdesks of the schemes shown, each one once.
	at := map[string]int{}
	for _, sc := range res.Schemes {
		c := bySlug[sc.Slug].Contact
		if c == nil || (c.Phone == "" && c.Email == "") {
			continue
		}
		key := c.Phone + "\x00" + c.Email
		if i, ok := at[key]; ok {
			res.Help[i].Schemes = append(res.Help[i].Schemes, sc.Slug)
		} else if len(res.Help) < maxHelp {
			at[key] = len(res.Help)
			res.Help = append(res.Help, Help{Name: c.Name, Phone: c.Phone, Email: c.Email, Schemes: []string{sc.Slug}})
		}
	}

	// "The catch": which warnings fit what the deal does to the first product.
	if len(res.Insights) > 0 {
		switch res.Insights[0].Duty.Outcome {
		case "free_now", "staged", "partial", "quota":
			if s.Deal.Status == "signed" {
				res.Caveats = append(res.Caveats, "not_in_force")
			}
			res.Caveats = append(res.Caveats, "normal_rate", "rivals_zero", "not_an_order")
		default:
			res.Caveats = append(res.Caveats, "figures_only")
		}
	}
	return res
}

// asOf is the day the deal's facts were last checked, or else the day its trade figures were read.
func asOf(s Stored) string {
	if t, err := time.Parse("2 Jan 2006", s.Deal.Checked); err == nil {
		return t.Format("2006-01-02")
	}
	return s.TradeReadOn
}

func has(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// Handler serves POST /v1/plan.
type Handler struct {
	DB      catalog.DB
	Schemes func(ctx context.Context) ([]catalog.Scheme, error) // the scheme list; the API shares one cached copy
	Now     func() time.Time                                    // nil means the clock
}

func (h Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var req Request
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if problem := req.Check(); problem != "" {
		http.Error(w, problem, http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	now := time.Now
	if h.Now != nil {
		now = h.Now
	}
	stored, err := h.load(ctx, req, now())
	if err != nil {
		slog.Error("plan: read", "err", err) // the error carries no user text
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(Build(req, stored, now()))
}

func (h Handler) load(ctx context.Context, req Request, today time.Time) (Stored, error) {
	var s Stored
	head, err := catalog.DealHeader(ctx, h.DB, deal)
	if err != nil {
		return s, err
	}
	if head == nil {
		return s, errors.New("deal " + deal + " is not loaded")
	}
	s.Deal = *head
	if s.TradeReadOn, err = catalog.TradeReadOn(ctx, h.DB, deal); err != nil {
		return s, err
	}
	if req.Stage == "no_business" {
		return s, nil
	}
	var hs6, names []string
	for _, c := range req.Codes {
		hs6 = append(hs6, c[:6])
		names = append(names, c[:6], c[:4])
	}
	if s.Schemes, err = h.Schemes(ctx); err != nil {
		return s, err
	}
	if s.Actions, err = catalog.Actions(ctx, h.DB); err != nil {
		return s, err
	}
	if s.Lines, err = catalog.LinesUnder(ctx, h.DB, req.Codes); err != nil {
		return s, err
	}
	if s.DealLines, err = catalog.DealLines(ctx, h.DB, deal, hs6); err != nil {
		return s, err
	}
	if s.Trade, err = catalog.NewestTrade(ctx, h.DB, deal, hs6); err != nil {
		return s, err
	}
	if s.Names, err = catalog.HeadingNames(ctx, h.DB, names); err != nil {
		return s, err
	}
	if s.Licences, err = catalog.LicencesFor(ctx, h.DB, req.Codes); err != nil {
		return s, err
	}
	since := today.In(india).AddDate(0, -noticeMonths, 0).Format("2006-01-02")
	if s.Notices, err = catalog.NoticesFor(ctx, h.DB, req.Codes, since); err != nil {
		return s, err
	}
	if s.Export, err = catalog.ExportPositions(ctx, h.DB, positionCodes(req.Codes), since); err != nil {
		return s, err
	}
	// no such row in the catalogue: no step, and "" is not an error
	if err = h.DB.QueryRow(ctx, `SELECT id FROM catalog.licence WHERE content->>'when' = 'restricted' ORDER BY position LIMIT 1`).Scan(&s.Authorisation); errors.Is(err, pgx.ErrNoRows) {
		err = nil
	}
	return s, err
}

// positionCodes is the code to read the export position of each product by. A product asked
// about through one code is read by that code. One asked about through several (two of its
// eight-digit lines, or a line and the six digits) is read by its six digits: that position
// already weighs every kind of it, and says which kinds each fact is about.
func positionCodes(codes []string) []string {
	asked := map[string]string{}
	var out []string
	for _, c := range codes {
		hs6 := c[:6]
		switch first, ok := asked[hs6]; {
		case !ok:
			asked[hs6] = c
			out = append(out, c)
		case first != c && first != hs6:
			asked[hs6] = hs6
			out[slices.Index(out, first)] = hs6
		}
	}
	return out
}
