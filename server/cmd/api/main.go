// Command api is the only public service. It reads the catalogue, receives anonymous
// usage events and serves the reviewer's admin endpoints.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sarvam-hackathon26/server/internal/settings"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"sarvam-hackathon26/server/internal/admin"
	"sarvam-hackathon26/server/internal/catalog"
	"sarvam-hackathon26/server/internal/events"
	"sarvam-hackathon26/server/internal/iec"
	"sarvam-hackathon26/server/internal/intake"
	"sarvam-hackathon26/server/internal/plan"
	"sarvam-hackathon26/server/internal/platform"
	"sarvam-hackathon26/server/internal/sarvam"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := platform.Connect(ctx, platform.MustEnv("API_DATABASE_URL"))
	if err != nil {
		slog.Error("startup failed", "err", err)
		os.Exit(1)
	}
	defer pool.Close()
	adminToken := platform.MustEnv("ADMIN_TOKEN")
	origins := strings.Split(platform.Env("ALLOWED_ORIGINS", ""), ",")

	r := chi.NewRouter()
	r.Use(middleware.Recoverer)
	r.Use(secureHeaders)
	r.Use(cors(origins))

	appSettings := settings.New(pool)
	r.Get("/healthz", func(w http.ResponseWriter, req *http.Request) {
		if err := pool.Ping(req.Context()); err != nil {
			http.Error(w, "database unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Write([]byte("ok\n"))
	})

	r.Get("/v1/schemes", func(w http.ResponseWriter, req *http.Request) {
		list, err := catalog.List(req.Context(), pool)
		if err != nil {
			slog.Error("list schemes", "err", err)
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		writeJSON(w, map[string]any{"schemes": list})
	})
	r.Get("/v1/schemes/{slug}", func(w http.ResponseWriter, req *http.Request) {
		s, err := catalog.Get(req.Context(), pool, chi.URLParam(req, "slug"))
		if err != nil {
			slog.Error("get scheme", "err", err)
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		if s == nil {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		writeJSON(w, s)
	})

	// Typed or spoken descriptions. Each call costs money at the language service, so the limit is tight.
	// The catalogue changes only when the ingest job runs, so the scheme list is read once a minute
	// and shared, instead of loading and parsing every scheme's full text on each request.
	var schemes struct {
		sync.Mutex
		list []catalog.Scheme
		at   time.Time
	}
	in := intake.Handlers{Schemes: func(ctx context.Context) ([]catalog.Scheme, error) {
		schemes.Lock()
		defer schemes.Unlock()
		if schemes.list != nil && time.Since(schemes.at) < time.Minute {
			return schemes.list, nil
		}
		list, err := catalog.List(ctx, pool)
		if err != nil {
			return nil, err
		}
		schemes.list, schemes.at = list, time.Now()
		return list, nil
	}}
	// Trade names ("diya", "achar") and where the tariff puts them: read once a minute, like the schemes.
	// ALIAS_REVIEW=require uses only entries a person has checked; anything else uses the whole list.
	var names struct {
		sync.Mutex
		list []catalog.Alias
		at   time.Time
	}
	aliases := func(ctx context.Context) []catalog.Alias {
		names.Lock()
		defer names.Unlock()
		if names.at.IsZero() || time.Since(names.at) > time.Minute {
			list, err := catalog.LoadAliases(ctx, pool, os.Getenv("ALIAS_REVIEW") == "require")
			if err != nil {
				slog.Warn("trade names not loaded; search goes on without them", "err", err)
			} else {
				names.list = list
			}
			names.at = time.Now()
		}
		return names.list
	}
	in.Find = func(ctx context.Context, query []float32, phrase string) ([]catalog.ProductLine, error) {
		lines, err := catalog.SearchProducts(ctx, pool, query, phrase, 12, 10)
		if err != nil {
			return nil, err
		}
		if targets := catalog.AliasTargets(aliases(ctx), phrase); len(targets) > 0 {
			named, err := catalog.AliasLines(ctx, pool, query, targets, 6)
			if err != nil {
				slog.Warn("trade-name lookup failed; search goes on without it", "err", err)
			}
			lines = append(lines, named...)
		}
		return lines, nil
	}
	in.Named = func(ctx context.Context, query []float32, text string) ([]catalog.ProductLine, error) {
		return catalog.AliasLines(ctx, pool, query, catalog.AliasTargets(aliases(ctx), text), 6)
	}
	// A business whose own product gains from a trade deal is told so in the first answer.
	// Only deals whose tariff schedule is loaded (make deal-tariff) can answer; today that is the EU deal.
	in.Gains = func(ctx context.Context, products []intake.Product) []catalog.DealGain {
		var out []catalog.DealGain
		deals := []string{"eu"}
		// every line shown, the owner's own and the related ones, says what the deal does to it
		for _, p := range products {
			for i := range p.Lines {
				for _, deal := range deals {
					if g, err := catalog.DealGainFor(ctx, pool, deal, []string{p.Lines[i].Code}); err == nil && g != nil {
						p.Lines[i].Deals = append(p.Lines[i].Deals, *g)
					}
				}
			}
		}
		for _, p := range products {
			if p.Kind != "own" {
				continue
			}
			codes := make([]string, len(p.Lines))
			for i, l := range p.Lines {
				codes[i] = l.Code
			}
			for _, deal := range deals {
				g, err := catalog.DealGainFor(ctx, pool, deal, codes)
				if err != nil {
					slog.Error("intake: deal gain", "err", err)
					continue
				}
				if g != nil {
					g.Product = p.Name
					out = append(out, *g)
				}
			}
		}
		return out
	}
	if key := os.Getenv("SARVAM_API_KEY"); key != "" {
		in.Lang = sarvam.New(key)
	} else {
		slog.Warn("SARVAM_API_KEY is not set: the intake endpoints will answer 503")
	}
	r.With(rateLimit(20, time.Minute)).Post("/v1/intake", in.Text)
	r.With(rateLimit(20, time.Minute)).Post("/v1/intake/voice", in.Voice)
	r.With(rateLimit(20, time.Minute)).Post("/v1/intake/translate", in.Translate)
	r.With(rateLimit(20, time.Minute)).Post("/v1/intake/speak", in.Speak)

	r.With(rateLimit(120, time.Minute)).Post("/e", events.Handler(pool))
	// what the website needs to know about how to behave; nothing private is ever put here
	r.Get("/v1/settings", func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=30")
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(appSettings.Values(req.Context()))
	})
	// What a trade deal does to a product's duty abroad: the lookup on the "which products gain" page.
	// It searches the way the main search does; the paid meaning-search is used only when words and trade names find nothing.
	// With words=1 the paid meaning-search is never used, whether or not a key is set: the home page's
	// product picker asks on every few letters typed.
	var embed func(context.Context, string) ([]float32, error)
	if in.Lang != nil {
		embed = func(ctx context.Context, phrase string) ([]float32, error) {
			return intake.EmbedPhrase(ctx, in.Lang, phrase)
		}
	}
	r.With(rateLimit(60, time.Minute)).Get("/v1/deals/{deal}/lookup", dealLookup(pool, aliases, embed))
	// The plan page: what the EU deal does for the business's products, its next steps, the schemes
	// that fit and who to call. Read from stored data by fixed rules; no model is called.
	r.With(rateLimit(60, time.Minute)).Method(http.MethodPost, "/v1/plan", plan.Handler{DB: pool, Schemes: in.Schemes})
	// "Check your IEC": a lookup on DGFT for the visitor. Each call reaches a government website,
	// so the limit is tight. With the two API Setu values in .env the official API is used instead.
	r.With(rateLimit(12, time.Minute)).Mount("/v1/iec", http.StripPrefix("/v1/iec", iec.New(os.Getenv("APISETU_API_KEY"), os.Getenv("APISETU_CLIENT_ID")).Handler()))
	r.Mount("/admin", admin.Routes(pool, adminToken, appSettings))

	srv := &http.Server{
		Addr:              ":" + platform.Env("PORT", "8080"),
		Handler:           r,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		srv.Shutdown(shutdown)
	}()
	slog.Info("api listening", "addr", srv.Addr)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		slog.Error("server stopped", "err", err)
		os.Exit(1)
	}
}

// dealLookup answers the lookup box: the products a visitor means and what the deal does to each.
// embed is the paid meaning-search, nil without a language-service key; words=1 switches it off.
func dealLookup(db catalog.DB, aliases func(context.Context) []catalog.Alias, embed func(context.Context, string) ([]float32, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		q := req.URL.Query().Get("q")
		if len(q) > 80 {
			q = q[:80]
		}
		byMeaning := embed
		if req.URL.Query().Get("words") == "1" {
			byMeaning = nil
		}
		res, err := catalog.DealLookup(req.Context(), db, chi.URLParam(req, "deal"), q, aliases(req.Context()), byMeaning)
		if err != nil {
			slog.Error("deal lookup", "err", err) // the error carries no user text
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "public, max-age=300")
		json.NewEncoder(w).Encode(res)
	}
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func secureHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		h.Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

// cors allows only the listed web origins to read API responses from a browser.
func cors(allowed []string) func(http.Handler) http.Handler {
	ok := map[string]bool{}
	for _, o := range allowed {
		if o = strings.TrimSpace(o); o != "" {
			ok[o] = true
		}
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if origin := r.Header.Get("Origin"); ok[origin] {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Add("Vary", "Origin")
				if r.Method == http.MethodOptions {
					w.Header().Set("Access-Control-Allow-Methods", "GET, POST")
					w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
					w.WriteHeader(http.StatusNoContent)
					return
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

// rateLimit caps requests per client address in a fixed window. The address is held in
// memory for the window only and never stored. Behind a proxy or CDN this must read the
// forwarded address instead of RemoteAddr.
func rateLimit(max int, window time.Duration) func(http.Handler) http.Handler {
	type bucket struct {
		n     int
		start time.Time
	}
	var mu sync.Mutex
	seen := map[string]*bucket{}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			host, _, _ := net.SplitHostPort(r.RemoteAddr)
			now := time.Now()
			mu.Lock()
			if len(seen) > 50_000 { // bound memory under abuse
				seen = map[string]*bucket{}
			}
			b := seen[host]
			if b == nil || now.Sub(b.start) > window {
				b = &bucket{start: now}
				seen[host] = b
			}
			b.n++
			over := b.n > max
			mu.Unlock()
			if over {
				http.Error(w, "too many requests", http.StatusTooManyRequests)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
