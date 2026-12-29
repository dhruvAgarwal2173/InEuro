package budget

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"sarvam-hackathon26/server/internal/sarvam"
)

// memStore is the ledger kept in memory.
type memStore struct {
	mu   sync.Mutex
	rows []Entry
	down bool
}

func (s *memStore) Spent(_ context.Context, visitor, addrKey, day string) (v, a, site int64, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.down {
		return 0, 0, 0, errors.New("down")
	}
	for _, e := range s.rows {
		if visitor != "" && e.Visitor == visitor {
			v += e.Micro
		}
		if e.Day == day {
			site += e.Micro
			if e.AddrKey == addrKey {
				a += e.Micro
			}
		}
	}
	return
}

func (s *memStore) Add(_ context.Context, e Entry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.down {
		return errors.New("down")
	}
	s.rows = append(s.rows, e)
	return nil
}

func (s *memStore) total() (n int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, e := range s.rows {
		n += e.Micro
	}
	return
}

// caps makes a budget with the given caps in credits (visitor, address a day, site a day) and the default prices.
func caps(store Store, visitor, address, site int) *Budget {
	vals := defaults()
	vals[KeyVisitor], vals[KeyAddressDay], vals[KeySiteDay] = visitor, address, site
	return New(store, func(context.Context) map[string]int { return vals })
}

func person(id, addr string) Who {
	a := netip.MustParseAddr(addr)
	return Who{Visitor: id, Addr: a, AddrKey: a.String(), Device: "phone"}
}

// spend runs one request that uses `micro`, as the middleware does.
func spend(t *testing.T, b *Budget, w Who, micro int64) error {
	t.Helper()
	if err := b.Admit(context.Background(), w); err != nil {
		return err
	}
	m := b.Open(w, "speak")
	defer m.Close()
	if err := m.Reserve(context.Background(), micro); err != nil {
		return err
	}
	m.Settle(micro, micro)
	return nil
}

func scope(err error) string {
	var ex *Exhausted
	if errors.As(err, &ex) {
		return ex.Scope
	}
	if err != nil {
		return "error: " + err.Error()
	}
	return ""
}

func TestThePriceTable(t *testing.T) {
	p := pricesFrom(defaults())
	for name, c := range map[string]struct{ got, want int64 }{
		"a minute of speech is Rs 0.49":         {p.Speech(60), 490_000},
		"a 30 second clip":                      {p.Speech(30), 245_000},
		"1,000 characters translated is Rs 2":   {p.Translate(1000), 2 * Micro},
		"1,000 characters read aloud is Rs 3":   {p.Speak(1000), 3 * Micro},
		"a million tokens in is Rs 10":          {p.Chat(1_000_000, 0), 10 * Micro},
		"a million tokens out is Rs 25":         {p.Chat(0, 1_000_000), 25 * Micro},
		"a typical chat turn is about 4 paise":  {p.Chat(3000, 500), 42_500},
		"a million tokens embedded is Rs 2":     {p.Embed(1_000_000), 2 * Micro},
		"a short phrase embedded is not free":   {p.Embed(Tokens("search_query: cotton t-shirts")), 20},
		"the default visitor budget is 5":       {limitsFrom(defaults()).Visitor, 5 * Micro},
		"the address cap is ten times as loose": {limitsFrom(defaults()).AddressDay, 50 * Micro},
		"the site cap is 200 a day":             {limitsFrom(defaults()).SiteDay, 200 * Micro},
	} {
		if c.got != c.want {
			t.Errorf("%s: got %d micro-credits, want %d", name, c.got, c.want)
		}
	}
}

