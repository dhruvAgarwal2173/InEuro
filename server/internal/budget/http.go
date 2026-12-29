package budget

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
)

// Status is the HTTP status of a budget refusal. It is 402 so that the website can tell it
// from the rate limit (429, "wait a minute") and from a failing language service (502).
const Status = http.StatusPaymentRequired

// Refusal is the body of a budget refusal: {"error": {...}}.
type Refusal struct {
	Code    string  `json:"code"`     // always "budget_exhausted"
	Scope   string  `json:"scope"`    // "visitor", "address" or "site"
	Message string  `json:"message"`  // plain English, safe to show as it is
	RetryAt *string `json:"retry_at"` // RFC 3339 time the cap starts again (next midnight in India); null for "visitor"
}

var messages = map[string]string{
	"visitor": "This browser has used up its free allowance for voice, sentence search, translation and read-aloud. Typing a product name still works.",
	"address": "Your network has used up today's free allowance for voice, sentence search, translation and read-aloud. Typing a product name still works. The allowance starts again tomorrow.",
	"site":    "The site has used up today's free allowance for voice, sentence search, translation and read-aloud. Typing a product name still works. The allowance starts again tomorrow.",
}

// Refuse answers a request with the budget refusal if err is one, and reports whether it did.
func Refuse(w http.ResponseWriter, err error) bool {
	var ex *Exhausted
	if !errors.As(err, &ex) {
		return false
	}
	body := Refusal{Code: "budget_exhausted", Scope: ex.Scope, Message: messages[ex.Scope]}
	if !ex.RetryAt.IsZero() {
		at := ex.RetryAt.UTC().Format(time.RFC3339)
		body.RetryAt = &at
		if secs := int(time.Until(ex.RetryAt).Seconds()); secs > 0 {
			w.Header().Set("Retry-After", strconv.Itoa(secs))
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(Status)
	json.NewEncoder(w).Encode(map[string]Refusal{"error": body})
	return true
}

// Guard wraps a route that always spends credits. who identifies the visitor (and may set
// their cookie). A request is refused before it starts when a cap is already reached;
// otherwise it runs with a meter, and what it used is written to the ledger when it ends.
func (b *Budget) Guard(route string, who func(http.ResponseWriter, *http.Request) Who) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			id := who(w, r)
			if err := b.Admit(r.Context(), id); err != nil {
				if !Refuse(w, err) {
					http.Error(w, "unavailable", http.StatusServiceUnavailable)
				}
				return
			}
			m := b.Open(id, route)
			defer m.Close()
			next.ServeHTTP(w, r.WithContext(With(r.Context(), m)))
		})
	}
}

// Count wraps a route that is free except in a rare case (the product lookup, whose last resort
// is a paid search by meaning). It never refuses the request: when a cap is reached, only the
// paid step inside is skipped.
func (b *Budget) Count(route string, who func(*http.Request) Who) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			m := b.Open(who(r), route)
			defer m.Close()
			next.ServeHTTP(w, r.WithContext(With(r.Context(), m)))
		})
	}
}

// AdminRoutes adds GET /admin/budget: the caps, the prices and today's totals. Nobody is named.
func (b *Budget) AdminRoutes(r chi.Router) {
	r.Get("/budget", func(w http.ResponseWriter, req *http.Request) {
		lim, vals := b.Limits(req.Context()), b.settings(req.Context())
		out := map[string]any{
			"caps_in_credits": map[string]int64{KeyVisitor: lim.Visitor / Micro, KeyAddressDay: lim.AddressDay / Micro, KeySiteDay: lim.SiteDay / Micro},
			"prices_in_thousandths_of_a_credit": map[string]int{
				keySTT: vals[keySTT], keyChatIn: vals[keyChatIn], keyChatOut: vals[keyChatOut], keyTranslate: vals[keyTranslate], keyTTS: vals[keyTTS], keyEmbed: vals[keyEmbed],
			},
			"day_resets_at": b.midnight().UTC().Format(time.RFC3339),
		}
		if l, ok := b.store.(Ledger); ok {
			day := req.URL.Query().Get("day")
			if _, err := time.Parse("2006-01-02", day); err != nil {
				day = b.Today()
			}
			sum, err := l.Day(req.Context(), day, lim.Visitor)
			if err != nil {
				slog.Error("admin: budget summary failed")
				http.Error(w, "unavailable", http.StatusServiceUnavailable)
				return
			}
			out["spent"] = sum
			if lim.SiteDay > 0 {
				out["site_credits_left_today"] = credits(max(lim.SiteDay-sum.micro, 0))
			}
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(out)
	})
}