func TestAudioLengthIsNeverUnderestimated(t *testing.T) {
	// a WAV file says how long it is: 16 kHz, 16 bit, mono = 32,000 bytes a second
	wav := make([]byte, 44+32000*5)
	copy(wav, "RIFF")
	copy(wav[8:], "WAVEfmt ")
	wav[20] = 1                   // plain PCM
	wav[22] = 1                   // channels
	wav[24], wav[25] = 0x80, 0x3E // 16000 samples a second, little endian
	wav[34] = 16                  // bits a sample
	wav[28], wav[29] = 0x00, 0x7D // "bytes a second": 32000
	if got := AudioSeconds(wav, "audio/wav"); got != 5 {
		t.Errorf("5 second WAV read as %.2f s", got)
	}
	// the "bytes a second" field is not what a decoder plays by, so a made-up one changes nothing
	wav[28], wav[29], wav[30], wav[31] = 0xFF, 0xFF, 0xFF, 0xFF
	if got := AudioSeconds(wav, "audio/wav"); got != 5 {
		t.Errorf("a WAV that lies about its bytes a second was read as %.2f s, want 5", got)
	}
	// a WAV that says it holds compressed sound (here MP3) is not believed about its length,
	// nor is a sample rate no recorder uses: both are counted by size, like compressed audio
	wav[20] = 0x55
	if got := AudioSeconds(wav, "audio/wav"); got != 30 {
		t.Errorf("a WAV holding compressed sound was read as %.2f s, want 30", got)
	}
	wav[20] = 1
	wav[24], wav[25], wav[26], wav[27] = 0xFF, 0xFF, 0xFF, 0x7F
	if got := AudioSeconds(wav, "audio/wav"); got != 30 {
		t.Errorf("a WAV with an impossible sample rate was read as %.2f s, want 30", got)
	}
	// compressed audio is taken at the lowest bitrate a recorder uses, so a 10 s clip at 48 kbit/s counts as 20 s
	if got := AudioSeconds(make([]byte, 60_000), "audio/webm"); got != 20 {
		t.Errorf("60 kB of webm read as %.2f s, want 20", got)
	}
	if got := AudioSeconds(make([]byte, 3<<20), "audio/webm"); got != 30 {
		t.Errorf("a clip can not be longer than the service accepts: %.2f s", got)
	}
	if got := AudioSeconds(make([]byte, 1000), "audio/ogg"); got != 1 {
		t.Errorf("the shortest clip counts as one second: %.2f s", got)
	}
}

func TestCapsAreEnforcedMostSpecificFirst(t *testing.T) {
	store := &memStore{}
	b := caps(store, 5, 8, 12)
	asha, ravi, mina := person("asha", "203.0.113.7"), person("ravi", "203.0.113.7"), person("mina", "198.51.100.9")

	if err := spend(t, b, asha, 5*Micro); err != nil {
		t.Fatalf("the first five credits are allowed: %v", err)
	}
	if got := scope(spend(t, b, asha, 1)); got != "visitor" {
		t.Errorf("asha has used her five credits: got %q, want the visitor cap", got)
	}
	// ravi shares asha's address: 3 of its 8 are left
	if err := spend(t, b, ravi, 3*Micro); err != nil {
		t.Fatalf("ravi has his own budget: %v", err)
	}
	if got := scope(spend(t, b, ravi, 1)); got != "address" {
		t.Errorf("the address has used its eight: got %q, want the address cap", got)
	}
	// asha is past both her own cap and the address's: she is told about her own
	if got := scope(b.Admit(context.Background(), asha)); got != "visitor" {
		t.Errorf("the visitor's own cap is reported first: got %q", got)
	}
	// mina is on another network: 4 of the site's 12 are left
	if err := spend(t, b, mina, 4*Micro); err != nil {
		t.Fatalf("another address is not affected by the first: %v", err)
	}
	err := spend(t, b, person("new", "192.0.2.1"), 1)
	if got := scope(err); got != "site" {
		t.Errorf("the site has used its twelve: got %q, want the site cap", got)
	}
	var ex *Exhausted
	if errors.As(err, &ex); ex == nil || ex.RetryAt.IsZero() || time.Until(ex.RetryAt) > 24*time.Hour {
		t.Errorf("a daily cap says when it starts again: %+v", ex)
	}
	if store.total() != 12*Micro {
		t.Errorf("the ledger holds %d, want exactly the twelve credits allowed", store.total())
	}
}

func TestACallThatWouldPassACapIsNotMade(t *testing.T) {
	b := caps(&memStore{}, 5, 0, 0)
	w := person("asha", "203.0.113.7")
	if err := spend(t, b, w, 4*Micro); err != nil {
		t.Fatal(err)
	}
	// one credit is left: a request may start, but a 2.7 credit read-aloud may not be made
	if err := b.Admit(context.Background(), w); err != nil {
		t.Fatalf("a request may start while something is left: %v", err)
	}
	if got := scope(spend(t, b, w, 2_700_000)); got != "visitor" {
		t.Errorf("a call bigger than what is left: got %q, want refused", got)
	}
	if err := spend(t, b, w, 1*Micro); err != nil {
		t.Errorf("a call that fits exactly is allowed: %v", err)
	}
}

func TestZeroTurnsACapOff(t *testing.T) {
	store := &memStore{}
	b := caps(store, 0, 0, 0)
	w := person("asha", "203.0.113.7")
	for i := 0; i < 50; i++ {
		if err := spend(t, b, w, 10*Micro); err != nil {
			t.Fatalf("with every cap off nothing is refused: %v", err)
		}
	}
	if store.total() != 500*Micro {
		t.Errorf("spending is still written down with the caps off: %d", store.total())
	}
	// only the visitor cap off: the address cap still holds
	b = caps(&memStore{}, 0, 3, 0)
	if err := spend(t, b, w, 3*Micro); err != nil {
		t.Fatal(err)
	}
	if got := scope(spend(t, b, w, 1)); got != "address" {
		t.Errorf("got %q, want the address cap", got)
	}
}

// counting is a language service that counts how often it is really called.
type counting struct {
	calls atomic.Int64
	wait  chan struct{} // when set, Speak waits for it, so calls overlap
	fail  bool
}

func (c *counting) Transcribe(context.Context, []byte, string) (sarvam.Transcript, error) {
	c.calls.Add(1)
	return sarvam.Transcript{Text: "namaste", LanguageCode: "hi-IN"}, nil
}
func (c *counting) ChatJSON(_ context.Context, _ string, _ []sarvam.Message, _ string, _ json.RawMessage, _ int, out any) error {
	c.calls.Add(1)
	return json.Unmarshal([]byte(`{}`), out)
}
func (c *counting) Translate(_ context.Context, text, _, _ string) (string, string, error) {
	c.calls.Add(1)
	return text, "en-IN", nil
}
func (c *counting) Speak(context.Context, string, string) ([]byte, error) {
	c.calls.Add(1)
	if c.wait != nil {
		<-c.wait
	}
	if c.fail {
		return nil, errors.New("service down")
	}
	return []byte("mp3"), nil
}
func (c *counting) Embed(_ context.Context, in []string) ([][]float32, error) {
	c.calls.Add(1)
	return make([][]float32, len(in)), nil
}

// Two requests arrive together for the last credit. Exactly one reaches the language service.
func TestTwoRequestsRacingForTheLastCredit(t *testing.T) {
	for round := 0; round < 20; round++ {
		store := &memStore{}
		b := caps(store, 3, 0, 0) // 3 credits: one 900-character read-aloud (2.7) fits, two do not
		lang := &counting{wait: make(chan struct{})}
		metered := Metered{Lang: lang, Budget: b}
		w := person("asha", "203.0.113.7")
		text := strings.Repeat("क", 900)
		const racers = 8
		var wg sync.WaitGroup
		var refused atomic.Int64
		for i := 0; i < racers; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if err := b.Admit(context.Background(), w); err != nil {
					refused.Add(1)
					return
				}
				m := b.Open(w, "speak")
				defer m.Close()
				if _, err := metered.Speak(With(context.Background(), m), text, "hi-IN"); err != nil {
					refused.Add(1)
				}
			}()
		}
		// let every racer reach the service or be refused before any call returns
		for lang.calls.Load()+refused.Load() < racers {
			time.Sleep(time.Millisecond)
		}
		close(lang.wait)
		wg.Wait()
		if lang.calls.Load() != 1 || refused.Load() != racers-1 {
			t.Fatalf("round %d: %d calls reached the language service and %d were refused; want 1 and %d", round, lang.calls.Load(), refused.Load(), racers-1)
		}
		if store.total() != 2_700_000 {
			t.Fatalf("round %d: the ledger holds %d, want 2,700,000", round, store.total())
		}
		if len(b.pending) != 0 {
			t.Fatalf("round %d: holds were left behind: %v", round, b.pending)
		}
	}
}

func TestAFailedCallCostsNothing(t *testing.T) {
	store := &memStore{}
	b := caps(store, 5, 0, 0)
	w := person("asha", "203.0.113.7")
	m := b.Open(w, "speak")
	if _, err := (Metered{Lang: &counting{fail: true}, Budget: b}).Speak(With(context.Background(), m), "hello", "en-IN"); err == nil {
		t.Fatal("the call was meant to fail")
	}
	m.Close()
	if store.total() != 0 || len(store.rows) != 0 || len(b.pending) != 0 {
		t.Errorf("a failed call was charged or left a hold: ledger %d, holds %v", store.total(), b.pending)
	}
}

// hangUp is a language service whose caller goes away while each call runs.
type hangUp struct{ cancel context.CancelFunc }

func (h hangUp) gone(ctx context.Context) error { h.cancel(); <-ctx.Done(); return ctx.Err() }
func (h hangUp) Transcribe(ctx context.Context, _ []byte, _ string) (sarvam.Transcript, error) {
	return sarvam.Transcript{}, h.gone(ctx)
}
func (h hangUp) ChatJSON(ctx context.Context, _ string, _ []sarvam.Message, _ string, _ json.RawMessage, _ int, _ any) error {
	return h.gone(ctx)
}
func (h hangUp) Translate(ctx context.Context, _, _, _ string) (string, string, error) {
	return "", "", h.gone(ctx)
}
func (h hangUp) Speak(ctx context.Context, _, _ string) ([]byte, error) { return nil, h.gone(ctx) }
func (h hangUp) Embed(ctx context.Context, _ []string) ([][]float32, error) {
	return nil, h.gone(ctx)
}

// Sending a request and closing the connection must not be a way to spend for nothing: the
// service has been sent the work by then.
func TestACallTheVisitorHungUpOnIsStillCharged(t *testing.T) {
	p := pricesFrom(defaults())
	text := strings.Repeat("a", 900)
	for name, c := range map[string]struct {
		call func(Metered, context.Context) error
		want int64
	}{
		"speak": {func(l Metered, ctx context.Context) error { _, err := l.Speak(ctx, text, "hi-IN"); return err }, p.Speak(900)},
		"translate": {func(l Metered, ctx context.Context) error {
			_, _, err := l.Translate(ctx, text, "en-IN", "hi-IN")
			return err
		}, p.Translate(900)},
		"transcribe": {func(l Metered, ctx context.Context) error {
			_, err := l.Transcribe(ctx, make([]byte, 90_000), "audio/webm")
			return err
		}, p.Speech(30)},
		"embed": {func(l Metered, ctx context.Context) error { _, err := l.Embed(ctx, []string{text}); return err }, p.Embed(Tokens(text))},
		"chat": {func(l Metered, ctx context.Context) error {
			return l.ChatJSON(ctx, "m", []sarvam.Message{{Role: "user", Content: text}}, "s", json.RawMessage(`{}`), 4000, nil)
		}, p.Chat(Tokens(text)+4+Tokens(`{}`)+8, 2000)},
	} {
		store := &memStore{}
		b := caps(store, 5, 0, 0)
		m := b.Open(person("asha", "203.0.113.7"), name)
		ctx, cancel := context.WithCancel(With(context.Background(), m))
		err := c.call(Metered{Lang: hangUp{cancel}, Budget: b}, ctx)
		m.Close()
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("%s: the call was meant to be cut off: %v", name, err)
		}
		if store.total() != c.want || len(b.pending) != 0 {
			t.Errorf("%s: charged %d micro-credits for a call the visitor hung up on, want %d (holds left: %v)", name, store.total(), c.want, b.pending)
		}
	}
	// ...but a call that ran out of time is the service's fault, not the visitor's: not charged
	store := &memStore{}
	b := caps(store, 5, 0, 0)
	m := b.Open(person("asha", "203.0.113.7"), "speak")
	ctx, cancel := context.WithTimeout(With(context.Background(), m), time.Millisecond)
	defer cancel()
	if _, err := (Metered{Lang: hangUp{func() {}}, Budget: b}).Speak(ctx, text, "hi-IN"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("the call was meant to time out: %v", err)
	}
	m.Close()
	if store.total() != 0 || len(b.pending) != 0 {
		t.Errorf("a call that timed out was charged or left a hold: ledger %d, holds %v", store.total(), b.pending)
	}
}

func TestAPaidCallOutsideAMeteredRequestIsRefused(t *testing.T) {
	lang := &counting{}
	metered := Metered{Lang: lang, Budget: caps(&memStore{}, 5, 50, 200)}
	ctx := context.Background()
	_, e1 := metered.Transcribe(ctx, make([]byte, 5000), "audio/webm")
	_, _, e2 := metered.Translate(ctx, "hello", "en-IN", "hi-IN")
	_, e3 := metered.Speak(ctx, "hello", "hi-IN")
	_, e4 := metered.Embed(ctx, []string{"hello"})
	e5 := metered.ChatJSON(ctx, "m", nil, "x", nil, 100, &struct{}{})
	for i, err := range []error{e1, e2, e3, e4, e5} {
		if !errors.Is(err, ErrNoMeter) {
			t.Errorf("call %d: %v, want it refused", i+1, err)
		}
	}
	if lang.calls.Load() != 0 {
		t.Errorf("%d uncounted calls reached the language service", lang.calls.Load())
	}
}

func TestWithTheLedgerDownNothingPaidIsAllowed(t *testing.T) {
	store := &memStore{down: true}
	b := caps(store, 5, 50, 200)
	w := person("asha", "203.0.113.7")
	if err := b.Admit(context.Background(), w); !errors.Is(err, ErrUnavailable) {
		t.Errorf("got %v, want the request refused as unavailable", err)
	}
	h := b.Guard("speak", func(http.ResponseWriter, *http.Request) Who { return w })(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("the paid handler ran without a ledger")
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/intake/speak", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("status %d, want 503", rec.Code)
	}
}

// The chat model says how many tokens a call used; that is what is charged, not the estimate.
func TestChatIsChargedByTheTokensTheServiceReports(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"choices":[{"message":{"content":"{\"ok\":true}"},"finish_reason":"stop"}],"usage":{"prompt_tokens":3000,"completion_tokens":500}}`))
	}))
	defer srv.Close()
	store := &memStore{}
	b := caps(store, 5, 0, 0)
	m := b.Open(person("asha", "203.0.113.7"), "intake")
	var out struct{ OK bool }
	err := Metered{Lang: sarvam.New("test-key").WithBaseURL(srv.URL), Budget: b}.ChatJSON(With(context.Background(), m), "sarvam-105b",
		[]sarvam.Message{{Role: "user", Content: "we make brass lamps"}}, "match", json.RawMessage(`{}`), 4000, &out)
	if err != nil || !out.OK {
		t.Fatal(err, out)
	}
	m.Close()
	if store.total() != 42_500 { // 3000 x Rs 10/M + 500 x Rs 25/M
		t.Errorf("charged %d micro-credits, want 42,500", store.total())
	}
	// without a report (a stand-in service) the estimate is used and is not zero
	store2 := &memStore{}
	b2 := caps(store2, 5, 0, 0)
	m2 := b2.Open(person("asha", "203.0.113.7"), "intake")
	if err := (Metered{Lang: &counting{}, Budget: b2}).ChatJSON(With(context.Background(), m2), "m", []sarvam.Message{{Role: "user", Content: "hello"}}, "x", nil, 4000, &struct{}{}); err != nil {
		t.Fatal(err)
	}
	m2.Close()
	if store2.total() < 50_000 {
		t.Errorf("an unreported chat call was charged only %d", store2.total())
	}
}

func TestTheRefusalTheWebsiteSees(t *testing.T) {
	b := caps(&memStore{}, 1, 2, 0)
	asha, ravi := person("asha", "203.0.113.7"), person("ravi", "203.0.113.7")
	spend(t, b, asha, 1*Micro)
	spend(t, b, ravi, 1*Micro)
	ran := false
	ask := func(w Who) (*httptest.ResponseRecorder, map[string]map[string]any) {
		h := b.Guard("speak", func(http.ResponseWriter, *http.Request) Who { return w })(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { ran = true }))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/intake/speak", nil))
		var body map[string]map[string]any
		json.Unmarshal(rec.Body.Bytes(), &body)
		return rec, body
	}
	rec, body := ask(asha)
	e := body["error"]
	if rec.Code != 402 || rec.Header().Get("Content-Type") != "application/json" || e["code"] != "budget_exhausted" || e["scope"] != "visitor" || e["retry_at"] != nil {
		t.Errorf("visitor cap: %d %s", rec.Code, rec.Body)
	}
	if msg, _ := e["message"].(string); !strings.Contains(msg, "Typing a product name still works") {
		t.Errorf("the message must say what still works: %q", msg)
	}
	rec, body = ask(person("new", "203.0.113.7"))
	e = body["error"]
	at, _ := e["retry_at"].(string)
	if _, err := time.Parse(time.RFC3339, at); rec.Code != 402 || e["scope"] != "address" || err != nil || rec.Header().Get("Retry-After") == "" {
		t.Errorf("address cap: %d %s (Retry-After %q)", rec.Code, rec.Body, rec.Header().Get("Retry-After"))
	}
	if ran {
		t.Error("a refused request reached the paid handler")
	}
}

// The product lookup is free. When every cap is reached it still answers; only its paid step is skipped.
func TestAFreeRouteIsNeverBlocked(t *testing.T) {
	store := &memStore{}
	b := caps(store, 1, 1, 1)
	w := person("asha", "203.0.113.7")
	spend(t, b, w, 1*Micro)
	lang := &counting{}
	metered := Metered{Lang: lang, Budget: b}
	var embedErr error
	h := b.Count("lookup", func(*http.Request) Who { return Who{Addr: w.Addr, AddrKey: w.AddrKey} })(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		_, embedErr = metered.Embed(r.Context(), []string{"brass lamps"})
		rw.Write([]byte(`{"by":"words"}`))
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/deals/eu/lookup?q=brass+lamps", nil))
	if rec.Code != 200 || rec.Body.String() != `{"by":"words"}` {
		t.Errorf("the lookup was blocked: %d %s", rec.Code, rec.Body)
	}
	if scope(embedErr) != "site" && scope(embedErr) != "address" {
		t.Errorf("the paid step should have been skipped: %v", embedErr)
	}
	if lang.calls.Load() != 0 || store.total() != 1*Micro {
		t.Errorf("the paid step ran: %d calls, ledger %d", lang.calls.Load(), store.total())
	}
	// with room in the budget the paid step is made and counted, with no visitor named
	b2store := &memStore{}
	b2 := caps(b2store, 1, 1, 1)
	h = b2.Count("lookup", func(*http.Request) Who { return Who{Addr: w.Addr, AddrKey: w.AddrKey} })(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		Metered{Lang: lang, Budget: b2}.Embed(r.Context(), []string{"brass lamps"})
	}))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/v1/deals/eu/lookup?q=brass+lamps", nil))
	if len(b2store.rows) != 1 || b2store.rows[0].Route != "lookup" || b2store.rows[0].Micro == 0 || b2store.rows[0].Visitor != "" {
		t.Errorf("the meaning-search was not counted: %+v", b2store.rows)
	}
}

// What a visitor said, typed or was told never reaches the ledger: a row has no place to put it.
func TestTheLedgerHoldsNoTextOrAudio(t *testing.T) {
	var names []string
	var walk func(reflect.Type)
	walk = func(tp reflect.Type) {
		for i := 0; i < tp.NumField(); i++ {
			if f := tp.Field(i); f.Anonymous {
				walk(f.Type)
			} else {
				names = append(names, f.Name)
			}
		}
	}
	walk(reflect.TypeOf(Entry{}))
	if got := strings.Join(names, " "); got != "Visitor Addr AddrKey Device Day Route Micro" {
		t.Errorf("a ledger row holds: %s. Adding a field means checking docs/PRIVACY-DRAFT.md and docs/SCHEMA.md", got)
	}
	store := &memStore{}
	b := caps(store, 5, 50, 200)
	m := b.Open(person("asha", "203.0.113.7"), "intake")
	ctx := With(context.Background(), m)
	metered := Metered{Lang: &counting{}, Budget: b}
	secret := "hum Moradabad mein peetal ke diye banate hain"
	metered.Translate(ctx, secret, "", "en-IN")
	metered.Speak(ctx, secret, "hi-IN")
	metered.Transcribe(ctx, []byte(strings.Repeat(secret, 200)), "audio/webm")
	metered.ChatJSON(ctx, "m", []sarvam.Message{{Role: "user", Content: secret}}, "x", nil, 100, &struct{}{})
	metered.Embed(ctx, []string{secret})
	m.Close()
	raw, _ := json.Marshal(store.rows)
	if len(store.rows) != 1 || strings.Contains(string(raw), "Moradabad") || strings.Contains(string(raw), "peetal") {
		t.Errorf("ledger rows: %s", raw)
	}
	if e := store.rows[0]; e.Route != "intake" || e.Micro <= 0 || e.Visitor != "asha" || e.Device != "phone" || e.Day != b.Today() {
		t.Errorf("the row should say who, when, which route and how much: %+v", e)
	}
}

func TestADayIsADayInIndia(t *testing.T) {
	b := caps(&memStore{}, 0, 1, 0)
	w := person("asha", "203.0.113.7")
	clock := time.Date(2026, 12, 29, 18, 0, 0, 0, time.UTC) // 23:30 in India
	b.now = func() time.Time { return clock }
	if b.Today() != "2026-12-29" {
		t.Fatalf("today is %s", b.Today())
	}
	if err := spend(t, b, w, 1*Micro); err != nil {
		t.Fatal(err)
	}
	err := b.Admit(context.Background(), w)
	var ex *Exhausted
	if !errors.As(err, &ex) || !ex.RetryAt.Equal(time.Date(2026, 12, 29, 18, 30, 0, 0, time.UTC)) {
		t.Fatalf("the address cap starts again at midnight in India: %v %+v", err, ex)
	}
	clock = clock.Add(31 * time.Minute) // 00:01 in India, still the 29th in UTC
	if err := b.Admit(context.Background(), w); err != nil || b.Today() != "2026-12-30" {
		t.Errorf("a new day in India gives the address a new allowance: %v (%s)", err, b.Today())
	}
}

func TestAnAdministratorsChangeTakesEffect(t *testing.T) {
	vals := defaults()
	var mu sync.Mutex
	b := New(&memStore{}, func(context.Context) map[string]int {
		mu.Lock()
		defer mu.Unlock()
		out := map[string]int{}
		for k, v := range vals {
			out[k] = v
		}
		return out
	})
	w := person("asha", "203.0.113.7")
	if err := spend(t, b, w, 5*Micro); err != nil {
		t.Fatal(err)
	}
	if scope(b.Admit(context.Background(), w)) != "visitor" {
		t.Fatal("the default budget of five is used up")
	}
	mu.Lock()
	vals[KeyVisitor] = 8
	mu.Unlock()
	if err := spend(t, b, w, 3*Micro); err != nil {
		t.Errorf("after the budget is raised to eight, three more are allowed: %v", err)
	}
	mu.Lock()
	vals[keyTTS] = 6000 // the price of read-aloud doubles
	mu.Unlock()
	if got := b.Prices(context.Background()).Speak(1000); got != 6*Micro {
		t.Errorf("a changed price is used: %d", got)
	}
}
